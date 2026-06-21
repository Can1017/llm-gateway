package circuitbreaker

import "sync"

const (
	StateClosed   = "CLOSED"
	StateOpen     = "OPEN"
	StateHalfOpen = "HALF_OPEN"
)

type Checker interface {
	IsOpen(channelID int64) bool
}

type Registry struct {
	mu     sync.RWMutex
	states map[int64]string
}

func NewRegistry() *Registry {
	return &Registry{
		states: make(map[int64]string),
	}
}

func (r *Registry) IsOpen(channelID int64) bool {
	if r == nil {
		return false
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.states[channelID] == StateOpen
}

func (r *Registry) SetState(channelID int64, state string) {
	if r == nil {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.states[channelID] = state
}
