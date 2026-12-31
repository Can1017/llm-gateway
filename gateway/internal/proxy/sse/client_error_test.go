package sse

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/circuitbreaker"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

func TestUpstreamClient4xxDoesNotTripCircuitOrFailover(t *testing.T) {
	const errBody = `{"error":{"message":"request (40000 tokens) exceeds the available context size (32768 tokens)","type":"invalid_request_error"}}`
	for _, stream := range []bool{false, true} {
		name := "sync"
		if stream {
			name = "stream"
		}
		t.Run(name, func(t *testing.T) {
			hits := 0
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits++
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(errBody))
			}))
			defer upstream.Close()

			circuits := &observedRegistry{Registry: circuitbreaker.NewRegistry()}
			route := router.ChannelRoute{
				ChannelID:         42,
				Provider:          "ollama",
				BaseURL:           upstream.URL,
				UpstreamModelName: "local",
				ModelType:         config.ModelTypeNamed,
				UpstreamKey:       "local",
				ConnectTimeoutMs:  2000,
				ReadTimeoutMs:     2000,
			}
			// No backup router configured: a failover attempt would replace the error with ErrNoAvailableChannel.
			p := NewProxy(Options{
				Circuits: circuits,
				Logger:   observability.NopLogger(),
			})
			defer p.CloseIdleConnections()

			for i := 0; i < 6; i++ {
				rec := httptest.NewRecorder()
				body := []byte(`{"model":"local","messages":[{"role":"user","content":"hi"}]}`)
				req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
				in := Input{
					RouteRequest: router.Request{GatewayModelName: "local"},
					InitialRoute: route,
					Body:         body,
				}
				var err error
				if stream {
					_, err = p.ProxyChatCompletions(context.Background(), rec, req, in)
				} else {
					_, err = p.ProxySyncChatCompletions(context.Background(), rec, req, in)
				}
				var clientErr *UpstreamClientError
				if !errors.As(err, &clientErr) {
					t.Fatalf("call %d: expected *UpstreamClientError, got %v", i, err)
				}
				if clientErr.StatusCode != http.StatusBadRequest || string(clientErr.Body) != errBody {
					t.Fatalf("call %d: unexpected clientErr=%+v", i, clientErr)
				}
				if strings.Contains(clientErr.Error(), "exceeds the available") {
					t.Fatalf("call %d: Error() must not expose raw upstream body: %s", i, clientErr.Error())
				}
			}
			if hits != 6 {
				t.Fatalf("expected exactly 6 upstream hits (no failover), got %d", hits)
			}
			if len(circuits.failures) != 0 || circuits.IsOpen(42) {
				t.Fatalf("expected 0 circuit failures and closed circuit, got failures=%v open=%v", circuits.failures, circuits.IsOpen(42))
			}
		})
	}
}

func TestUpstreamAuthRateLimitAnd5xxStillTripCircuit(t *testing.T) {
	for _, code := range []int{http.StatusUnauthorized, http.StatusTooManyRequests, http.StatusBadGateway} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(code)
				_, _ = w.Write([]byte(`{"error":{"message":"fault"}}`))
			}))
			defer upstream.Close()

			circuits := &observedRegistry{Registry: circuitbreaker.NewRegistry()}
			route := router.ChannelRoute{
				ChannelID:         77,
				Provider:          "ollama",
				BaseURL:           upstream.URL,
				UpstreamModelName: "local",
				ModelType:         config.ModelTypeNamed,
				UpstreamKey:       "local",
				ConnectTimeoutMs:  2000,
				ReadTimeoutMs:     2000,
			}
			p := NewProxy(Options{
				Circuits: circuits,
				Logger:   observability.NopLogger(),
			})
			defer p.CloseIdleConnections()

			rec := httptest.NewRecorder()
			body := []byte(`{"model":"local"}`)
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
			_, err := p.ProxySyncChatCompletions(context.Background(), rec, req, Input{
				RouteRequest: router.Request{GatewayModelName: "local"},
				InitialRoute: route,
				Body:         body,
			})
			var clientErr *UpstreamClientError
			if errors.As(err, &clientErr) {
				t.Fatalf("status %d must not be treated as UpstreamClientError", code)
			}
			if len(circuits.failures) == 0 {
				t.Fatalf("status %d must still record circuit failure", code)
			}
		})
	}
}

func TestUpstreamRedirectsRefusedWithoutSecondPost(t *testing.T) {
	for _, code := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		for _, stream := range []bool{false, true} {
			name := http.StatusText(code)
			if stream {
				name += "_stream"
			} else {
				name += "_sync"
			}
			t.Run(name, func(t *testing.T) {
				hits := 0
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					hits++
					if hits == 1 {
						w.Header().Set("Location", "/second")
						w.WriteHeader(code)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(`{"choices":[],"usage":{"prompt_tokens":4,"completion_tokens":2,"total_tokens":6}}`))
				}))
				defer upstream.Close()

				p := NewProxy(Options{Logger: observability.NopLogger()})
				defer p.CloseIdleConnections()
				route := router.ChannelRoute{
					ChannelID:         55,
					Provider:          "mock",
					BaseURL:           upstream.URL,
					UpstreamModelName: "probe",
					ModelType:         config.ModelTypeNamed,
					UpstreamKey:       "k",
					ConnectTimeoutMs:  2000,
					ReadTimeoutMs:     2000,
				}
				rec := httptest.NewRecorder()
				body := []byte(`{"model":"probe","messages":[{"role":"user","content":"hi"}]}`)
				req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
				in := Input{RouteRequest: router.Request{GatewayModelName: "probe"}, InitialRoute: route, Body: body}
				var err error
				if stream {
					_, err = p.ProxyChatCompletions(context.Background(), rec, req, in)
				} else {
					_, err = p.ProxySyncChatCompletions(context.Background(), rec, req, in)
				}
				if err == nil {
					t.Fatalf("expected error on redirect %d", code)
				}
				if hits != 1 {
					t.Fatalf("expected exactly 1 upstream POST (no redirect follow), got %d", hits)
				}
			})
		}
	}
}

func TestUpstreamRequestIDHeaderCapturedSeparately(t *testing.T) {
	for _, stream := range []bool{false, true} {
		name := "sync"
		if stream {
			name = "stream"
		}
		t.Run(name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Request-Id", "prov-uuid-12345")
				if stream {
					w.Header().Set("Content-Type", "text/event-stream")
					_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}],\"usage\":{\"prompt_tokens\":4,\"completion_tokens\":2,\"total_tokens\":6}}\n\ndata: [DONE]\n\n"))
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"choices":[],"usage":{"prompt_tokens":4,"completion_tokens":2,"total_tokens":6}}`))
			}))
			defer upstream.Close()

			p := NewProxy(Options{Logger: observability.NopLogger()})
			defer p.CloseIdleConnections()
			route := router.ChannelRoute{
				ChannelID:         66,
				Provider:          "mock",
				BaseURL:           upstream.URL,
				UpstreamModelName: "probe",
				ModelType:         config.ModelTypeNamed,
				UpstreamKey:       "k",
				ConnectTimeoutMs:  2000,
				ReadTimeoutMs:     2000,
			}
			rec := httptest.NewRecorder()
			body := []byte(`{"model":"probe","messages":[{"role":"user","content":"hi"}]}`)
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
			in := Input{RouteRequest: router.Request{GatewayModelName: "probe"}, InitialRoute: route, Body: body}
			var (
				stats *Stats
				err   error
			)
			if stream {
				stats, err = p.ProxyChatCompletions(context.Background(), rec, req, in)
			} else {
				stats, err = p.ProxySyncChatCompletions(context.Background(), rec, req, in)
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if stats.UpstreamRequestID != "prov-uuid-12345" {
				t.Fatalf("got stats.UpstreamRequestID=%q", stats.UpstreamRequestID)
			}
			if rec.Header().Get("X-Upstream-Request-Id") != "prov-uuid-12345" {
				t.Fatalf("missing X-Upstream-Request-Id header: %v", rec.Header())
			}
			if len(stats.Attempts) != 1 || stats.Attempts[0].UpstreamRequestID != "prov-uuid-12345" {
				t.Fatalf("attempt record missing upstreamRequestId: %+v", stats.Attempts)
			}
		})
	}
}

func TestMixedTimeoutThen400PreservesUncertainAttempt(t *testing.T) {
	for _, stream := range []bool{false, true} {
		name := "sync"
		if stream {
			name = "stream"
		}
		t.Run(name, func(t *testing.T) {
			var hits atomic.Int64
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if hits.Add(1) == 1 {
					time.Sleep(350 * time.Millisecond)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":{"message":"bad request on ch2"}}`))
			}))
			defer upstream.Close()

			// Exercise failoverLoop directly via a minimal router using mockConfigStore.
			p := NewProxy(Options{
				Logger: observability.NopLogger(),
			})
			defer p.CloseIdleConnections()
			ch1 := router.ChannelRoute{
				ChannelID:           101,
				Provider:            "provA",
				BaseURL:             upstream.URL,
				UpstreamModelName:   "probe",
				ModelType:           config.ModelTypeNamed,
				UpstreamKey:         "k1",
				ConnectTimeoutMs:    1000,
				ReadTimeoutMs:       120,
				FirstChunkTimeoutMs: 120,
			}
			ch2 := router.ChannelRoute{
				ChannelID:           102,
				Provider:            "provB",
				BaseURL:             upstream.URL,
				UpstreamModelName:   "probe",
				ModelType:           config.ModelTypeNamed,
				UpstreamKey:         "k2",
				ConnectTimeoutMs:    1000,
				ReadTimeoutMs:       1000,
				FirstChunkTimeoutMs: 1000,
			}
			p.router = router.New(twoChannelStoreForSSE{routes: []router.ChannelRoute{ch1, ch2}}, nil)
			rec := httptest.NewRecorder()
			body := []byte(`{"model":"probe","messages":[{"role":"user","content":"hi"}]}`)
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
			in := Input{
				RouteRequest: router.Request{GatewayModelName: "probe"},
				InitialRoute: ch1,
				Body:         body,
			}
			var err error
			if stream {
				_, err = p.ProxyChatCompletions(context.Background(), rec, req, in)
			} else {
				_, err = p.ProxySyncChatCompletions(context.Background(), rec, req, in)
			}
			var clientErr *UpstreamClientError
			if !errors.As(err, &clientErr) {
				t.Fatalf("expected *UpstreamClientError, got %v", err)
			}
			partial, ok := PartialStatsFromError(err)
			if !ok {
				t.Fatalf("expected partial stats")
			}
			if !partial.HasUncertainAttempt || partial.ChannelID != 101 || partial.Provider != "provA" {
				t.Fatalf("expected uncertain attempt attributed to ch1 (101/provA), got %+v", partial)
			}
			if len(partial.Attempts) != 2 || hits.Load() != 2 {
				t.Fatalf("expected 2 attempts and 2 hits, got attempts=%d hits=%d", len(partial.Attempts), hits.Load())
			}
		})
	}
}

type twoChannelStoreForSSE struct {
	routes []router.ChannelRoute
}

func (s twoChannelStoreForSSE) Get(_ context.Context, key string) (string, error) {
	if key == "config:model:mappings:probe" {
		mappings := make([]map[string]any, 0, len(s.routes))
		for i, r := range s.routes {
			mappings = append(mappings, map[string]any{
				"id": i + 1, "channel_id": r.ChannelID, "status": 1, "weight": 10, "upstream_model_name": r.UpstreamModelName,
			})
		}
		raw, err := json.Marshal(mappings)
		return string(raw), err
	}
	for _, r := range s.routes {
		if key == "config:channel:"+itoa(r.ChannelID) {
			raw, err := json.Marshal(map[string]any{
				"id": r.ChannelID, "status": 1, "base_url": r.BaseURL, "provider": r.Provider,
				"connect_timeout_ms": r.ConnectTimeoutMs, "read_timeout_ms": r.ReadTimeoutMs,
				"first_chunk_timeout_ms": r.FirstChunkTimeoutMs,
				"api_keys":               []map[string]any{{"id": 1, "status": 1, "upstream_key": r.UpstreamKey}},
			})
			return string(raw), err
		}
	}
	return "", router.ErrChannelConfigMissing
}

func itoa(v int64) string {
	return string(bytes.TrimSpace([]byte(strings.TrimSpace(func() string {
		var buf [20]byte
		i := len(buf)
		for {
			i--
			buf[i] = byte('0' + v%10)
			v /= 10
			if v == 0 {
				return string(buf[i:])
			}
		}
	}()))))
}

func TestUncertainAuditKeepsOriginalHTTPMetadata(t *testing.T) {
	a := router.ChannelRoute{ChannelID: 1, Provider: "A", UpstreamModelName: "probe", UpstreamKey: "k"}
	b := router.ChannelRoute{ChannelID: 2, Provider: "B", UpstreamModelName: "probe", UpstreamKey: "k"}
	p := NewProxy(Options{Router: router.New(twoChannelStoreForSSE{routes: []router.ChannelRoute{a, b}}, nil)})
	attempt := func(_ context.Context, _ http.ResponseWriter, _ *http.Request, _ []byte, route router.ChannelRoute) (*attemptStats, error) {
		if route.ChannelID == 1 {
			return &attemptStats{UpstreamAccepted: true, UpstreamStatusCode: 200, UpstreamRequestID: "req-A"}, ErrFirstChunkTimeout
		}
		return &attemptStats{UpstreamStatusCode: 400, UpstreamRequestID: "req-B"}, &UpstreamClientError{StatusCode: 400}
	}
	_, err := p.failoverLoop(context.Background(), httptest.NewRecorder(), httptest.NewRequest("POST", "/", nil),
		Input{InitialRoute: a, RouteRequest: router.Request{GatewayModelName: "probe"}}, attempt, true)
	s, ok := PartialStatsFromError(err)
	if !ok || s.ChannelID != 1 || s.UpstreamStatusCode != 200 || s.UpstreamRequestID != "req-A" || len(s.Attempts) != 2 || s.Attempts[1].UpstreamRequestID != "req-B" {
		t.Fatalf("mixed upstream audit: %+v, %v", s, err)
	}
}
