package billing

import (
	"context"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/proxy/sse"
)

// Event is the Gateway-side BillingEvent payload (Kafka produce is Step 12).
type Event struct {
	EventID                string `json:"event_id"`
	RequestID              string `json:"request_id"`
	TraceID                string `json:"trace_id"`
	TenantID               int64  `json:"tenant_id"`
	APIKeyID               int64  `json:"api_key_id"`
	UserID                 int64  `json:"user_id,omitempty"`
	BillingScope           string `json:"billing_scope"`
	ChannelID              int64  `json:"channel_id"`
	Model                  string `json:"model"`
	PromptTokens           int    `json:"prompt_tokens"`
	CompletionTokens       int    `json:"completion_tokens"`
	TotalTokens            int    `json:"total_tokens"`
	PromptCacheHitTokens   int    `json:"prompt_cache_hit_tokens"`
	PromptCacheMissTokens  int    `json:"prompt_cache_miss_tokens"`
	PromptCacheWriteTokens int    `json:"prompt_cache_write_tokens"`
	Failover               bool   `json:"failover"`
	CostUnits              int64  `json:"cost_units"`
	Timestamp              int64  `json:"timestamp"`
}

func NewEvent(ctx context.Context, apiKey auth.ApiKeyContext, model string, stats *sse.Stats) Event {
	traceID, _ := observability.TraceIDFromContext(ctx)
	requestID, _ := observability.RequestIDFromContext(ctx)

	event := Event{
		EventID:      observability.NewTraceID(),
		RequestID:    requestID,
		TraceID:      traceID,
		TenantID:     apiKey.TenantId,
		APIKeyID:     apiKey.ApiKeyId,
		BillingScope: apiKey.BillingScope,
		Model:        model,
		CostUnits:    0,
		Timestamp:    time.Now().UnixMilli(),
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
	}
	return event
}
