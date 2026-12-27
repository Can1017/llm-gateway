package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/billing"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/proxy/sse"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/ratelimit"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

type stubKeyStore struct {
	ctx auth.ApiKeyContext
}

func (s stubKeyStore) Exists(_ context.Context, _ string) (bool, error) {
	return true, nil
}

func (s stubKeyStore) Get(_ context.Context, _ string) (string, error) {
	raw, err := json.Marshal(s.ctx)
	return string(raw), err
}

type stubRouteStore struct {
	model string
	url   string
}

func (s stubRouteStore) Get(_ context.Context, key string) (string, error) {
	switch key {
	case "config:model:mappings:" + s.model:
		raw, err := json.Marshal([]map[string]any{
			{"id": 1, "status": 1, "channel_id": 1, "weight": 10, "upstream_model_name": s.model},
		})
		return string(raw), err
	case "config:channel:1":
		raw, err := json.Marshal(map[string]any{
			"id": 1, "status": 1, "base_url": s.url, "provider": "mock",
			"connect_timeout_ms": 1000, "first_chunk_timeout_ms": 1000, "read_timeout_ms": 2000,
			"api_keys": []map[string]any{{"id": 1, "status": 1, "upstream_key": "local"}},
		})
		return string(raw), err
	default:
		return "", nil
	}
}

func TestHandlerForwardsToolsVerbatimAndSeparatesToolRoleContent(t *testing.T) {
	// Note: buildUpstreamBodyForMode re-encodes via json.Marshal, so we assert structural
	// equality of tools rather than byte-for-byte object key order.
	var upstreamCalls int
	var upstreamSeenTools json.RawMessage
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls++
		raw, _ := io.ReadAll(r.Body)
		var req map[string]json.RawMessage
		if err := json.Unmarshal(raw, &req); err != nil {
			t.Errorf("upstream decode: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		upstreamSeenTools = req["tools"]
		var stream bool
		_ = json.Unmarshal(req["stream"], &stream)
		if stream {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}],\"usage\":{\"prompt_tokens\":100,\"completion_tokens\":2,\"total_tokens\":102}}\n\ndata: [DONE]\n\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{"prompt_tokens":100,"completion_tokens":2,"total_tokens":102}}`)
	}))
	defer upstream.Close()

	toolsJSON := `[{"type":"function","function":{"name":"read_file","description":"Read a file from workspace.","parameters":{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}}}]`
	billingProd := &billing.LogProducer{}
	auditProd := &billing.LogProducer{}
	emitter := billing.NewEmitterWithProducers(billingProd, auditProd, observability.NopLogger(), 0)
	defer emitter.Close()

	key := auth.ApiKeyContext{
		ApiKeyId:        1,
		TenantId:        1,
		Status:          1,
		BillingScope:    "TENANT",
		ModelAccessTier: "NAMED_AND_CAPABILITY",
		RateLimitPolicy: auth.ApiKeyRateLimitPolicy{
			Status:   1,
			RpmLimit: 100,
			TpmLimit: 100000,
		},
	}
	runner := &recordingScriptRunner{}
	limiter := ratelimit.NewLimiter(runner)
	rtr := router.New(stubRouteStore{model: "mock-chat", url: upstream.URL}, nil)
	proxy := sse.NewProxy(sse.Options{Router: rtr, RateLimit: limiter, Logger: observability.NopLogger()})
	defer proxy.CloseIdleConnections()

	h := NewHandler(observability.NopLogger(), stubKeyStore{ctx: key}, limiter, nil, rtr, proxy, emitter)

	for _, tc := range []struct {
		name       string
		stream     bool
		body       string
		wantEst    int
		wantReconc int
	}{
		{
			name:   "no_tools_baseline",
			stream: false,
			body:   `{"model":"mock-chat","stream":false,"max_tokens":8,"messages":[{"role":"user","content":"hi"}]}`,
			wantEst: ratelimit.EstimateRequestTokens(
				[]json.RawMessage{json.RawMessage(`{"role":"user","content":"hi"}`)},
				intPtr(8),
			),
			wantReconc: 102,
		},
		{
			name:   "sync_with_tools_and_tool_role",
			stream: false,
			body:   `{"model":"mock-chat","stream":false,"max_tokens":8,"messages":[{"role":"user","content":"hi"},{"role":"tool","content":"file body output"}],"tools":` + toolsJSON + `}`,
			wantEst: ratelimit.EstimateRequestTokensWithTools(
				[]json.RawMessage{
					json.RawMessage(`{"role":"user","content":"hi"}`),
					json.RawMessage(`{"role":"tool","content":"file body output"}`),
				},
				json.RawMessage(toolsJSON),
				intPtr(8),
			),
			wantReconc: 102,
		},
		{
			name:   "sse_with_tools",
			stream: true,
			body:   `{"model":"mock-chat","stream":true,"max_tokens":99,"max_completion_tokens":8,"messages":[{"role":"user","content":"hi"}],"tools":` + toolsJSON + `}`,
			wantEst: ratelimit.EstimateRequestTokensWithTools(
				[]json.RawMessage{json.RawMessage(`{"role":"user","content":"hi"}`)},
				json.RawMessage(toolsJSON),
				intPtr(8),
			),
			wantReconc: 102,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			upstreamSeenTools = nil
			runner.reset(false)
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(tc.body))
			req.Header.Set("Authorization", "Bearer sk-test-key")
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			h.ChatCompletions(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if gotEst := runner.lastEstimated(); gotEst != tc.wantEst {
				t.Fatalf("CheckAndDeduct estimated_tokens=%d, want %d", gotEst, tc.wantEst)
			}
			if gotRec := runner.lastReconciled(); gotRec != tc.wantReconc {
				t.Fatalf("ReconcileTPM actual_tokens=%d, want %d", gotRec, tc.wantReconc)
			}
			if strings.Contains(tc.body, `"tools"`) {
				var gotTools, wantTools any
				if err := json.Unmarshal(upstreamSeenTools, &gotTools); err != nil {
					t.Fatalf("unmarshal got tools: %v", err)
				}
				if err := json.Unmarshal([]byte(toolsJSON), &wantTools); err != nil {
					t.Fatalf("unmarshal want tools: %v", err)
				}
				if !reflect.DeepEqual(gotTools, wantTools) {
					t.Fatalf("upstream tools mutated: got=%s want=%s", string(upstreamSeenTools), toolsJSON)
				}
			}
		})
	}

	// Verify 429 rejection short-circuits before upstream and emits no billing event.
	callsBefore429 := upstreamCalls
	runner.reset(true)
	req429 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(
		`{"model":"mock-chat","stream":false,"max_tokens":8,"messages":[{"role":"user","content":"hi"}],"tools":`+toolsJSON+`}`,
	))
	req429.Header.Set("Authorization", "Bearer sk-test-key")
	req429.Header.Set("Content-Type", "application/json")
	rec429 := httptest.NewRecorder()
	h.ChatCompletions(rec429, req429)
	if rec429.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d body=%s", rec429.Code, rec429.Body.String())
	}
	if upstreamCalls != callsBefore429 {
		t.Fatalf("rejected 429 request reached upstream: before=%d after=%d", callsBefore429, upstreamCalls)
	}

	_ = emitter.Close()
	events := billingProd.Snapshot()
	if len(events) != 3 {
		t.Fatalf("expected 3 billing events, got %d", len(events))
	}
	for _, ev := range events {
		if ev.TotalTokens != 102 || ev.BillingState != billing.BillingStateReadyForBilling {
			t.Fatalf("unexpected billing event: %+v", ev)
		}
	}

	// Verify reservedOutputTokens precedence: max_completion_tokens > max_tokens > default 4096
	mt, mct := 12, 34
	r1 := chatCompletionRequest{MaxTokens: &mt, MaxCompletionTokens: &mct}
	if got := *r1.reservedOutputTokens(); got != 34 {
		t.Fatalf("expected max_completion_tokens=34, got %d", got)
	}
	r2 := chatCompletionRequest{MaxTokens: &mt}
	if got := *r2.reservedOutputTokens(); got != 12 {
		t.Fatalf("expected max_tokens=12, got %d", got)
	}
	r3 := chatCompletionRequest{}
	bd := ratelimit.EstimateRequestTokensBreakdown(ratelimit.TokenEstimateInput{
		Messages:  []json.RawMessage{json.RawMessage(`{"role":"user","content":"hi"}`)},
		Tools:     json.RawMessage(toolsJSON),
		MaxTokens: r3.reservedOutputTokens(),
	})
	if bd.OutputTokens != ratelimit.DefaultEstimatedOutputTokens {
		t.Fatalf("expected default output tokens %d, got %d", ratelimit.DefaultEstimatedOutputTokens, bd.OutputTokens)
	}
	// Ensure role:"tool" content is only counted as message content, not duplicated as tools.
	withToolRoleOnly := ratelimit.EstimateRequestTokensBreakdown(ratelimit.TokenEstimateInput{
		Messages:  []json.RawMessage{json.RawMessage(`{"role":"tool","content":"hello"}`)},
		MaxTokens: &mt,
	})
	if withToolRoleOnly.ToolTokens != 0 {
		t.Fatalf("role:tool message content must not be counted as ToolTokens, got %d", withToolRoleOnly.ToolTokens)
	}
}

func intPtr(v int) *int { return &v }

type recordingScriptRunner struct {
	mu             sync.Mutex
	denyNext       bool
	estimatedCalls []int
	reconcileCalls []int
}

func (r *recordingScriptRunner) reset(deny bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.denyNext = deny
	r.estimatedCalls = nil
	r.reconcileCalls = nil
}

func (r *recordingScriptRunner) lastEstimated() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.estimatedCalls) == 0 {
		return -1
	}
	return r.estimatedCalls[len(r.estimatedCalls)-1]
}

func (r *recordingScriptRunner) lastReconciled() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.reconcileCalls) == 0 {
		return -1
	}
	return r.reconcileCalls[len(r.reconcileCalls)-1]
}

func (r *recordingScriptRunner) ScriptLoad(_ context.Context, script string) (string, error) {
	switch {
	case strings.Contains(script, "tpm_limit"):
		return "sha-check", nil
	case strings.Contains(script, "reconcile"):
		return "sha-reconcile", nil
	default:
		return "sha-release", nil
	}
}

func (r *recordingScriptRunner) EvalSHA(_ context.Context, sha string, _ []string, args ...interface{}) (interface{}, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch sha {
	case "sha-check":
		est, _ := args[2].(int)
		r.estimatedCalls = append(r.estimatedCalls, est)
		if r.denyNext {
			return []interface{}{int64(0), int64(0)}, nil
		}
		return []interface{}{int64(1), int64(1)}, nil
	case "sha-reconcile":
		act, _ := args[1].(int)
		r.reconcileCalls = append(r.reconcileCalls, act)
		return []interface{}{int64(1), int64(act)}, nil
	default:
		return int64(1), nil
	}
}
