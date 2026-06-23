package circuitbreaker

import (
	"context"
	"sync"
	"time"
)

const (
	StateClosed   = "CLOSED"
	StateOpen     = "OPEN"
	StateHalfOpen = "HALF_OPEN"
)

type Checker interface {
	IsOpen(channelID int64) bool
}

type Registry struct {
	mu      sync.RWMutex
	cfg     Config
	states  map[int64]*CircuitState
	remote  RemoteStore
	nowFunc func() time.Time
}

type RegistryOption func(*Registry)

func WithConfig(cfg Config) RegistryOption {
	return func(r *Registry) {
		r.cfg = cfg
	}
}

func WithRemoteStore(store RemoteStore) RegistryOption {
	return func(r *Registry) {
		r.remote = store
	}
}

func NewRegistry(opts ...RegistryOption) *Registry {
	r := &Registry{
		cfg:     DefaultConfig(),
		states:  make(map[int64]*CircuitState),
		nowFunc: time.Now,
	}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

func (r *Registry) IsOpen(channelID int64) bool {
	if r == nil {
		return false
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	state := r.stateLocked(channelID)
	return state.currentState(r.now(), r.cfg) == StateOpen
}

func (r *Registry) State(channelID int64) string {
	if r == nil {
		return StateClosed
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	return r.stateLocked(channelID).currentState(r.now(), r.cfg)
}

func (r *Registry) SetState(channelID int64, state string) {
	if r == nil {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	cs := r.stateLocked(channelID)
	cs.setState(state, r.now())
	r.publishLocked(channelID, cs)
}

func (r *Registry) OnUpstreamSuccess(channelID int64) {
	if r == nil {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	cs := r.stateLocked(channelID)
	from, to := cs.onSuccess(r.now(), r.cfg)
	if from != to {
		r.publishLocked(channelID, cs)
	}
}

func (r *Registry) OnUpstreamFailure(channelID int64, reason FailureReason) {
	if r == nil {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	cs := r.stateLocked(channelID)
	from, to, tripped := cs.onFailure(r.now(), reason, r.cfg)
	if tripped || from != to {
		r.publishLocked(channelID, cs)
	}
}

func (r *Registry) stateLocked(channelID int64) *CircuitState {
	cs, ok := r.states[channelID]
	if !ok {
		cs = newCircuitState()
		r.states[channelID] = cs
	}
	return cs
}

func (r *Registry) publishLocked(channelID int64, cs *CircuitState) {
	if r.remote == nil {
		return
	}

	snapshot := StateSnapshot{
		ChannelID: channelID,
		State:     cs.state,
		OpenedAt:  cs.openedAt,
		UpdatedAt: r.now(),
	}
	go func(store RemoteStore, snap StateSnapshot) {
		_ = store.SyncState(context.Background(), snap)
	}(r.remote, snapshot)
}

func (r *Registry) now() time.Time {
	if r.nowFunc != nil {
		return r.nowFunc()
	}
	return time.Now()
}
