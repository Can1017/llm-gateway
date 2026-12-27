package ratelimit

import (
	"context"
)

type reservationKey struct{}

// Reservation carries Phase 1 correlation data for Phase 2 TPM reconcile and auditing.
type Reservation struct {
	ApiKeyID        int64
	RandomSuffix    string
	EstimatedTokens int
}

func WithReservation(ctx context.Context, reservation Reservation) context.Context {
	if reservation.RandomSuffix == "" {
		return ctx
	}
	return context.WithValue(ctx, reservationKey{}, reservation)
}

func ReservationFromContext(ctx context.Context) (Reservation, bool) {
	value, ok := ctx.Value(reservationKey{}).(Reservation)
	if !ok || value.RandomSuffix == "" {
		return Reservation{}, false
	}
	return value, true
}
