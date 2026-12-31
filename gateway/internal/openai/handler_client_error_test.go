package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/billing"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/proxy/sse"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/ratelimit"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

type captureBillingProducer struct {
	mu     sync.Mutex
	events []billing.Event
}

func (p *captureBillingProducer) Produce(_ context.Context, event billing.Event) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, event)
	return nil
}

func (p *captureBillingProducer) Close() error { return nil }

func (p *captureBillingProducer) snapshot() []billing.Event {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]billing.Event(nil), p.events...)
}

type twoChHandlerStore struct {
	url string
}

func (s twoChHandlerStore) Get(_ context.Context, key string) (string, error) {
	switch key {
	case "config:model:mappings:probe":
		raw, err := json.Marshal([]map[string]any{
			{"id": 1, "status": 1, "channel_id": 101, "canary_percent": 100, "weight": 10, "upstream_model_name": "probe"},
			{"id": 2, "status": 1, "channel_id": 102, "weight": 10, "upstream_model_name": "probe"},
		})
		return string(raw), err
	case "config:channel:101":
		raw, err := json.Marshal(map[string]any{
			"id": 101, "status": 1, "base_url": s.url, "provider": "provA",
			"connect_timeout_ms": 1000, "first_chunk_timeout_ms": 120, "read_timeout_ms": 120,
			"api_keys": []map[string]any{{"id": 1, "status": 1, "upstream_key": "k1"}},
		})
		return string(raw), err
	case "config:channel:102":
		raw, err := json.Marshal(map[string]any{
			"id": 102, "status": 1, "base_url": s.url, "provider": "provB",
			"connect_timeout_ms": 1000, "first_chunk_timeout_ms": 1000, "read_timeout_ms": 1000,
			"api_keys": []map[string]any{{"id": 1, "status": 1, "upstream_key": "k2"}},
		})
		return string(raw), err
	default:
		return "", router.ErrChannelConfigMissing
	}
}

type countingReleaseRunner struct {
	mu       sync.Mutex
	releases int
}

func (r *countingReleaseRunner) ScriptLoad(_ context.Context, script string) (string, error) {
	switch {
	case strings.Contains(script, "tpm_limit"):
		return "sha-check", nil
	case strings.Contains(script, "reconcile"):
		return "sha-reconcile", nil
	default:
		return "sha-release", nil
	}
}

func (r *countingReleaseRunner) EvalSHA(_ context.Context, sha string, _ []string, _ ...interface{}) (interface{}, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if sha == "sha-check" {
		return []interface{}{int64(1), int64(1)}, nil
	}
	if sha == "sha-release" {
		r.releases++
		return int64(1), nil
	}
	return []interface{}{int64(1), int64(1)}, nil
}

func (r *countingReleaseRunner) releaseCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.releases
}

func TestHandlerMixedTimeoutThen400RetainsTPMAndEmitsPendingAudit(t *testing.T) {
	for _, stream := range []bool{false, true} {
		name := "sync"
		if stream {
			name = "stream"
		}
		t.Run(name, func(t *testing.T) {
			var mu sync.Mutex
			hits := 0
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				hits++
				n := hits
				mu.Unlock()
				if n == 1 {
					time.Sleep(350 * time.Millisecond)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":{"message":"bad request on second channel"}}`))
			}))
			defer upstream.Close()

			billingProd := &captureBillingProducer{}
			auditProd := &captureBillingProducer{}
			emitter := billing.NewEmitterWithProducers(billingProd, auditProd, observability.NopLogger(), 0)
			runner := &countingReleaseRunner{}
			limiter := ratelimit.NewLimiter(runner)
			rtr := router.New(twoChHandlerStore{url: upstream.URL}, nil)
			proxy := sse.NewProxy(sse.Options{Router: rtr, RateLimit: limiter, Logger: observability.NopLogger()})
			defer proxy.CloseIdleConnections()

			key := auth.ApiKeyContext{
				ApiKeyId: 1, TenantId: 1, Status: 1, BillingScope: "TENANT",
				ModelAccessTier: "NAMED_AND_CAPABILITY",
				RateLimitPolicy: auth.ApiKeyRateLimitPolicy{Status: 1, RpmLimit: 100, TpmLimit: 100000},
			}
			h := NewHandler(observability.NopLogger(), stubKeyStore{ctx: key}, limiter, nil, rtr, proxy, emitter)

			body, _ := json.Marshal(map[string]any{
				"model": "probe", "stream": stream,
				"messages": []map[string]any{{"role": "user", "content": "hi"}},
			})
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer test-key")
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			h.ChatCompletions(rec, req)
			emitter.Close()

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected HTTP 400 passthrough, got %d body=%s", rec.Code, rec.Body.String())
			}
			if runner.releaseCount() != 0 {
				t.Fatalf("TPM must NOT be released when earlier attempt was uncertain; releases=%d", runner.releaseCount())
			}
			if len(billingProd.snapshot()) != 0 {
				t.Fatalf("expected 0 ready_for_billing events, got %+v", billingProd.snapshot())
			}
			audits := auditProd.snapshot()
			if len(audits) != 1 || audits[0].BillingState != billing.BillingStatePendingReconcile || !audits[0].HasUncertainAttempt || len(audits[0].Attempts) != 2 {
				t.Fatalf("expected 1 pending_reconcile audit with 2 attempts, got %+v", audits)
			}
		})
	}
}

func TestHandlerSingle400ReleasesTPMAndEmitsNoEvents(t *testing.T) {
	for _, stream := range []bool{false, true} {
		name := "sync"
		if stream {
			name = "stream"
		}
		t.Run(name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":{"message":"context limit"}}`))
			}))
			defer upstream.Close()

			billingProd := &captureBillingProducer{}
			auditProd := &captureBillingProducer{}
			emitter := billing.NewEmitterWithProducers(billingProd, auditProd, observability.NopLogger(), 0)
			runner := &countingReleaseRunner{}
			limiter := ratelimit.NewLimiter(runner)
			rtr := router.New(stubRouteStore{model: "probe", url: upstream.URL}, nil)
			proxy := sse.NewProxy(sse.Options{Router: rtr, RateLimit: limiter, Logger: observability.NopLogger()})
			defer proxy.CloseIdleConnections()

			key := auth.ApiKeyContext{
				ApiKeyId: 1, TenantId: 1, Status: 1, BillingScope: "TENANT",
				ModelAccessTier: "NAMED_AND_CAPABILITY",
				RateLimitPolicy: auth.ApiKeyRateLimitPolicy{Status: 1, RpmLimit: 100, TpmLimit: 100000},
			}
			h := NewHandler(observability.NopLogger(), stubKeyStore{ctx: key}, limiter, nil, rtr, proxy, emitter)

			body, _ := json.Marshal(map[string]any{
				"model": "probe", "stream": stream,
				"messages": []map[string]any{{"role": "user", "content": "hi"}},
			})
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer test-key")
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			h.ChatCompletions(rec, req)
			emitter.Close()

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected HTTP 400, got %d", rec.Code)
			}
			if runner.releaseCount() != 1 {
				t.Fatalf("single clean 400 must release TPM once, got %d", runner.releaseCount())
			}
			if len(billingProd.snapshot()) != 0 || len(auditProd.snapshot()) != 0 {
				t.Fatalf("expected 0 billing and 0 audit events, got billing=%d audit=%d", len(billingProd.snapshot()), len(auditProd.snapshot()))
			}
		})
	}
}
