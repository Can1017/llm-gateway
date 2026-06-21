package sse

import (
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/circuitbreaker"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

type Stats struct {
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
	Router   *router.Router
	Circuits circuitObserver
	Logger   logger
}

type circuitObserver interface {
	OnUpstreamSuccess(channelID int64)
	OnUpstreamFailure(channelID int64, reason circuitbreaker.FailureReason)
}

type logger interface {
	Printf(format string, args ...any)
}
