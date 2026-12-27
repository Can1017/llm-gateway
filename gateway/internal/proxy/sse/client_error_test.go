package sse

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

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
				UpstreamKey:         "local",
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
				UpstreamKey:         "local",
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
