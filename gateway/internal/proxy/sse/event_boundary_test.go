package sse

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

const doneEvent = "data: [DONE]\n\n"
const primaryEvent = "data: {\"choices\":[{\"delta\":{\"content\":\"primary\"}}]}\n\n"
const backupEvent = "data: {\"choices\":[{\"delta\":{\"content\":\"backup\"}}]}\n\n"

func TestEventBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, prefix, tail               string
		slow, switchChannel, interrupted bool
	}{
		{"slow_headers", "", primaryEvent + doneEvent, true, true, false},
		{"heartbeat", ": ping\n\n", primaryEvent + doneEvent, true, true, false},
		{"missing_separator", "data: partial\n", "\n" + doneEvent, true, true, false},
		{"early_eof", ": ping\n\n", "", false, true, false},
		{"partial_eof", "data: partial\n", "", false, true, false},
		{"committed_eof", primaryEvent, "", false, false, true},
		{"incomplete_done", primaryEvent, "data: [DONE]\n", false, false, true},
		{"slow_tail", primaryEvent, doneEvent, true, false, false},
		{"normal", primaryEvent, doneEvent, false, false, false},
		{"oversized_first", "", strings.Repeat("data: xxxxxxxxxxxxxxx\n", 60000) + "\n" + doneEvent, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var backupCalls atomic.Int32
			primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.Copy(io.Discard, r.Body)
				w.Header().Set("Content-Type", "text/event-stream")
				if tc.prefix != "" {
					io.WriteString(w, tc.prefix)
					w.(http.Flusher).Flush()
				}
				if tc.slow {
					select {
					case <-r.Context().Done():
						return
					case <-time.After(240 * time.Millisecond):
					}
				}
				io.WriteString(w, tc.tail)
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
				"config:channel:2":           fmt.Sprintf(`{"id":2,"base_url":%q,"status":1,"api_keys":[{"id":2,"upstream_key":"local","status":1}]}`, backup.URL),
			}}, nil)
			p := NewProxy(Options{Router: routes})
			out := httptest.NewRecorder()
			req := httptest.NewRequest("POST", "/v1/chat/completions", nil)
			stats, err := p.ProxyChatCompletions(req.Context(), out, req, Input{
				RouteRequest: router.Request{GatewayModelName: "chat"},
				InitialRoute: router.ChannelRoute{ChannelID: 1, BaseURL: primary.URL, FirstChunkTimeoutMs: 80, ConnectTimeoutMs: 1000},
				Body:         []byte(`{"stream":true}`),
			})
			got := out.Body.String()
			t.Logf("backup=%d bytes=%d interrupted=%t", backupCalls.Load(), len(got), errors.Is(err, ErrStreamStarted))
			switch {
			case tc.interrupted:
				if backupCalls.Load() != 0 || !errors.Is(err, ErrStreamStarted) || stats != nil || got != primaryEvent {
					t.Errorf("expected interrupted primary only, stats=%+v err=%v body=%.120q", stats, err, got)
				}
			case tc.switchChannel:
				if err != nil || stats == nil || stats.AttemptCount != 2 || stats.ChannelID != 2 || backupCalls.Load() != 1 || got != backupEvent+doneEvent {
					t.Errorf("expected only complete backup events, stats=%+v err=%v body=%.120q", stats, err, got)
				}
			default:
				if err != nil || stats == nil || stats.AttemptCount != 1 || backupCalls.Load() != 0 || got != primaryEvent+doneEvent {
					t.Errorf("expected complete primary events, stats=%+v err=%v body=%.120q", stats, err, got)
				}
			}
		})
	}
}

func TestEventUsageAndHeaderTime(t *testing.T) {
	const body = ": wait\r\n\r\nevent: message\r\ndata: {\"usage\":\r\ndata: {\"total_tokens\":7}}\r\n\r\ndata:[DONE]\r\n\r\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(40 * time.Millisecond)
		io.WriteString(w, body)
	}))
	defer srv.Close()
	out := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/", nil)
	stats, err := NewProxy(Options{}).ProxyChatCompletions(req.Context(), out, req, Input{
		InitialRoute: router.ChannelRoute{ChannelID: 1, BaseURL: srv.URL, FirstChunkTimeoutMs: 500}, Body: []byte("{}"),
	})
	if err != nil || stats == nil || stats.TotalTokens != 7 || stats.TTFBMs < 35 || !strings.HasSuffix(strings.ReplaceAll(out.Body.String(), "\r\n", "\n"), "data:[DONE]\n\n") {
		t.Fatalf("stats=%+v err=%v body=%q", stats, err, out.Body.String())
	}
}

func TestEventCancelDuringHeaders(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ended := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		cancel()
		select {
		case <-r.Context().Done():
			close(ended)
		case <-time.After(time.Second):
		}
	}))
	defer srv.Close()
	req := httptest.NewRequest("POST", "/", nil).WithContext(ctx)
	_, err := NewProxy(Options{}).ProxyChatCompletions(context.Background(), httptest.NewRecorder(), req, Input{
		InitialRoute: router.ChannelRoute{ChannelID: 1, BaseURL: srv.URL, FirstChunkTimeoutMs: 500}, Body: []byte("{}"),
	})
	if !errors.Is(err, ErrClientDisconnected) {
		t.Fatalf("err=%v", err)
	}
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Fatal("upstream still running")
	}
}
