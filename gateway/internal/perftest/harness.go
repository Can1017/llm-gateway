package perftest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/circuitbreaker"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/openai"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/proxy/sse"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

const (
	testGatewayKey     = "sk-perftest-secret"
	testCapabilityName = "text-budget"
)

// KVStore is the minimal Redis surface used by Gateway auth/config loaders in perf tests.
type KVStore interface {
	Get(ctx context.Context, key string) (string, error)
}

type memoryKV struct {
	mu     sync.RWMutex
	values map[string]string
}

func newMemoryKV(seed map[string]string) *memoryKV {
	copied := make(map[string]string, len(seed))
	for k, v := range seed {
		copied[k] = v
	}
	return &memoryKV{values: copied}
}

func (m *memoryKV) Exists(_ context.Context, key string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.values[key]
	return ok, nil
}

func (m *memoryKV) Get(_ context.Context, key string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.values[key], nil
}

func (m *memoryKV) Set(key, value string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.values[key] = value
}

// Bed wires a single-instance Gateway against in-memory config/auth and mock upstream channels.
type Bed struct {
	GatewayURL     string
	GatewayKey     string
	ChannelRouter  *router.Router
	Circuits       *circuitbreaker.Registry
	MockChannels   []*MockUpstream
	kv             *memoryKV
	gatewayServer  *httptest.Server
	channelServers []*httptest.Server
}

type BedOption func(*bedConfig)

type bedConfig struct {
	capabilityName string
	channelWeights []int
	firstChunkMs   int
}

// WithCapability sets the capability model name under test.
func WithCapability(name string) BedOption {
	return func(cfg *bedConfig) {
		cfg.capabilityName = name
	}
}

// WithChannelWeights sets per-channel mapping weights (len must match mock count).
func WithChannelWeights(weights ...int) BedOption {
	return func(cfg *bedConfig) {
		cfg.channelWeights = append([]int(nil), weights...)
	}
}

// WithFirstChunkTimeoutMs sets FirstChunkTimeoutMs on all channel snapshots.
func WithFirstChunkTimeoutMs(ms int) BedOption {
	return func(cfg *bedConfig) {
		cfg.firstChunkMs = ms
	}
}

// NewBed starts mock upstreams and a Gateway httptest server with auth/routing/proxy enabled.
func NewBed(t *testing.T, mocks []*MockUpstream, opts ...BedOption) *Bed {
	return newBed(t, mocks, opts...)
}

func NewBedForReporter(t bedReporter, mocks []*MockUpstream, opts ...BedOption) *Bed {
	return newBed(t, mocks, opts...)
}

type bedReporter interface {
	Helper()
	Fatalf(format string, args ...any)
	Cleanup(func())
}

func newBed(t bedReporter, mocks []*MockUpstream, opts ...BedOption) *Bed {
	t.Helper()

	cfg := bedConfig{
		capabilityName: testCapabilityName,
		firstChunkMs:   3000,
	}
	for _, opt := range opts {
		opt(&cfg)
	}
	if len(cfg.channelWeights) == 0 {
		cfg.channelWeights = make([]int, len(mocks))
		for i := range cfg.channelWeights {
			cfg.channelWeights[i] = 10
		}
	}
	if len(cfg.channelWeights) != len(mocks) {
		t.Fatalf("channel weight count %d != mock count %d", len(cfg.channelWeights), len(mocks))
	}

	kv := newMemoryKV(nil)
	bed := &Bed{
		GatewayKey:   testGatewayKey,
		MockChannels: mocks,
		kv:           kv,
	}

	digest, err := auth.ParseGatewayKey("Bearer " + testGatewayKey)
	if err != nil {
		t.Fatalf("ParseGatewayKey: %v", err)
	}
	kv.Set(digest.RedisKey, `{"api_key_id":1,"tenant_id":1,"billing_scope":"TENANT","status":1,"key_prefix":"sk-perf...","model_access_tier":"CAPABILITY_ONLY","rate_limit_policy":{"status":2}}`)

	mappings := make([]config.ModelMappingSnapshot, len(mocks))
	for i, mock := range mocks {
		channelID := int64(i + 1)
		mock.channelID = channelID
		bed.channelServers = append(bed.channelServers, mock.Server())

		channelSnapshot := config.ChannelConfigSnapshot{
			ID:                  channelID,
			Name:                fmt.Sprintf("mock-channel-%d", channelID),
			Provider:            "mock",
			BaseURL:             bed.channelServers[i].URL,
			Status:              config.StatusEnabled,
			FirstChunkTimeoutMs: cfg.firstChunkMs,
			ConnectTimeoutMs:    5000,
			ReadTimeoutMs:       120000,
			APIKeys: []config.ChannelApiKeySnapshot{
				{
					ID:          channelID,
					UpstreamKey: fmt.Sprintf("sk-mock-%d", channelID),
					KeyPrefix:   "sk-mock...",
					Status:      config.StatusEnabled,
				},
			},
		}
		kv.Set(config.ChannelRedisKey(channelID), mustJSONReporter(t, channelSnapshot))

		weight := cfg.channelWeights[i]
		mappings[i] = config.ModelMappingSnapshot{
			ID:                int64(i + 1),
			GatewayModelName:  cfg.capabilityName,
			ModelType:         config.ModelTypeCapability,
			ChannelID:         channelID,
			UpstreamModelName: fmt.Sprintf("upstream-model-%d", channelID),
			Weight:            weight,
			Status:            config.StatusEnabled,
		}
	}
	kv.Set(config.ModelMappingsRedisKey(cfg.capabilityName), mustJSONReporter(t, mappings))

	circuits := circuitbreaker.NewRegistry()
	bed.ChannelRouter = router.New(kv, circuits)
	bed.Circuits = circuits
	sseProxy := sse.NewProxy(sse.Options{
		Router:   bed.ChannelRouter,
		Circuits: circuits,
		Logger:   observability.NopLogger(),
	})
	handler := openai.NewHandler(
		observability.NopLogger(),
		kv,
		nil,
		nil,
		bed.ChannelRouter,
		sseProxy,
		nil,
	)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/chat/completions", handler.ChatCompletions)
	bed.gatewayServer = httptest.NewServer(mux)
	bed.GatewayURL = bed.gatewayServer.URL
	t.Cleanup(bed.Close)
	return bed
}

func (b *Bed) Close() {
	if b.gatewayServer != nil {
		b.gatewayServer.Close()
	}
	for _, srv := range b.channelServers {
		srv.Close()
	}
}

func mustJSONReporter(t bedReporter, value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return string(data)
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	return mustJSONReporter(t, value)
}

func (b *Bed) loadMappings() ([]config.ModelMappingSnapshot, error) {
	raw, err := b.kv.Get(context.Background(), config.ModelMappingsRedisKey(testCapabilityName))
	if err != nil || raw == "" {
		return nil, fmt.Errorf("empty mappings")
	}
	var mappings []config.ModelMappingSnapshot
	if err := json.Unmarshal([]byte(raw), &mappings); err != nil {
		return nil, err
	}
	return mappings, nil
}

func defaultStreamBody(model string) []byte {
	return []byte(`{"model":"` + model + `","messages":[{"role":"system","content":"perf test prompt"},{"role":"user","content":"hi"}],"stream":true}`)
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("condition not met within %s", timeout)
}
