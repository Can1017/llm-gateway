package sse

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/circuitbreaker"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

type recordingCircuitObserver struct {
	mu       sync.Mutex
	failures []struct {
		channelID int64
		reason    circuitbreaker.FailureReason
	}
}

func (o *recordingCircuitObserver) OnUpstreamSuccess(_ int64) {}

func (o *recordingCircuitObserver) OnUpstreamFailure(channelID int64, reason circuitbreaker.FailureReason) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.failures = append(o.failures, struct {
		channelID int64
		reason    circuitbreaker.FailureReason
	}{channelID: channelID, reason: reason})
}

func TestProxyStreamIdleTimeoutAbortsStalledStream(t *testing.T) {
	release := make(chan struct{})

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hello\"}}]}\n\n")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer upstream.Close()
	defer close(release)

	observer := &recordingCircuitObserver{}
	proxy := NewProxy(Options{
		Logger:            observability.NopLogger(),
		Circuits:          observer,
		StreamIdleTimeout: 80 * time.Millisecond,
	})
	recorder := httptest.NewRecorder()
	started := time.Now()

	_, err := proxy.ProxyChatCompletions(
		context.Background(),
		recorder,
		httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil),
		Input{
			InitialRoute: router.ChannelRoute{
				ChannelID:           11,
				BaseURL:             upstream.URL,
				UpstreamKey:         "sk-upstream",
				UpstreamModelName:   "test-model",
				FirstChunkTimeoutMs: 1000,
				ConnectTimeoutMs:    1000,
				ReadTimeoutMs:       5000,
			},
			Body: []byte(`{"model":"test-model","messages":[{"role":"user","content":"hi"}],"stream":true}`),
		},
	)
	elapsed := time.Since(started)
	if err == nil {
		t.Fatal("expected stream idle timeout error, got nil")
	}
	if elapsed >= 600*time.Millisecond {
		t.Fatalf("expected prompt abort, took %v", elapsed)
	}
	if !errors.Is(err, ErrStreamStarted) {
		t.Fatalf("expected ErrStreamStarted, got %v", err)
	}
	if !errors.Is(err, ErrStreamIdleTimeout) {
		t.Fatalf("expected ErrStreamIdleTimeout, got %v", err)
	}

	partial, ok := PartialStatsFromError(err)
	if !ok {
		t.Fatalf("expected partial stats on error: %v", err)
	}
	if !partial.Committed || !partial.HasUncertainAttempt || partial.UsageReason != UsageReasonStreamInterrupted || partial.AttemptCount != 1 {
		t.Fatalf("unexpected partial stats: %+v", partial)
	}

	observer.mu.Lock()
	defer observer.mu.Unlock()
	if len(observer.failures) != 1 || observer.failures[0].channelID != 11 || observer.failures[0].reason != circuitbreaker.FailureUpstreamStream {
		t.Fatalf("unexpected circuit failures: %+v", observer.failures)
	}
}

func TestProxyStreamIdleTimeoutResetsPerEvent(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		chunks := []string{
			"data: {\"choices\":[{\"delta\":{\"content\":\"1\"}}]}\n\n",
			": keep-alive\n\n",
			"data: {\"choices\":[{\"delta\":{\"content\":\"2\"}}]}\n\n",
			"data: {\"choices\":[{\"delta\":{\"content\":\"3\"}}]}\n\n",
			"data: [DONE]\n\n",
		}
		for i, chunk := range chunks {
			if i > 0 {
				time.Sleep(50 * time.Millisecond)
			}
			_, _ = io.WriteString(w, chunk)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
	}))
	defer upstream.Close()

	proxy := NewProxy(Options{
		Logger:            observability.NopLogger(),
		StreamIdleTimeout: 120 * time.Millisecond,
	})
	recorder := httptest.NewRecorder()

	stats, err := proxy.ProxyChatCompletions(
		context.Background(),
		recorder,
		httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil),
		Input{
			InitialRoute: router.ChannelRoute{
				ChannelID:           12,
				BaseURL:             upstream.URL,
				UpstreamKey:         "sk-upstream",
				UpstreamModelName:   "test-model",
				FirstChunkTimeoutMs: 1000,
				ConnectTimeoutMs:    1000,
				ReadTimeoutMs:       100,
			},
			Body: []byte(`{"model":"test-model","messages":[{"role":"user","content":"hi"}],"stream":true}`),
		},
	)
	if err != nil {
		t.Fatalf("ProxyChatCompletions: %v", err)
	}
	if !stats.ResponseComplete {
		t.Fatalf("expected ResponseComplete=true, got %+v", stats)
	}
	if !strings.Contains(recorder.Body.String(), "data: [DONE]") {
		t.Fatalf("expected [DONE] in body, got %q", recorder.Body.String())
	}
}
