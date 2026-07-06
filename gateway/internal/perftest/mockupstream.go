package perftest

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"time"
)

// MockBehavior controls how a mock upstream responds.
type MockBehavior int

const (
	MockBehaviorOK MockBehavior = iota
	MockBehaviorSlowFirstChunk
	MockBehaviorHTTP503
	MockBehaviorHang
)

// MockUpstream is an httptest-backed upstream that tracks concurrent SSE connections.
type MockUpstream struct {
	channelID int64

	Behavior        MockBehavior
	FirstChunkDelay time.Duration
	StreamHold      time.Duration
	ChunkInterval   time.Duration

	activeConnections atomic.Int64
	maxConnections    atomic.Int64
	requestCount      atomic.Int64
}

func NewMockUpstream(behavior MockBehavior) *MockUpstream {
	return &MockUpstream{
		Behavior:        behavior,
		FirstChunkDelay: 0,
		StreamHold:      5 * time.Second,
		ChunkInterval:   500 * time.Millisecond,
	}
}

func (m *MockUpstream) ActiveConnections() int64 {
	return m.activeConnections.Load()
}

func (m *MockUpstream) MaxConnections() int64 {
	return m.maxConnections.Load()
}

func (m *MockUpstream) RequestCount() int64 {
	return m.requestCount.Load()
}

func (m *MockUpstream) ChannelID() int64 {
	return m.channelID
}

func (m *MockUpstream) Server() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(m.serve))
}

func (m *MockUpstream) serve(w http.ResponseWriter, r *http.Request) {
	m.requestCount.Add(1)

	switch m.Behavior {
	case MockBehaviorHTTP503:
		http.Error(w, "upstream unavailable", http.StatusServiceUnavailable)
		return
	case MockBehaviorHang:
		<-r.Context().Done()
		return
	}

	current := m.activeConnections.Add(1)
	defer m.activeConnections.Add(-1)
	for {
		prev := m.maxConnections.Load()
		if current <= prev || m.maxConnections.CompareAndSwap(prev, current) {
			break
		}
	}

	if m.FirstChunkDelay > 0 {
		select {
		case <-time.After(m.FirstChunkDelay):
		case <-r.Context().Done():
			return
		}
	}

	if m.Behavior == MockBehaviorSlowFirstChunk {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		select {
		case <-time.After(3 * time.Second):
		case <-r.Context().Done():
			return
		}
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}

	deadline := time.Now().Add(m.StreamHold)
	ticker := time.NewTicker(m.ChunkInterval)
	defer ticker.Stop()

	writeChunk := func(payload string) bool {
		if _, err := io.WriteString(w, payload); err != nil {
			return false
		}
		if flusher != nil {
			flusher.Flush()
		}
		return true
	}

	if !writeChunk("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n") {
		return
	}

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if time.Now().After(deadline) {
				_, _ = io.WriteString(w, "data: {\"usage\":{\"prompt_tokens\":1,\"completion_tokens\":1,\"total_tokens\":2}}\n\n")
				_, _ = io.WriteString(w, "data: [DONE]\n\n")
				if flusher != nil {
					flusher.Flush()
				}
				return
			}
			if !writeChunk("data: {\"choices\":[{\"delta\":{\"content\":\".\"}}]}\n\n") {
				return
			}
		}
	}
}
