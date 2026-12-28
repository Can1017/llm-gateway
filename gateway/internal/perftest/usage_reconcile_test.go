package perftest

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/balance"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/billing"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/openai"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/proxy/sse"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/ratelimit"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

type stubRateRunner struct {
	mu             sync.Mutex
	checkCalls     int
	reconcileCalls int
	releaseCalls   int
	lastReleaseRPM int
	lastActual     int
}

func (s *stubRateRunner) ScriptLoad(_ context.Context, _ string) (string, error) {
	return "stub-sha", nil
}

func (s *stubRateRunner) EvalSHA(_ context.Context, _ string, _ []string, args ...interface{}) (interface{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch len(args) {
	case 7: // check_and_deduct
		s.checkCalls++
		return []interface{}{int64(1), int64(s.checkCalls)}, nil
	case 6: // reconcile_tpm
		s.reconcileCalls++
		if v, ok := args[1].(int); ok {
			s.lastActual = v
		}
		return []interface{}{int64(1), int64(s.lastActual)}, nil
	case 4: // release_reservation
		s.releaseCalls++
		if v, ok := args[1].(int); ok {
			s.lastReleaseRPM = v
		}
		return []interface{}{int64(1), int64(1)}, nil
	default:
		return nil, fmt.Errorf("unexpected arg count %d", len(args))
	}
}

func TestUsageReconcileAndAuditFlow(t *testing.T) {
	key, err := auth.ParseGatewayKey("Bearer " + testGatewayKey)
	if err != nil {
		t.Fatal(err)
	}
	policyKey := `{"api_key_id":1,"tenant_id":1,"billing_scope":"TENANT","status":1,"model_access_tier":"NAMED_AND_CAPABILITY","rate_limit_policy":{"status":1,"rpm_limit":10,"tpm_limit":1000}}`

	t.Run("release_on_balance_insufficient", func(t *testing.T) {
		kv := newMemoryKV(map[string]string{
			key.RedisKey:                         policyKey,
			"balance:tenant:1":                   "0",
			config.ModelMappingsRedisKey("chat"): `[{"id":1,"channel_id":1,"weight":10,"status":1,"upstream_model_name":"chat"}]`,
		})
		runner := &stubRateRunner{}
		routes := router.New(kv, nil)
		h := openai.NewHandler(nil, kv, ratelimit.NewLimiter(runner), balance.NewPrecheck(kv), routes, sse.NewProxy(sse.Options{Router: routes}), nil)
		req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"chat","messages":[{"role":"user","content":"hi"}],"stream":true}`))
		req.Header.Set("Authorization", "Bearer "+testGatewayKey)
		out := httptest.NewRecorder()
		h.ChatCompletions(out, req)
		if out.Code != http.StatusPaymentRequired {
			t.Fatalf("status=%d body=%s", out.Code, out.Body)
		}
		if runner.checkCalls != 1 || runner.releaseCalls != 1 || runner.lastReleaseRPM != 1 {
			t.Fatalf("expected RPM+TPM release on 402, got check=%d release=%d rpmFlag=%d", runner.checkCalls, runner.releaseCalls, runner.lastReleaseRPM)
		}
	})

	t.Run("release_on_no_route", func(t *testing.T) {
		kv := newMemoryKV(map[string]string{
			key.RedisKey:                         policyKey,
			"balance:tenant:1":                   "1000",
			config.ModelMappingsRedisKey("chat"): `[{"id":1,"channel_id":1,"weight":10,"status":1,"upstream_model_name":"chat"}]`,
		})
		runner := &stubRateRunner{}
		routes := router.New(kv, nil)
		h := openai.NewHandler(nil, kv, ratelimit.NewLimiter(runner), balance.NewPrecheck(kv), routes, sse.NewProxy(sse.Options{Router: routes}), nil)
		req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"chat","messages":[{"role":"user","content":"hi"}],"stream":true}`))
		req.Header.Set("Authorization", "Bearer "+testGatewayKey)
		out := httptest.NewRecorder()
		h.ChatCompletions(out, req)
		if out.Code != http.StatusServiceUnavailable {
			t.Fatalf("status=%d body=%s", out.Code, out.Body)
		}
		if runner.checkCalls != 1 || runner.releaseCalls != 1 || runner.lastReleaseRPM != 1 {
			t.Fatalf("expected RPM+TPM release on route failure, got check=%d release=%d rpmFlag=%d", runner.checkCalls, runner.releaseCalls, runner.lastReleaseRPM)
		}
	})

	for _, tc := range []struct {
		name            string
		syncRequest     bool
		body            string
		wantBilling     string
		wantUsageStatus string
		wantUsageReason string
		wantReconcile   int
		wantCommitted   bool
	}{
		{
			name:            "known_usage_settled",
			body:            "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: {\"choices\":[],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":3,\"total_tokens\":13}}\n\ndata: [DONE]\n\n",
			wantBilling:     billing.BillingStateReadyForBilling,
			wantUsageStatus: sse.UsageStatusKnown,
			wantUsageReason: sse.UsageReasonProviderReported,
			wantReconcile:   1,
			wantCommitted:   true,
		},
		{
			name:            "missing_usage_pending_reconcile",
			body:            "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: [DONE]\n\n",
			wantBilling:     billing.BillingStatePendingReconcile,
			wantUsageStatus: sse.UsageStatusUnknown,
			wantUsageReason: sse.UsageReasonMissingUsage,
			wantReconcile:   0,
			wantCommitted:   true,
		},
		{
			name:            "interrupted_stream_audit_event",
			body:            "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n",
			wantBilling:     billing.BillingStatePendingReconcile,
			wantUsageStatus: sse.UsageStatusUnknown,
			wantUsageReason: sse.UsageReasonStreamInterrupted,
			wantReconcile:   0,
			wantCommitted:   true,
		},
		{
			name:            "cache_hit_exceeds_input_sync",
			syncRequest:     true,
			body:            `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":20,"completion_tokens":5,"total_tokens":25,"prompt_tokens_details":{"cached_tokens":21}}}`,
			wantBilling:     billing.BillingStatePendingReconcile,
			wantUsageStatus: sse.UsageStatusKnown,
			wantUsageReason: "usage_detail_incomplete",
			wantReconcile:   1,
			wantCommitted:   true,
		},
		{
			name: "cache_sum_exceeds_input_stream",
			body: `data: {"choices":[{"delta":{"content":"ok"}}]}

data: {"choices":[],"usage":{"prompt_tokens":20,"completion_tokens":5,"total_tokens":25,"prompt_cache_hit_tokens":16,"prompt_cache_miss_tokens":12}}

data: [DONE]

`,
			wantBilling:     billing.BillingStatePendingReconcile,
			wantUsageStatus: sse.UsageStatusKnown,
			wantUsageReason: "usage_detail_incomplete",
			wantReconcile:   1,
			wantCommitted:   true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				io.WriteString(w, tc.body)
			}))
			defer srv.Close()

			kv := newMemoryKV(map[string]string{
				key.RedisKey:                         policyKey,
				"balance:tenant:1":                   "1000",
				config.ModelMappingsRedisKey("chat"): `[{"id":1,"channel_id":1,"weight":10,"status":1,"upstream_model_name":"chat"}]`,
				config.ChannelRedisKey(1):            fmt.Sprintf(`{"id":1,"provider":"vendor-a","base_url":%q,"status":1,"api_keys":[{"id":1,"upstream_key":"local","status":1}]}`, srv.URL),
			})
			runner := &stubRateRunner{}
			limiter := ratelimit.NewLimiter(runner)
			routes := router.New(kv, nil)
			sink := make(eventSink, 1)
			auditSink := make(eventSink, 1)
			emitter := billing.NewEmitterWithProducers(sink, auditSink, nil, 0)
			defer emitter.Close()
			h := openai.NewHandler(nil, kv, limiter, balance.NewPrecheck(kv), routes, sse.NewProxy(sse.Options{Router: routes, RateLimit: limiter}), emitter)
			req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(fmt.Sprintf(`{"model":"chat","max_tokens":24,"messages":[{"role":"user","content":"hi"}],"stream":%t}`, !tc.syncRequest)))
			req.Header.Set("Authorization", "Bearer "+testGatewayKey)
			out := httptest.NewRecorder()
			h.ChatCompletions(out, req)

			if runner.reconcileCalls != tc.wantReconcile {
				t.Fatalf("reconcileCalls=%d want %d", runner.reconcileCalls, tc.wantReconcile)
			}
			targetSink := sink
			if tc.wantBilling == billing.BillingStatePendingReconcile {
				targetSink = auditSink
			}
			select {
			case e := <-targetSink:
				if tc.wantBilling == billing.BillingStatePendingReconcile && tc.wantReconcile == 1 {
					if runner.lastActual != 25 || e.TotalTokens != 25 || e.UsageDetailComplete || len(sink) != 0 {
						t.Fatalf("unexpected cache audit: actual=%d event=%+v", runner.lastActual, e)
					}
				}
				if e.BillingState != tc.wantBilling || e.UsageStatus != tc.wantUsageStatus || e.UsageReason != tc.wantUsageReason || e.Committed != tc.wantCommitted || e.EstimatedTokens <= 0 || e.ChannelID != 1 || e.UpstreamProvider != "vendor-a" || e.AttemptCount != 1 {
					t.Fatalf("unexpected event: %+v", e)
				}
			case <-time.After(time.Second):
				t.Fatal("expected billing/audit event on target sink")
			}
		})
	}
}
