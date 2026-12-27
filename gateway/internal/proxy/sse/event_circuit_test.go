package sse

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/circuitbreaker"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

// Record the reason while exercising the real circuit state machine.
type observedRegistry struct {
	*circuitbreaker.Registry
	failures []circuitbreaker.FailureReason
}

func (c *observedRegistry) OnUpstreamFailure(id int64, reason circuitbreaker.FailureReason) {
	c.failures = append(c.failures, reason)
	c.Registry.OnUpstreamFailure(id, reason)
}

type streamWriter struct {
	http.ResponseWriter
	writeErr, flushErr error
	afterFlush         func()
}

func (w streamWriter) Write(b []byte) (int, error) {
	if w.writeErr != nil {
		return 0, w.writeErr
	}
	return w.ResponseWriter.Write(b)
}

func (w streamWriter) Flush() { _ = w.FlushError() }

func (w streamWriter) FlushError() error {
	if w.afterFlush != nil {
		w.afterFlush()
	}
	return w.flushErr
}

func TestEventCircuitAfterCommit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, primaryEvent)
		if r.URL.Path == "/ok/v1/chat/completions" {
			io.WriteString(w, doneEvent)
		}
	}))
	defer srv.Close()

	for _, tc := range []struct {
		name                       string
		writer                     streamWriter
		cancelClient, cancelParent bool
		wantErr                    error
		wantFailure                bool
	}{
		{name: "upstream_eof", wantErr: ErrStreamStarted, wantFailure: true},
		{name: "downstream_write", writer: streamWriter{writeErr: io.ErrClosedPipe}, wantErr: ErrClientDisconnected},
		{name: "downstream_flush", writer: streamWriter{flushErr: io.ErrClosedPipe}, wantErr: ErrClientDisconnected},
		{name: "client_cancel", cancelClient: true, wantErr: ErrClientDisconnected},
		{name: "parent_cancel", cancelParent: true, wantErr: ErrStreamStarted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			circuits := &observedRegistry{Registry: circuitbreaker.NewRegistry()}
			p := NewProxy(Options{Circuits: circuits})
			url := srv.URL + "/ok"
			if tc.wantFailure {
				url = srv.URL
			}
			// No router is configured: a retry would replace the original error with ErrNoAvailableChannel.
			for i := 1; i <= 3; i++ {
				req := httptest.NewRequest("POST", "/", nil)
				parent, cancel := context.WithCancel(context.Background())
				defer cancel()
				w := tc.writer
				w.ResponseWriter = httptest.NewRecorder()
				if tc.cancelClient {
					ctx, disconnect := context.WithCancel(req.Context())
					defer disconnect()
					req = req.WithContext(ctx)
					w.afterFlush = disconnect
				}
				if tc.cancelParent {
					w.afterFlush = cancel
				}
				stats, err := p.ProxyChatCompletions(parent, w, req, Input{
					InitialRoute: router.ChannelRoute{ChannelID: 7, BaseURL: url, FirstChunkTimeoutMs: 1000},
					Body:         []byte(`{"stream":true}`),
				})
				if stats != nil || !errors.Is(err, tc.wantErr) {
					t.Fatalf("stats=%+v err=%v want %v", stats, err, tc.wantErr)
				}
				wantCount := 0
				if tc.wantFailure {
					wantCount = i
				}
				if len(circuits.failures) != wantCount || (tc.wantFailure && circuits.failures[i-1] != circuitbreaker.FailureUpstreamStream) {
					t.Fatalf("failures=%v want %d upstream stream failures", circuits.failures, wantCount)
				}
				if circuits.IsOpen(7) != (tc.wantFailure && i == 3) {
					t.Fatalf("unexpected state %s on request %d", circuits.State(7), i)
				}
				t.Logf("request=%d failures=%d state=%s", i, len(circuits.failures), circuits.State(7))
			}
		})
	}
}
