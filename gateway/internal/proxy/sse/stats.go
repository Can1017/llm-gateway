package sse

import (
	"context"
	"log/slog"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/circuitbreaker"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/ratelimit"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

type Stats struct {
	Provider               string // Provider of the successful attempt, paired with ChannelID.
	ChannelID              int64
	Failover               bool
	PrimaryChannelID       int64
	AttemptCount           int
	TTFBMs                 int64
	DurationMs             int64
	PromptTokens           int
	CompletionTokens       int
	TotalTokens            int
	PromptCacheHitTokens   int
	PromptCacheMissTokens  int
	PromptCacheWriteTokens int
	UpstreamStatusCode     int
}

type Input struct {
	RouteRequest router.Request
	InitialRoute router.ChannelRoute
	Body         []byte
}

type Options struct {
	Router    *router.Router
	Circuits  circuitObserver
	Logger    *observability.Logger
	RateLimit *ratelimit.Limiter
}

type circuitObserver interface {
	OnUpstreamSuccess(channelID int64)
	OnUpstreamFailure(channelID int64, reason circuitbreaker.FailureReason)
}

type requestLogger interface {
	Info(ctx context.Context, stage, msg string, attrs ...slog.Attr)
	Warn(ctx context.Context, stage, msg string, attrs ...slog.Attr)
}
