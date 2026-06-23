package circuitbreaker

import (
	"context"
	"time"
)

// StateSnapshot is the serializable circuit summary for optional cross-replica sync.
type StateSnapshot struct {
	ChannelID int64
	State     string
	OpenedAt  time.Time
	UpdatedAt time.Time
}

// RemoteStore persists circuit state changes to shared storage (e.g. Redis circuit:channel:{id}).
// Phase 1 keeps this nil; Gateway maintains state in process memory only.
type RemoteStore interface {
	SyncState(ctx context.Context, snapshot StateSnapshot) error
}
