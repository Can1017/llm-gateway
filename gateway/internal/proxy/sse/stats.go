package sse

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/circuitbreaker"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/ratelimit"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

type AttemptRecord struct {
	Attempt          int    `json:"attempt"`
	ChannelID        int64  `json:"channelId"`
	UpstreamProvider string `json:"upstreamProvider,omitempty"`
	HTTPStatus        int    `json:"httpStatus,omitempty"`
	UpstreamRequestID string `json:"upstreamRequestId,omitempty"`
	Outcome           string `json:"outcome"`
	Committed        bool   `json:"committed"`
	UsageKnown       bool   `json:"usageKnown"`
	TotalTokens      int    `json:"totalTokens,omitempty"`
	DurationMs       int64  `json:"durationMs"`
}

type Stats struct {
	Provider               string // Provider of the successful (or attributed uncertain) channel, paired with ChannelID.
	ChannelID              int64
	Failover               bool
	PrimaryChannelID       int64
	AttemptCount           int
	TTFBMs                 int64
	DurationMs             int64
	Committed              bool
	ResponseComplete       bool
	HasUncertainAttempt    bool
	ReconcileStatus        string // updated | late_penalty | duplicate | expired_zero | kept_reservation | failed
	UsageStatus            string // known | unknown | not_started
	UsageReason            string
	UsageDetailComplete    bool
	EstimatedTokens        int
	PromptTokens           int
	CompletionTokens       int
	TotalTokens            int
	PromptCacheHitTokens   int
	PromptCacheMissTokens  int
	PromptCacheWriteTokens int
	UpstreamStatusCode     int
	UpstreamRequestID      string
	Attempts               []AttemptRecord
}

type Input struct {
	RouteRequest router.Request
	InitialRoute router.ChannelRoute
	Body         []byte
}

type Options struct {
	Router            *router.Router
	Circuits          circuitObserver
	Logger            *observability.Logger
	RateLimit         *ratelimit.Limiter
	InjectStreamUsage bool          // When true, request upstream stream usage and strip synthetic usage-only frames.
	StreamIdleTimeout time.Duration // Per-event idle timeout after first SSE event; <=0 uses default (60s).
}

type circuitObserver interface {
	OnUpstreamSuccess(channelID int64)
	OnUpstreamFailure(channelID int64, reason circuitbreaker.FailureReason)
}

type requestLogger interface {
	Info(ctx context.Context, stage, msg string, attrs ...slog.Attr)
	Warn(ctx context.Context, stage, msg string, attrs ...slog.Attr)
}

type attemptError struct {
	err     error
	partial *Stats
}

func (e *attemptError) Error() string { return e.err.Error() }
func (e *attemptError) Unwrap() error { return e.err }

func wrapAttemptError(err error, partial *Stats) error {
	if err == nil || partial == nil {
		return err
	}
	return &attemptError{err: err, partial: partial}
}

// PartialStatsFromError extracts attempt attribution and usage status from a failed proxy call
// while preserving (nil, err) return semantics for callers and existing tests.
func PartialStatsFromError(err error) (*Stats, bool) {
	var ae *attemptError
	if errors.As(err, &ae) && ae.partial != nil {
		return ae.partial, true
	}
	return nil, false
}
