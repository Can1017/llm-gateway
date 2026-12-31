package router

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/circuitbreaker"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
)

type fakeConfigLoader struct {
	values map[string]string
}

func (f fakeConfigLoader) Get(_ context.Context, key string) (string, error) {
	return f.values[key], nil
}

func TestRouteSelectsWeightedStableMapping(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 1, ChannelID: 1, UpstreamModelName: "qwen-max", Weight: 10, Status: config.StatusEnabled},
		{ID: 2, ChannelID: 2, UpstreamModelName: "deepseek-chat", Weight: 20, Status: config.StatusEnabled},
	}
	channel := config.ChannelConfigSnapshot{
		ID:       2,
		Name:     "DeepSeek",
		Provider: "deepseek",
		BaseURL:  "https://api.deepseek.com",
		Status:   config.StatusEnabled,
		APIKeys: []config.ChannelApiKeySnapshot{
			{ID: 1, UpstreamKey: "sk-deepseek", KeyPrefix: "sk-deep...", Status: config.StatusEnabled},
		},
	}

	loader := fakeConfigLoader{
		values: map[string]string{
			config.ModelMappingsRedisKey("gpt-4"): mustJSON(t, mappings),
			config.ChannelRedisKey(2):             mustJSON(t, channel),
		},
	}

	r := New(loader, circuitbreaker.NewRegistry())
	r.randIntn = func(n int) int {
		if n == 30 {
			return 29
		}
		return 0
	}

	_, route, err := r.Route(context.Background(), Request{GatewayModelName: "gpt-4"})
	if err != nil {
		t.Fatalf("Route returned error: %v", err)
	}
	if route.ChannelID != 2 || route.UpstreamModelName != "deepseek-chat" || route.UpstreamKey != "sk-deepseek" {
		t.Fatalf("route = %+v", route)
	}
}

func TestRouteSkipsOpenCircuitChannel(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 1, ChannelID: 1, UpstreamModelName: "qwen-max", Weight: 30, Status: config.StatusEnabled},
		{ID: 2, ChannelID: 2, UpstreamModelName: "deepseek-chat", Weight: 10, Status: config.StatusEnabled},
	}
	channel := config.ChannelConfigSnapshot{
		ID:      2,
		Name:    "DeepSeek",
		BaseURL: "https://api.deepseek.com",
		Status:  config.StatusEnabled,
		APIKeys: []config.ChannelApiKeySnapshot{
			{ID: 1, UpstreamKey: "sk-deepseek", Status: config.StatusEnabled},
		},
	}

	loader := fakeConfigLoader{
		values: map[string]string{
			config.ModelMappingsRedisKey("gpt-4"): mustJSON(t, mappings),
			config.ChannelRedisKey(2):             mustJSON(t, channel),
		},
	}

	circuits := circuitbreaker.NewRegistry()
	circuits.SetState(1, circuitbreaker.StateOpen)

	r := New(loader, circuits)
	r.randIntn = func(n int) int {
		if n == 100 {
			return 99
		}
		return 0
	}

	_, route, err := r.Route(context.Background(), Request{GatewayModelName: "gpt-4"})
	if err != nil {
		t.Fatalf("Route returned error: %v", err)
	}
	if route.ChannelID != 2 {
		t.Fatalf("route.ChannelID = %d, want 2", route.ChannelID)
	}
}

func TestRouteUsesCanaryPoolWhenRollHits(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 1, ChannelID: 1, UpstreamModelName: "qwen-max", Weight: 100, Status: config.StatusEnabled},
		{ID: 2, ChannelID: 2, UpstreamModelName: "deepseek-canary", Weight: 5, CanaryPercent: 10, Status: config.StatusEnabled},
	}
	channel := config.ChannelConfigSnapshot{
		ID:      2,
		Name:    "DeepSeek Canary",
		BaseURL: "https://api.deepseek.com",
		Status:  config.StatusEnabled,
		APIKeys: []config.ChannelApiKeySnapshot{
			{ID: 1, UpstreamKey: "sk-canary", Status: config.StatusEnabled},
		},
	}

	loader := fakeConfigLoader{
		values: map[string]string{
			config.ModelMappingsRedisKey("gpt-4"): mustJSON(t, mappings),
			config.ChannelRedisKey(2):             mustJSON(t, channel),
		},
	}

	r := New(loader, circuitbreaker.NewRegistry())
	r.randIntn = func(n int) int { return 0 }

	_, route, err := r.Route(context.Background(), Request{GatewayModelName: "gpt-4"})
	if err != nil {
		t.Fatalf("Route returned error: %v", err)
	}
	if route.UpstreamModelName != "deepseek-canary" {
		t.Fatalf("route = %+v", route)
	}
}

func TestRouteFallsBackWhenPrimaryChannelHasNoUpstreamKey(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 5, ChannelID: 1, UpstreamModelName: "deepseek-v4-flash", Weight: 100, Status: config.StatusEnabled},
		{ID: 4, ChannelID: 2, UpstreamModelName: "deepseek-v4-flash", Weight: 100, Status: config.StatusEnabled},
	}
	channel1Stale := `{"id":1,"name":"阿里百炼主渠道","provider":"bailian","base_url":"https://dashscope.aliyuncs.com","status":1,"api_keys":[{"id":3,"name":"gateway","upstream_key_encrypted":"v1:abc:def","key_prefix":"sk-f57b...","status":1,"expires_at":null}]}`
	channel2 := config.ChannelConfigSnapshot{
		ID:      2,
		Name:    "DeepSeek",
		BaseURL: "https://api.deepseek.com",
		Status:  config.StatusEnabled,
		APIKeys: []config.ChannelApiKeySnapshot{
			{ID: 5, UpstreamKey: "sk-feafce1ccb5c4b598fd2beb2d89469dd", Status: config.StatusEnabled},
		},
	}

	loader := fakeConfigLoader{
		values: map[string]string{
			config.ModelMappingsRedisKey("deepseek-flash"): mustJSON(t, mappings),
			config.ChannelRedisKey(1):                      channel1Stale,
			config.ChannelRedisKey(2):                      mustJSON(t, channel2),
		},
	}

	r := New(loader, circuitbreaker.NewRegistry())
	r.randIntn = func(n int) int {
		if n == 100 {
			return 99
		}
		return 0
	}

	_, route, err := r.Route(context.Background(), Request{GatewayModelName: "deepseek-flash"})
	if err != nil {
		t.Fatalf("Route returned error: %v", err)
	}
	if route.ChannelID != 2 || route.UpstreamKey == "" {
		t.Fatalf("route = %+v", route)
	}
}

func TestRouteCapabilityUsesHashAffinity(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 1, ChannelID: 1, ModelType: config.ModelTypeCapability, UpstreamModelName: "qwen-turbo", Weight: 10, Status: config.StatusEnabled},
		{ID: 2, ChannelID: 2, ModelType: config.ModelTypeCapability, UpstreamModelName: "deepseek-chat", Weight: 10, Status: config.StatusEnabled},
	}
	channel1 := config.ChannelConfigSnapshot{
		ID:      1,
		Name:    "Bailian",
		BaseURL: "https://dashscope.aliyuncs.com",
		Status:  config.StatusEnabled,
		APIKeys: []config.ChannelApiKeySnapshot{
			{ID: 1, UpstreamKey: "sk-bailian", Status: config.StatusEnabled},
		},
	}
	channel2 := config.ChannelConfigSnapshot{
		ID:      2,
		Name:    "DeepSeek",
		BaseURL: "https://api.deepseek.com",
		Status:  config.StatusEnabled,
		APIKeys: []config.ChannelApiKeySnapshot{
			{ID: 2, UpstreamKey: "sk-deepseek", Status: config.StatusEnabled},
		},
	}

	loader := fakeConfigLoader{
		values: map[string]string{
			config.ModelMappingsRedisKey("text-budget"): mustJSON(t, mappings),
			config.ChannelRedisKey(1):                   mustJSON(t, channel1),
			config.ChannelRedisKey(2):                   mustJSON(t, channel2),
		},
	}

	r := New(loader, circuitbreaker.NewRegistry())
	hashKey := ExtractHashKey(nil, []byte(`{"messages":[{"role":"system","content":"fixed prompt"}]}`), 1)

	_, routeA, err := r.Route(context.Background(), Request{
		GatewayModelName: "text-budget",
		HashKey:          hashKey,
	})
	if err != nil {
		t.Fatalf("Route returned error: %v", err)
	}
	_, routeB, err := r.Route(context.Background(), Request{
		GatewayModelName: "text-budget",
		HashKey:          hashKey,
	})
	if err != nil {
		t.Fatalf("Route returned error: %v", err)
	}
	if routeA.ChannelID != routeB.ChannelID {
		t.Fatalf("same hash key should route to same channel: %d vs %d", routeA.ChannelID, routeB.ChannelID)
	}
	if routeA.ModelType != config.ModelTypeCapability {
		t.Fatalf("ModelType = %q, want %q", routeA.ModelType, config.ModelTypeCapability)
	}
	if routeA.RingIndex < 0 {
		t.Fatalf("RingIndex = %d, want >= 0", routeA.RingIndex)
	}
}

func TestRouteCapabilityFailoverStepsClockwise(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 1, ChannelID: 1, ModelType: config.ModelTypeCapability, UpstreamModelName: "qwen-turbo", Weight: 10, Status: config.StatusEnabled},
		{ID: 2, ChannelID: 2, ModelType: config.ModelTypeCapability, UpstreamModelName: "deepseek-chat", Weight: 10, Status: config.StatusEnabled},
	}
	channel1 := config.ChannelConfigSnapshot{
		ID: 1, BaseURL: "https://c1.example", Status: config.StatusEnabled,
		APIKeys: []config.ChannelApiKeySnapshot{{ID: 1, UpstreamKey: "sk-1", Status: config.StatusEnabled}},
	}
	channel2 := config.ChannelConfigSnapshot{
		ID: 2, BaseURL: "https://c2.example", Status: config.StatusEnabled,
		APIKeys: []config.ChannelApiKeySnapshot{{ID: 2, UpstreamKey: "sk-2", Status: config.StatusEnabled}},
	}

	loader := fakeConfigLoader{
		values: map[string]string{
			config.ModelMappingsRedisKey("text-budget"): mustJSON(t, mappings),
			config.ChannelRedisKey(1):                   mustJSON(t, channel1),
			config.ChannelRedisKey(2):                   mustJSON(t, channel2),
		},
	}

	r := New(loader, circuitbreaker.NewRegistry())
	hashKey := ExtractHashKey(nil, []byte(`{"messages":[{"role":"system","content":"fixed prompt"}]}`), 1)

	_, primary, err := r.Route(context.Background(), Request{
		GatewayModelName: "text-budget",
		HashKey:          hashKey,
	})
	if err != nil {
		t.Fatalf("Route returned error: %v", err)
	}

	_, fallback, err := r.Route(context.Background(), Request{
		GatewayModelName:      "text-budget",
		HashKey:               hashKey,
		ExcludeChannelIDs:     []int64{primary.ChannelID},
		FailoverStep:          true,
		FailoverFromRingIndex: primary.RingIndex,
	})
	if err != nil {
		t.Fatalf("failover Route returned error: %v", err)
	}
	if fallback.ChannelID == primary.ChannelID {
		t.Fatalf("failover should step to a different channel: still %d", fallback.ChannelID)
	}
	if fallback.RingIndex == primary.RingIndex {
		t.Fatalf("failover should advance ring index")
	}
}

func TestRouteCapabilityStepsOnBuildRouteFailure(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 1, ChannelID: 1, ModelType: config.ModelTypeCapability, UpstreamModelName: "qwen-turbo", Weight: 15, Status: config.StatusEnabled},
		{ID: 2, ChannelID: 2, ModelType: config.ModelTypeCapability, UpstreamModelName: "deepseek-chat", Weight: 10, Status: config.StatusEnabled},
	}
	channel1 := config.ChannelConfigSnapshot{
		ID: 1, BaseURL: "https://c1.example", Status: config.StatusEnabled,
		APIKeys: nil,
	}
	channel2 := config.ChannelConfigSnapshot{
		ID: 2, BaseURL: "https://c2.example", Status: config.StatusEnabled,
		APIKeys: []config.ChannelApiKeySnapshot{{ID: 2, UpstreamKey: "sk-2", Status: config.StatusEnabled}},
	}

	loader := fakeConfigLoader{
		values: map[string]string{
			config.ModelMappingsRedisKey("chat-standard"): mustJSON(t, mappings),
			config.ChannelRedisKey(1):                     mustJSON(t, channel1),
			config.ChannelRedisKey(2):                     mustJSON(t, channel2),
		},
	}

	r := New(loader, circuitbreaker.NewRegistry())
	hashKey := ExtractHashKey(nil, []byte(`{"messages":[{"role":"system","content":"fixed prompt"}]}`), 1)

	_, route, err := r.Route(context.Background(), Request{
		GatewayModelName: "chat-standard",
		HashKey:          hashKey,
	})
	if err != nil {
		t.Fatalf("Route returned error: %v", err)
	}
	if route.ChannelID != 2 {
		t.Fatalf("should step to channel 2 when channel 1 has no upstream keys, got channel %d", route.ChannelID)
	}
	if route.UpstreamKey != "sk-2" {
		t.Fatalf("UpstreamKey = %q, want sk-2", route.UpstreamKey)
	}
}

func TestRouteCapabilityDistributionUsesHashRing(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 1, ChannelID: 1, ModelType: config.ModelTypeCapability, UpstreamModelName: "m1", Weight: 15, Status: config.StatusEnabled},
		{ID: 2, ChannelID: 2, ModelType: config.ModelTypeCapability, UpstreamModelName: "m2", Weight: 10, Status: config.StatusEnabled},
	}
	channel1 := config.ChannelConfigSnapshot{
		ID: 1, BaseURL: "https://c1.example", Status: config.StatusEnabled,
		APIKeys: []config.ChannelApiKeySnapshot{{ID: 1, UpstreamKey: "sk-1", Status: config.StatusEnabled}},
	}
	channel2 := config.ChannelConfigSnapshot{
		ID: 2, BaseURL: "https://c2.example", Status: config.StatusEnabled,
		APIKeys: []config.ChannelApiKeySnapshot{{ID: 2, UpstreamKey: "sk-2", Status: config.StatusEnabled}},
	}
	loader := fakeConfigLoader{values: map[string]string{
		config.ModelMappingsRedisKey("text-budget"): mustJSON(t, mappings),
		config.ChannelRedisKey(1):                   mustJSON(t, channel1),
		config.ChannelRedisKey(2):                   mustJSON(t, channel2),
	}}
	r := New(loader, circuitbreaker.NewRegistry())
	expectedLen := BuildHashRingFromMappings(mappings).Len()

	direct := BuildHashRingFromMappings(mappings)
	hits := map[int64]int{}
	for i := 0; i < 200; i++ {
		req := httpNewRequestForTest(i)
		hashKey := ExtractHashKey(req, []byte(`{"messages":[{"role":"user","content":"hi"}]}`), 1)
		want, ok := direct.Get(hashKey)
		if !ok {
			t.Fatal("direct ring lookup failed")
		}
		_, route, err := r.Route(context.Background(), Request{
			GatewayModelName: "text-budget",
			HashKey:          hashKey,
		})
		if err != nil {
			t.Fatalf("Route: %v", err)
		}
		if i == 0 {
			if got := r.Cache().RingLenForTest("text-budget"); got != expectedLen {
				t.Fatalf("cached ring len=%d want=%d (stale or incomplete candidates?)", got, expectedLen)
			}
		}
		if route.ChannelID != want {
			if cached, ok := r.Cache().LookupRingGet("text-budget", hashKey); ok {
				t.Fatalf("hash key %q: direct=%d cached=%d route=%d", hashKey[:8], want, cached, route.ChannelID)
			}
			t.Fatalf("hash key %q: direct=%d route=%d", hashKey[:8], want, route.ChannelID)
		}
		hits[route.ChannelID]++
	}
	if hits[2] == 0 {
		t.Fatalf("expected channel 2 hits, got %+v", hits)
	}
}

func httpNewRequestForTest(i int) *http.Request {
	req, _ := http.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set("X-Agent-Id", "dist-agent")
	req.Header.Set("X-Session-Id", "session-"+itoa(i))
	return req
}

func TestRouteModelNotRoutable(t *testing.T) {
	r := New(fakeConfigLoader{values: map[string]string{}}, circuitbreaker.NewRegistry())
	_, _, err := r.Route(context.Background(), Request{GatewayModelName: "missing-model"})
	if !errors.Is(err, ErrModelNotRoutable) {
		t.Fatalf("error = %v, want %v", err, ErrModelNotRoutable)
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return string(data)
}

func TestNamedMappingWeightIntervals(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ChannelID: 1, Status: 1, Weight: 1},
		{ChannelID: 2, Status: 1, Weight: 3},
	}
	r := New(fakeConfigLoader{values: map[string]string{
		config.ModelMappingsRedisKey("chat"): mustJSON(t, mappings),
		config.ChannelRedisKey(1):            `{"id":1,"status":1,"api_keys":[{"status":1,"upstream_key":"test"}]}`,
		config.ChannelRedisKey(2):            `{"id":2,"status":1,"api_keys":[{"status":1,"upstream_key":"test"}]}`,
	}}, nil)
	hits := map[int64]int{}
	for ticket := 0; ticket < 4; ticket++ {
		r.randIntn = func(n int) int { return ticket % n }
		_, route, err := r.Route(context.Background(), Request{GatewayModelName: "chat"})
		if err != nil {
			t.Fatal(err)
		}
		hits[route.ChannelID]++
	}
	if hits[1] != 1 || hits[2] != 3 {
		t.Fatalf("expected 1:3, got %v", hits)
	}
}

func TestCapabilityCanaryStableForAffinityKey(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ChannelID: 1, Status: 1, ModelType: config.ModelTypeCapability},
		{ChannelID: 2, Status: 1, ModelType: config.ModelTypeCapability, CanaryPercent: 50},
	}
	r := New(nil, nil)
	seen := map[int64]bool{}
	for i := 0; i < 50; i++ {
		req := Request{HashKey: itoa(i)}
		var first int64
		for _, ticket := range []int{0, 99} {
			r.randIntn = func(int) int { return ticket }
			pool, _ := r.candidatePools(req, mappings, config.ModelTypeCapability)
			if len(pool) != 1 {
				t.Fatalf("pool=%v", pool)
			}
			id := pool[0].ChannelID
			if first != 0 && first != id {
				t.Fatal("canary pool drifted within session")
			}
			first = id
			seen[id] = true
		}
	}
	if len(seen) != 2 {
		t.Fatal("canary split missing")
	}
}

func TestCapabilityCanaryExhaustionFallsBackToStable(t *testing.T) {
	values := map[string]string{
		config.ModelMappingsRedisKey("chat"): `[{"channel_id":1,"model_type":"CAPABILITY","status":1,"canary_percent":100},{"channel_id":2,"model_type":"CAPABILITY","status":1}]`,
		config.ChannelRedisKey(1):            `{"id":1,"status":1,"api_keys":[{"status":1,"upstream_key":"test"}]}`,
		config.ChannelRedisKey(2):            `{"id":2,"status":1,"api_keys":[{"status":1,"upstream_key":"test"}]}`,
	}
	r := New(fakeConfigLoader{values: values}, nil)
	req := Request{GatewayModelName: "chat", HashKey: "session"}
	_, primary, err := r.Route(context.Background(), req)
	if err != nil || primary.ChannelID != 1 {
		t.Fatalf("primary=%d err=%v", primary.ChannelID, err)
	}
	req.ExcludeChannelIDs = []int64{1}
	req.FailoverStep = true
	req.FailoverFromRingIndex = primary.RingIndex
	_, backup, err := r.Route(context.Background(), req)
	if err != nil || backup.ChannelID != 2 {
		t.Fatalf("backup=%d err=%v", backup.ChannelID, err)
	}
}
