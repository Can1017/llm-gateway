package circuitbreaker

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestConsecutiveFailuresTripOpen(t *testing.T) {
	cfg := Config{
		FailureWindow:               time.Minute,
		FailureCountThreshold:       100,
		ConsecutiveFailureThreshold: 3,
		FirstChunkTimeoutThreshold:  100,
		OpenCooldown:                time.Minute,
	}
	reg := NewRegistry(WithConfig(cfg))

	for i := 0; i < 2; i++ {
		reg.OnUpstreamFailure(1, FailureUpstreamHTTP)
		if reg.IsOpen(1) {
			t.Fatalf("circuit opened after %d failures, want 3", i+1)
		}
	}

	reg.OnUpstreamFailure(1, FailureUpstreamHTTP)
	if !reg.IsOpen(1) {
		t.Fatal("circuit should be OPEN after 3 consecutive failures")
	}
}

func TestFailureWindowThresholdTripsOpen(t *testing.T) {
	reg := NewRegistry(WithConfig(Config{
		FailureWindow:               time.Minute,
		FailureCountThreshold:       3,
		ConsecutiveFailureThreshold: 100,
		FirstChunkTimeoutThreshold:  100,
		OpenCooldown:                time.Minute,
	}))

	reg.OnUpstreamSuccess(2)
	reg.OnUpstreamFailure(2, FailureUpstreamHTTP)
	reg.OnUpstreamFailure(2, FailureUpstreamStream)
	if reg.IsOpen(2) {
		t.Fatal("circuit should stay CLOSED with 2 failures in window")
	}

	reg.OnUpstreamFailure(2, FailureUpstreamHTTP)
	if !reg.IsOpen(2) {
		t.Fatal("circuit should OPEN when failure count in window reaches threshold")
	}
}

func TestFirstChunkTimeoutThresholdTripsOpen(t *testing.T) {
	reg := NewRegistry(WithConfig(Config{
		FailureWindow:               time.Minute,
		FailureCountThreshold:       100,
		ConsecutiveFailureThreshold: 100,
		FirstChunkTimeoutThreshold:  2,
		OpenCooldown:                time.Minute,
	}))

	reg.OnUpstreamFailure(3, FailureFirstChunkTimeout)
	if reg.IsOpen(3) {
		t.Fatal("circuit should stay CLOSED after one first-chunk timeout")
	}

	reg.OnUpstreamFailure(3, FailureFirstChunkTimeout)
	if !reg.IsOpen(3) {
		t.Fatal("circuit should OPEN after first-chunk timeout threshold is reached")
	}
}

func TestOpenCooldownTransitionsToHalfOpen(t *testing.T) {
	start := time.Unix(1_700_000_000, 0)
	reg := NewRegistry(WithConfig(Config{
		OpenCooldown: 30 * time.Second,
	}))
	reg.nowFunc = func() time.Time { return start }
	reg.SetState(4, StateOpen)
	reg.nowFunc = func() time.Time { return start.Add(29 * time.Second) }

	if !reg.IsOpen(4) {
		t.Fatal("circuit should remain OPEN before cooldown expires")
	}

	reg.nowFunc = func() time.Time { return start.Add(30 * time.Second) }
	if reg.IsOpen(4) {
		t.Fatal("circuit should leave OPEN after cooldown and become routable")
	}
	if state := reg.State(4); state != StateHalfOpen {
		t.Fatalf("state = %q, want %q", state, StateHalfOpen)
	}
}

func TestHalfOpenSuccessClosesCircuit(t *testing.T) {
	reg := NewRegistry()
	reg.SetState(5, StateHalfOpen)

	reg.OnUpstreamSuccess(5)
	if reg.IsOpen(5) {
		t.Fatal("circuit should not be OPEN after HALF_OPEN success")
	}
	if state := reg.State(5); state != StateClosed {
		t.Fatalf("state = %q, want %q", state, StateClosed)
	}
}

func TestHalfOpenFailureReopensCircuit(t *testing.T) {
	reg := NewRegistry()
	reg.SetState(6, StateHalfOpen)

	reg.OnUpstreamFailure(6, FailureUpstreamHTTP)
	if !reg.IsOpen(6) {
		t.Fatal("circuit should reopen after HALF_OPEN probe failure")
	}
}

func TestSuccessResetsConsecutiveFailures(t *testing.T) {
	cfg := Config{
		FailureWindow:               time.Minute,
		FailureCountThreshold:       100,
		ConsecutiveFailureThreshold: 3,
		FirstChunkTimeoutThreshold:  100,
		OpenCooldown:                time.Minute,
	}
	reg := NewRegistry(WithConfig(cfg))

	reg.OnUpstreamFailure(7, FailureUpstreamHTTP)
	reg.OnUpstreamFailure(7, FailureUpstreamHTTP)
	reg.OnUpstreamSuccess(7)
	reg.OnUpstreamFailure(7, FailureUpstreamHTTP)
	reg.OnUpstreamFailure(7, FailureUpstreamHTTP)

	if reg.IsOpen(7) {
		t.Fatal("success should reset consecutive failure counter")
	}
}

type recordingRemoteStore struct {
	mu    sync.Mutex
	calls []StateSnapshot
}

func (s *recordingRemoteStore) SyncState(_ context.Context, snapshot StateSnapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, snapshot)
	return nil
}

func TestRemoteStoreReceivesStateChanges(t *testing.T) {
	remote := &recordingRemoteStore{}
	reg := NewRegistry(
		WithConfig(Config{ConsecutiveFailureThreshold: 1, OpenCooldown: time.Minute}),
		WithRemoteStore(remote),
	)

	reg.OnUpstreamFailure(8, FailureUpstreamHTTP)

	deadline := time.Now().Add(time.Second)
	for {
		remote.mu.Lock()
		count := len(remote.calls)
		remote.mu.Unlock()
		if count > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("remote store was not notified")
		}
		time.Sleep(10 * time.Millisecond)
	}

	remote.mu.Lock()
	defer remote.mu.Unlock()
	if remote.calls[len(remote.calls)-1].State != StateOpen {
		t.Fatalf("last snapshot state = %q, want %q", remote.calls[len(remote.calls)-1].State, StateOpen)
	}
}
