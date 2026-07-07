package billing

import (
	"context"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/proxy/sse"
)

// Event is the Gateway-side BillingEvent payload consumed by Java Billing Engine.
type Event struct {
	EventID                string `json:"eventId"`
	RequestID              string `json:"requestId"`
	TraceID                string `json:"traceId"`
	TenantID               int64  `json:"tenantId"`
	APIKeyID               int64  `json:"apiKeyId"`
	APIKeyPrefix           string `json:"apiKeyPrefix,omitempty"`
	UserID                 int64  `json:"userId,omitempty"`
	BillingScope           string `json:"billingScope"`
	ChannelID              int64  `json:"channelId"`
	UpstreamProvider       string `json:"upstreamProvider,omitempty"`
	ModelName              string `json:"modelName"`
	PromptTokens           int    `json:"promptTokens"`
	CompletionTokens       int    `json:"completionTokens"`
	TotalTokens            int    `json:"totalTokens"`
	PromptCacheHitTokens   int    `json:"promptCacheHitTokens"`
	PromptCacheMissTokens  int    `json:"promptCacheMissTokens"`
	PromptCacheWriteTokens int    `json:"promptCacheWriteTokens"`
	Streaming              bool   `json:"streaming"`
	Failover               bool   `json:"failover"`
	HTTPStatus             int    `json:"httpStatus,omitempty"`
	ErrorCode              string `json:"errorCode,omitempty"`
	TTFBMs                 int64  `json:"ttfbMs,omitempty"`
	DurationMs             int64  `json:"durationMs,omitempty"`
	CostUnits              int64  `json:"costUnits"`
	Timestamp              int64  `json:"timestamp"`
}

// NewEvent builds a billing event from request context, API key, and proxy stats.
func NewEvent(ctx context.Context, apiKey auth.ApiKeyContext, model string, streaming bool, upstreamProvider string, stats *sse.Stats) Event {
	traceID, _ := observability.TraceIDFromContext(ctx)
	requestID, _ := observability.RequestIDFromContext(ctx)

	event := Event{
		EventID:          observability.NewTraceID(),
		RequestID:        requestID,
		TraceID:          traceID,
		TenantID:         apiKey.TenantId,
		APIKeyID:         apiKey.ApiKeyId,
		APIKeyPrefix:     apiKey.KeyPrefix,
		BillingScope:     apiKey.BillingScope,
		ModelName:        model,
		UpstreamProvider: upstreamProvider,
		Streaming:        streaming,
		CostUnits:        0,
		Timestamp:        time.Now().UnixMilli(),
	}
	if apiKey.UserId != nil {
		event.UserID = *apiKey.UserId
	}
	if stats != nil {
		event.ChannelID = stats.ChannelID
		event.PromptTokens = stats.PromptTokens
		event.CompletionTokens = stats.CompletionTokens
		event.TotalTokens = stats.TotalTokens
		event.PromptCacheHitTokens = stats.PromptCacheHitTokens
		event.PromptCacheMissTokens = stats.PromptCacheMissTokens
		event.PromptCacheWriteTokens = stats.PromptCacheWriteTokens
		event.Failover = stats.Failover
		event.HTTPStatus = stats.UpstreamStatusCode
		event.TTFBMs = stats.TTFBMs
		event.DurationMs = stats.DurationMs
	}
	return event
}
