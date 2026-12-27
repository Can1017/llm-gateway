package sse

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

func TestUpstreamConnectionReuseWithConnectTimeout(t *testing.T) {
	var newConns atomic.Int64
	upstream := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if r.Header.Get("Accept") == "text/event-stream" {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n")
			_, _ = io.WriteString(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":2,\"total_tokens\":7}}\n\n")
			_, _ = io.WriteString(w, "data: [DONE]\n\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`)
	}))
	upstream.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			newConns.Add(1)
		}
	}
	upstream.Start()
	defer upstream.Close()

	proxy := NewProxy(Options{Logger: observability.NopLogger()})
	defer proxy.CloseIdleConnections()
	route := router.ChannelRoute{
		ChannelID:           1,
		BaseURL:             upstream.URL,
		UpstreamKey:         "sk-test",
		UpstreamModelName:   "mock",
		ConnectTimeoutMs:    2000,
		FirstChunkTimeoutMs: 2000,
		ReadTimeoutMs:       2000,
	}

	// Warm up one connection, then measure steady-state goroutines.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	if _, err := proxy.ProxyChatCompletions(context.Background(), rec, req, Input{
		InitialRoute: route,
		Body:         []byte(`{"model":"chat","stream":true,"messages":[{"role":"user","content":"hi"}]}`),
	}); err != nil {
		t.Fatalf("warmup SSE: %v", err)
	}
	runtime.GC()
	baseGoroutines := runtime.NumGoroutine()

	for i := 0; i < 60; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		if _, err := proxy.ProxyChatCompletions(context.Background(), rec, req, Input{
			InitialRoute: route,
			Body:         []byte(`{"model":"chat","stream":true,"messages":[{"role":"user","content":"hi"}]}`),
		}); err != nil {
			t.Fatalf("sse iter %d: %v", i, err)
		}
	}
	for i := 0; i < 40; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		if _, err := proxy.ProxySyncChatCompletions(context.Background(), rec, req, Input{
			InitialRoute: route,
			Body:         []byte(`{"model":"chat","stream":false,"messages":[{"role":"user","content":"hi"}]}`),
		}); err != nil {
			t.Fatalf("sync iter %d: %v", i, err)
		}
	}

	if got := newConns.Load(); got > 3 {
		t.Fatalf("expected HTTP keep-alive reuse across 101 requests, got newConns=%d", got)
	}

	proxy.CloseIdleConnections()
	waitGoroutinesSettled(t, baseGoroutines+6, 2*time.Second)
}

func TestSyncConnectTimeoutDoesNotAbortSlowRead(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		time.Sleep(300 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"slow-ok"}}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`)
	}))
	defer upstream.Close()

	proxy := NewProxy(Options{Logger: observability.NopLogger()})
	defer proxy.CloseIdleConnections()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

	stats, err := proxy.ProxySyncChatCompletions(context.Background(), rec, req, Input{
		InitialRoute: router.ChannelRoute{
			ChannelID:         1,
			BaseURL:           upstream.URL,
			UpstreamKey:       "sk-test",
			UpstreamModelName: "mock",
			ConnectTimeoutMs:  120,
			ReadTimeoutMs:     2000,
		},
		Body: []byte(`{"model":"chat","stream":false,"messages":[{"role":"user","content":"hi"}]}`),
	})
	if err != nil {
		t.Fatalf("expected slow sync read to succeed past ConnectTimeoutMs=120ms, got err=%v", err)
	}
	if rec.Code != http.StatusOK || stats.TotalTokens != 15 {
		t.Fatalf("status=%d stats=%+v", rec.Code, stats)
	}
}

func TestSyncReadTimeoutDoesNotLeakGoroutine(t *testing.T) {
	upstreamDone := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case <-time.After(300 * time.Millisecond):
		case <-r.Context().Done():
		case <-upstreamDone:
		}
	}))
	defer func() {
		close(upstreamDone)
		upstream.Close()
	}()

	proxy := NewProxy(Options{Logger: observability.NopLogger()})
	defer proxy.CloseIdleConnections()
	runtime.GC()
	baseGoroutines := runtime.NumGoroutine()

	route := router.ChannelRoute{
		ChannelID:         1,
		BaseURL:           upstream.URL,
		UpstreamKey:       "sk-test",
		UpstreamModelName: "mock",
		ConnectTimeoutMs:  500,
		ReadTimeoutMs:     40,
	}
	for i := 0; i < 20; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		_, err := proxy.ProxySyncChatCompletions(context.Background(), rec, req, Input{
			InitialRoute: route,
			Body:         []byte(`{"model":"chat","stream":false,"messages":[{"role":"user","content":"hi"}]}`),
		})
		partial, ok := PartialStatsFromError(err)
		if !ok || partial.UsageReason != UsageReasonUpstreamTimeout {
			t.Fatalf("iter %d: expected UsageReasonUpstreamTimeout, got err=%v partial=%+v", i, err, partial)
		}
	}

	proxy.CloseIdleConnections()
	waitGoroutinesSettled(t, baseGoroutines+6, 2*time.Second)
}

func waitGoroutinesSettled(t *testing.T, maxAllowed int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		runtime.GC()
		if runtime.NumGoroutine() <= maxAllowed {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("goroutines did not settle: got=%d maxAllowed=%d", runtime.NumGoroutine(), maxAllowed)
}

func TestSSEDoneDoesNotBlockOnDelayedEOF(t *testing.T) {
	sent, release := make(chan struct{}), make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{}],\"usage\":{\"prompt_tokens\":2,\"completion_tokens\":1,\"total_tokens\":3}}\n\ndata: [DONE]\n\n")
		w.(http.Flusher).Flush()
		close(sent)
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer upstream.Close()

	proxy := NewProxy(Options{Logger: observability.NopLogger()})
	defer proxy.CloseIdleConnections()

	rec := httptest.NewRecorder()
	done := make(chan struct {
		stats *Stats
		err   error
	}, 1)
	go func() {
		s, err := proxy.ProxyChatCompletions(context.Background(), rec, httptest.NewRequest(http.MethodPost, "/", nil), Input{
			InitialRoute: router.ChannelRoute{
				ChannelID:           1,
				BaseURL:             upstream.URL,
				ConnectTimeoutMs:    80,
				FirstChunkTimeoutMs: 200,
				ReadTimeoutMs:       80,
			},
			Body: []byte(`{}`),
		})
		done <- struct {
			stats *Stats
			err   error
		}{s, err}
	}()

	<-sent
	start := time.Now()
	select {
	case res := <-done:
		close(release)
		if res.err != nil || res.stats == nil || !res.stats.ResponseComplete || res.stats.TotalTokens != 3 || !strings.Contains(rec.Body.String(), "[DONE]") {
			t.Fatalf("unexpected result after %v: stats=%+v err=%v", time.Since(start), res.stats, res.err)
		}
	case <-time.After(150 * time.Millisecond):
		close(release)
		<-done
		t.Fatal("SSE stream blocked waiting for HTTP EOF after [DONE]")
	}
}

func TestSyncHTTP200TruncatedBodyMarksUncertain(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "128")
		_, _ = io.WriteString(w, "{")
	}))
	defer upstream.Close()

	proxy := NewProxy(Options{Logger: observability.NopLogger()})
	defer proxy.CloseIdleConnections()
	_, err := proxy.ProxySyncChatCompletions(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), Input{
		InitialRoute: router.ChannelRoute{
			ChannelID:        1,
			BaseURL:          upstream.URL,
			ConnectTimeoutMs: 500,
			ReadTimeoutMs:    500,
		},
		Body: []byte(`{}`),
	})
	partial, ok := PartialStatsFromError(err)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected io.ErrUnexpectedEOF, got %v", err)
	}
	if !ok || !partial.HasUncertainAttempt || partial.UsageReason != UsageReasonStreamInterrupted {
		t.Fatalf("expected uncertain truncated attempt, got ok=%v partial=%+v", ok, partial)
	}
}

type singleCloseTestBody struct {
	started, release chan struct{}
	closes           atomic.Int32
}

func (b *singleCloseTestBody) Read([]byte) (int, error) {
	<-b.started
	return 0, io.ErrUnexpectedEOF
}

func (b *singleCloseTestBody) Close() error {
	if b.closes.Add(1) == 1 {
		close(b.started)
		<-b.release
	}
	return nil
}

type singleCloseTestTransport struct{ body *singleCloseTestBody }

func (rt singleCloseTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{Request: req, StatusCode: http.StatusOK, Body: rt.body, Header: http.Header{}}, nil
}

func TestSyncCustomBodySingleCloseOnTimeout(t *testing.T) {
	body := &singleCloseTestBody{started: make(chan struct{}), release: make(chan struct{})}
	proxy := NewProxy(Options{Logger: observability.NopLogger()})
	proxy.client.Transport = singleCloseTestTransport{body: body}
	timer := time.AfterFunc(150*time.Millisecond, func() { close(body.release) })
	defer func() {
		if timer.Stop() {
			close(body.release)
		}
	}()
	_, _ = proxy.syncOnce(context.Background(), httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), []byte(`{}`), router.ChannelRoute{
		BaseURL:       "http://example.invalid",
		ReadTimeoutMs: 30,
	})
	if got := body.closes.Load(); got != 1 {
		t.Fatalf("expected custom body Close() called once, got %d", got)
	}
}

type cancelOnDoneFlushWriter struct {
	*httptest.ResponseRecorder
	cancel context.CancelFunc
}

func (w *cancelOnDoneFlushWriter) Flush() {
	w.ResponseRecorder.Flush()
	if strings.HasSuffix(w.Body.String(), "data: [DONE]\n\n") {
		w.cancel()
	}
}

func TestSSECancelDuringSuccessfulDoneFlushKeepsVerifiedUsage(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}],\"usage\":{\"prompt_tokens\":2,\"completion_tokens\":1,\"total_tokens\":3}}\n\ndata: [DONE]\n\n")
	}))
	defer upstream.Close()

	proxy := NewProxy(Options{Logger: observability.NopLogger()})
	defer proxy.CloseIdleConnections()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rec := &cancelOnDoneFlushWriter{ResponseRecorder: httptest.NewRecorder(), cancel: cancel}
	stats, err := proxy.ProxyChatCompletions(ctx, rec, httptest.NewRequest(http.MethodPost, "/", nil).WithContext(ctx), Input{
		InitialRoute: router.ChannelRoute{ChannelID: 1, BaseURL: upstream.URL, FirstChunkTimeoutMs: 500},
		Body:         []byte(`{}`),
	})
	if err != nil || stats == nil || !stats.ResponseComplete || stats.UsageStatus != UsageStatusKnown || stats.TotalTokens != 3 {
		t.Fatalf("expected complete verified usage on cancel after [DONE] flush, got stats=%+v err=%v", stats, err)
	}
}

func TestSyncResponseExactAndOverSizeLimit(t *testing.T) {
	prefix := `{"choices":[{"message":{"content":"`
	suffix := `"}}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`
	exactPad := maxUpstreamResponseBytes - len(prefix) - len(suffix)
	exactPayload := prefix + strings.Repeat("a", exactPad) + suffix
	overPayload := prefix + strings.Repeat("a", exactPad+1) + suffix

	if len(exactPayload) != maxUpstreamResponseBytes {
		t.Fatalf("exactPayload len=%d want=%d", len(exactPayload), maxUpstreamResponseBytes)
	}

	var serveOver atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		if serveOver.Load() {
			_, _ = io.WriteString(w, overPayload)
			return
		}
		_, _ = io.WriteString(w, exactPayload)
	}))
	defer upstream.Close()

	proxy := NewProxy(Options{Logger: observability.NopLogger()})
	defer proxy.CloseIdleConnections()
	route := router.ChannelRoute{ChannelID: 1, BaseURL: upstream.URL, ReadTimeoutMs: 3000}

	recExact := httptest.NewRecorder()
	stats, err := proxy.ProxySyncChatCompletions(context.Background(), recExact, httptest.NewRequest(http.MethodPost, "/", nil), Input{
		InitialRoute: route,
		Body:         []byte(`{}`),
	})
	if err != nil || recExact.Code != http.StatusOK || !stats.ResponseComplete || stats.TotalTokens != 3 {
		t.Fatalf("exact-limit sync failed: code=%d stats=%+v err=%v", recExact.Code, stats, err)
	}

	serveOver.Store(true)
	recOver := httptest.NewRecorder()
	_, err = proxy.ProxySyncChatCompletions(context.Background(), recOver, httptest.NewRequest(http.MethodPost, "/", nil), Input{
		InitialRoute: route,
		Body:         []byte(`{}`),
	})
	partial, ok := PartialStatsFromError(err)
	if !errors.Is(err, ErrUpstreamResponseTooLarge) {
		t.Fatalf("expected ErrUpstreamResponseTooLarge, got err=%v", err)
	}
	if recOver.Body.Len() != 0 {
		t.Fatalf("expected no truncated body written before error, got %d bytes", recOver.Body.Len())
	}
	if !ok || !partial.HasUncertainAttempt {
		t.Fatalf("expected uncertain attempt on oversized HTTP 200 body, got ok=%v partial=%+v", ok, partial)
	}
}
