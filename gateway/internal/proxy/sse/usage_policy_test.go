package sse

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/circuitbreaker"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/ratelimit"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

type recordingRunner struct {
	mu             sync.Mutex
	reconcileCalls int
	lastActual     int
}

func (r *recordingRunner) ScriptLoad(_ context.Context, _ string) (string, error) {
	return "sha", nil
}

func (r *recordingRunner) EvalSHA(_ context.Context, _ string, _ []string, args ...interface{}) (interface{}, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reconcileCalls++
	if len(args) >= 2 {
		if v, ok := args[1].(int); ok {
			r.lastActual = v
		}
	}
	return []interface{}{int64(1), int64(r.lastActual)}, nil
}

func TestUsagePolicyExplicitZeroVsMissing(t *testing.T) {
	for _, tc := range []struct {
		name           string
		stream         bool
		payload        string
		wantReconcile  int
		wantActual     int
		wantStatus     string
		wantReason     string
		wantTotalToken int
	}{
		{
			name:           "stream_explicit_zero",
			stream:         true,
			payload:        "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\ndata: {\"choices\":[],\"usage\":{\"prompt_tokens\":0,\"completion_tokens\":0,\"total_tokens\":0}}\n\ndata: [DONE]\n\n",
			wantReconcile:  1,
			wantActual:     0,
			wantStatus:     UsageStatusKnown,
			wantReason:     UsageReasonProviderReported,
			wantTotalToken: 0,
		},
		{
			name:          "stream_missing_usage_conservative",
			stream:        true,
			payload:       "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\ndata: [DONE]\n\n",
			wantReconcile: 0,
			wantStatus:    UsageStatusUnknown,
			wantReason:    UsageReasonMissingUsage,
		},
		{
			name:           "sync_explicit_zero",
			stream:         false,
			payload:        `{"choices":[{"message":{"content":"hi"}}],"usage":{"prompt_tokens":0,"completion_tokens":0,"total_tokens":0}}`,
			wantReconcile:  1,
			wantActual:     0,
			wantStatus:     UsageStatusKnown,
			wantReason:     UsageReasonProviderReported,
			wantTotalToken: 0,
		},
		{
			name:          "sync_missing_usage_conservative",
			stream:        false,
			payload:       `{"choices":[{"message":{"content":"hi"}}]}`,
			wantReconcile: 0,
			wantStatus:    UsageStatusUnknown,
			wantReason:    UsageReasonMissingUsage,
		},
		{
			name:       "sync_excess_total",
			payload:    `{"choices":[{"message":{"content":"hi"}}],"usage":{"prompt_tokens":20,"completion_tokens":5,"total_tokens":30}}`,
			wantStatus: UsageStatusUnknown,
			wantReason: UsageReasonInvalidUsage,
		},
		{
			name:   "stream_contradictory_final_total",
			stream: true,
			payload: `data: {"choices":[{"delta":{"content":"hi"}}],"usage":{"prompt_tokens":10,"completion_tokens":1,"total_tokens":11}}

data: {"choices":[],"usage":{"prompt_tokens":20,"completion_tokens":5,"total_tokens":30}}

data: [DONE]

`,
			wantStatus: UsageStatusUnknown,
			wantReason: UsageReasonInvalidUsage,
		},
		{
			name:   "stream_null_placeholder_then_valid_usage",
			stream: true,
			payload: `data: {"choices":[{"delta":{"content":"hi"}}],"usage":null}

data: {"choices":[],"usage":{"prompt_tokens":20,"completion_tokens":5,"total_tokens":25}}

data: [DONE]

`,
			wantStatus:     UsageStatusKnown,
			wantReason:     UsageReasonProviderReported,
			wantReconcile:  1,
			wantActual:     25,
			wantTotalToken: 25,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				io.WriteString(w, tc.payload)
			}))
			defer srv.Close()

			runner := &recordingRunner{}
			limiter := ratelimit.NewLimiter(runner)
			p := NewProxy(Options{RateLimit: limiter})
			ctx := ratelimit.WithReservation(context.Background(), ratelimit.Reservation{
				ApiKeyID:        1,
				RandomSuffix:    "abcd1234",
				EstimatedTokens: 43,
			})
			req := httptest.NewRequest("POST", "/", nil)
			out := httptest.NewRecorder()
			input := Input{
				InitialRoute: router.ChannelRoute{ChannelID: 1, Provider: "mock", BaseURL: srv.URL, FirstChunkTimeoutMs: 1000},
				Body:         []byte(`{"model":"m","messages":[{"role":"user","content":"hi"}]}`),
			}

			var (
				stats *Stats
				err   error
			)
			if tc.stream {
				stats, err = p.ProxyChatCompletions(ctx, out, req, input)
			} else {
				stats, err = p.ProxySyncChatCompletions(ctx, out, req, input)
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if stats.UsageStatus != tc.wantStatus || stats.UsageReason != tc.wantReason || stats.TotalTokens != tc.wantTotalToken {
				t.Fatalf("stats=%+v want status=%s reason=%s total=%d", stats, tc.wantStatus, tc.wantReason, tc.wantTotalToken)
			}
			if runner.reconcileCalls != tc.wantReconcile {
				t.Fatalf("reconcileCalls=%d want %d", runner.reconcileCalls, tc.wantReconcile)
			}
			if tc.wantReconcile > 0 && runner.lastActual != tc.wantActual {
				t.Fatalf("lastActual=%d want %d", runner.lastActual, tc.wantActual)
			}
		})
	}
}

func TestUsagePolicyActiveInjectStripsSyntheticFrame(t *testing.T) {
	var sawIncludeUsage bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			StreamOptions struct {
				IncludeUsage bool `json:"include_usage"`
			} `json:"stream_options"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		sawIncludeUsage = body.StreamOptions.IncludeUsage
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n")
		if sawIncludeUsage {
			io.WriteString(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":5,\"total_tokens\":15}}\n\n")
		}
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	runner := &recordingRunner{}
	limiter := ratelimit.NewLimiter(runner)
	p := NewProxy(Options{RateLimit: limiter, InjectStreamUsage: true})
	ctx := ratelimit.WithReservation(context.Background(), ratelimit.Reservation{
		ApiKeyID:        1,
		RandomSuffix:    "deadbeef",
		EstimatedTokens: 43,
	})
	out := httptest.NewRecorder()
	stats, err := p.ProxyChatCompletions(ctx, out, httptest.NewRequest("POST", "/", nil), Input{
		InitialRoute: router.ChannelRoute{ChannelID: 2, Provider: "qwen", BaseURL: srv.URL, FirstChunkTimeoutMs: 1000},
		Body:         []byte(`{"model":"m","stream":true,"messages":[{"role":"user","content":"hi"}]}`),
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !sawIncludeUsage {
		t.Fatal("expected upstream request to receive stream_options.include_usage=true")
	}
	if stats.UsageStatus != UsageStatusKnown || stats.TotalTokens != 15 || runner.reconcileCalls != 1 || runner.lastActual != 15 {
		t.Fatalf("stats=%+v reconcileCalls=%d lastActual=%d", stats, runner.reconcileCalls, runner.lastActual)
	}
	if strings.Contains(out.Body.String(), `"usage"`) {
		t.Fatalf("synthetic usage-only frame leaked to client: %q", out.Body.String())
	}
}

func TestUsagePolicyPartialStatsOnInterruptedAndCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, primaryEvent)
		if r.URL.Path == "/ok/v1/chat/completions" {
			io.WriteString(w, doneEvent)
		}
	}))
	defer srv.Close()

	p := NewProxy(Options{})
	_, err := p.ProxyChatCompletions(context.Background(), httptest.NewRecorder(), httptest.NewRequest("POST", "/", nil), Input{
		InitialRoute: router.ChannelRoute{ChannelID: 9, Provider: "vendor-x", BaseURL: srv.URL, FirstChunkTimeoutMs: 1000},
		Body:         []byte(`{"stream":true}`),
	})
	if !errors.Is(err, ErrStreamStarted) {
		t.Fatalf("err=%v want ErrStreamStarted", err)
	}
	partial, ok := PartialStatsFromError(err)
	if !ok || !partial.Committed || partial.ChannelID != 9 || partial.Provider != "vendor-x" || partial.UsageStatus != UsageStatusUnknown || partial.UsageReason != UsageReasonStreamInterrupted {
		t.Fatalf("partial=%+v ok=%t", partial, ok)
	}
}

func TestUsagePolicyReviewRegressions(t *testing.T) {
	t.Run("usage_first_keeps_timer_and_fails_over", func(t *testing.T) {
		var backupCalls atomic.Int32
		primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":20,\"completion_tokens\":5,\"total_tokens\":25}}\n\n")
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
			case <-time.After(350 * time.Millisecond):
				io.WriteString(w, primaryEvent+doneEvent)
			}
		}))
		defer primary.Close()
		backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			backupCalls.Add(1)
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, backupEvent+doneEvent)
		}))
		defer backup.Close()
		routes := router.New(fakeConfigLoader{values: map[string]string{
			"config:model:mappings:chat": `[{"id":2,"channel_id":2,"upstream_model_name":"chat","status":1}]`,
			"config:channel:2":           `{"id":2,"provider":"backup","base_url":"` + backup.URL + `","status":1,"api_keys":[{"id":2,"upstream_key":"local","status":1}]}`,
		}}, nil)
		p := NewProxy(Options{Router: routes, InjectStreamUsage: true})
		out := httptest.NewRecorder()
		stats, err := p.ProxyChatCompletions(context.Background(), out, httptest.NewRequest("POST", "/", nil), Input{
			RouteRequest: router.Request{GatewayModelName: "chat"},
			InitialRoute: router.ChannelRoute{ChannelID: 1, Provider: "primary", BaseURL: primary.URL, FirstChunkTimeoutMs: 80},
			Body:         []byte(`{"model":"chat","stream":true,"messages":[{"role":"user","content":"hi"}]}`),
		})
		if err != nil || backupCalls.Load() != 1 || stats.ChannelID != 2 || out.Body.String() != backupEvent+doneEvent {
			t.Fatalf("expected clean failover on usage_first, stats=%+v err=%v backup=%d body=%q", stats, err, backupCalls.Load(), out.Body.String())
		}
	})

	t.Run("reject_400_falls_back_same_channel", func(t *testing.T) {
		var saw []bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var b struct {
				StreamOptions struct {
					IncludeUsage bool `json:"include_usage"`
				} `json:"stream_options"`
			}
			_ = json.NewDecoder(r.Body).Decode(&b)
			saw = append(saw, b.StreamOptions.IncludeUsage)
			if b.StreamOptions.IncludeUsage {
				http.Error(w, "unsupported stream_options", http.StatusBadRequest)
				return
			}
			io.WriteString(w, primaryEvent+doneEvent)
		}))
		defer srv.Close()
		p := NewProxy(Options{InjectStreamUsage: true})
		out := httptest.NewRecorder()
		stats, err := p.ProxyChatCompletions(context.Background(), out, httptest.NewRequest("POST", "/", nil), Input{
			InitialRoute: router.ChannelRoute{ChannelID: 1, Provider: "p1", BaseURL: srv.URL, FirstChunkTimeoutMs: 500},
			Body:         []byte(`{"model":"chat","stream":true,"messages":[{"role":"user","content":"hi"}]}`),
		})
		if err != nil || len(saw) != 2 || !saw[0] || saw[1] || stats.UsageStatus != UsageStatusUnknown {
			t.Fatalf("expected 400 fallback [true,false] -> unknown, got saw=%v stats=%+v err=%v", saw, stats, err)
		}
	})

	t.Run("omitted_stream_uses_caller_mode", func(t *testing.T) {
		for _, streaming := range []bool{false, true} {
			req, err := buildUpstreamRequest(context.Background(), []byte(`{"model":"m","messages":[{"role":"user","content":"hi"}]}`), router.ChannelRoute{BaseURL: "http://127.0.0.1", UpstreamModelName: "m"}, streaming)
			if err != nil {
				t.Fatal(err)
			}
			var decoded map[string]any
			if err := json.NewDecoder(req.Body).Decode(&decoded); err != nil {
				t.Fatal(err)
			}
			if decoded["stream"] != streaming {
				t.Fatalf("streaming=%t got stream=%v", streaming, decoded["stream"])
			}
		}
	})

	t.Run("sync_timeout_and_write_error", func(t *testing.T) {
		slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
			case <-time.After(300 * time.Millisecond):
			}
		}))
		defer slow.Close()
		p := NewProxy(Options{})
		_, err := p.ProxySyncChatCompletions(context.Background(), httptest.NewRecorder(), httptest.NewRequest("POST", "/", nil), Input{
			InitialRoute: router.ChannelRoute{ChannelID: 3, Provider: "slow-sync", BaseURL: slow.URL, ReadTimeoutMs: 60},
			Body:         []byte(`{"model":"m","stream":false}`),
		})
		if !errors.Is(err, router.ErrNoAvailableChannel) {
			t.Fatalf("expected ErrNoAvailableChannel after sync timeout exhausted, got %v", err)
		}
		partial, ok := PartialStatsFromError(err)
		if !ok || !partial.HasUncertainAttempt || partial.ChannelID != 3 || partial.Provider != "slow-sync" || partial.UsageReason != UsageReasonUpstreamTimeout {
			t.Fatalf("partial=%+v ok=%t", partial, ok)
		}

		fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`)
		}))
		defer fast.Close()
		circuits := &observedRegistry{Registry: circuitbreaker.NewRegistry()}
		p2 := NewProxy(Options{Circuits: circuits})
		_, err = p2.ProxySyncChatCompletions(context.Background(), streamWriter{ResponseWriter: httptest.NewRecorder(), writeErr: io.ErrClosedPipe}, httptest.NewRequest("POST", "/", nil), Input{
			InitialRoute: router.ChannelRoute{ChannelID: 4, Provider: "fast-sync", BaseURL: fast.URL, ReadTimeoutMs: 500},
			Body:         []byte(`{"model":"m","stream":false}`),
		})
		if !errors.Is(err, ErrClientDisconnected) || len(circuits.failures) != 0 {
			t.Fatalf("sync write error must classify as client disconnect with 0 circuit failures, err=%v failures=%v", err, circuits.failures)
		}
	})

	t.Run("timeout_busy_attributes_to_timeout_channel", func(t *testing.T) {
		chA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(300 * time.Millisecond):
			}
		}))
		defer chA.Close()
		chB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "busy", http.StatusServiceUnavailable)
		}))
		defer chB.Close()
		routes := router.New(fakeConfigLoader{values: map[string]string{
			"config:model:mappings:chat": `[{"id":2,"channel_id":2,"upstream_model_name":"chat","status":1}]`,
			"config:channel:2":           `{"id":2,"provider":"ch-b","base_url":"` + chB.URL + `","status":1,"api_keys":[{"id":2,"upstream_key":"local","status":1}]}`,
		}}, nil)
		p := NewProxy(Options{Router: routes})
		_, err := p.ProxyChatCompletions(context.Background(), httptest.NewRecorder(), httptest.NewRequest("POST", "/", nil), Input{
			RouteRequest: router.Request{GatewayModelName: "chat"},
			InitialRoute: router.ChannelRoute{ChannelID: 1, Provider: "ch-a", BaseURL: chA.URL, FirstChunkTimeoutMs: 60},
			Body:         []byte(`{"model":"chat","stream":true}`),
		})
		partial, ok := PartialStatsFromError(err)
		if !ok || partial.ChannelID != 1 || partial.Provider != "ch-a" || partial.UsageReason != UsageReasonUpstreamTimeout || len(partial.Attempts) != 2 {
			t.Fatalf("expected timeout attribution on ch-a with 2 attempts, got partial=%+v ok=%t err=%v", partial, ok, err)
		}
	})
}
