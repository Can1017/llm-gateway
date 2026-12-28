package billing

import (
	"context"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/proxy/sse"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/ratelimit"
)

const (
	BillingStateReadyForBilling = "ready_for_billing"
	BillingStatePendingReconcile = "pending_reconcile"
)

// Event is the Gateway-side BillingEvent payload consumed by Java Billing Engine.
type Event struct {
	EventID                string              `json:"eventId"`
	RequestID              string              `json:"requestId"`
	TraceID                string              `json:"traceId"`
	TenantID               int64               `json:"tenantId"`
	APIKeyID               int64               `json:"apiKeyId"`
	APIKeyPrefix           string              `json:"apiKeyPrefix,omitempty"`
	UserID                 int64               `json:"userId,omitempty"`
	BillingScope           string              `json:"billingScope"`
	ChannelID              int64               `json:"channelId"`
	UpstreamProvider       string              `json:"upstreamProvider,omitempty"`
	UpstreamRequestID      string              `json:"upstreamRequestId,omitempty"`
	ModelName              string              `json:"modelName"`
	PromptTokens           int                 `json:"promptTokens"`
	CompletionTokens       int                 `json:"completionTokens"`
	TotalTokens            int                 `json:"totalTokens"`
	PromptCacheHitTokens   int                 `json:"promptCacheHitTokens"`
	PromptCacheMissTokens  int                 `json:"promptCacheMissTokens"`
	PromptCacheWriteTokens int                 `json:"promptCacheWriteTokens"`
	UsageStatus            string              `json:"usageStatus,omitempty"`
	UsageReason            string              `json:"usageReason,omitempty"`
	UsageDetailComplete    bool                `json:"usageDetailComplete,omitempty"`
	BillingState           string              `json:"billingState,omitempty"`
	ReconcileStatus        string              `json:"reconcileStatus,omitempty"`
	EstimatedTokens        int                 `json:"estimatedTokens,omitempty"`
	AttemptCount           int                 `json:"attemptCount,omitempty"`
	Committed              bool                `json:"committed"`
	ResponseComplete       bool                `json:"responseComplete"`
	HasUncertainAttempt    bool                `json:"hasUncertainAttempt,omitempty"`
	Attempts               []sse.AttemptRecord `json:"attempts,omitempty"`
	Streaming              bool                `json:"streaming"`
	Failover               bool                `json:"failover"`
	HTTPStatus             int                 `json:"httpStatus,omitempty"`
	ErrorCode              string              `json:"errorCode,omitempty"`
	TTFBMs                 int64               `json:"ttfbMs,omitempty"`
	DurationMs             int64               `json:"durationMs,omitempty"`
	CostUnits              int64               `json:"costUnits"`
	Timestamp              int64               `json:"timestamp"`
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
	if reservation, ok := ratelimit.ReservationFromContext(ctx); ok && reservation.EstimatedTokens > 0 {
		event.EstimatedTokens = reservation.EstimatedTokens
	}
	if stats != nil {
		event.ChannelID = stats.ChannelID
		event.UpstreamRequestID = stats.UpstreamRequestID
		event.PromptTokens = stats.PromptTokens
		event.CompletionTokens = stats.CompletionTokens
		event.TotalTokens = stats.TotalTokens
		event.PromptCacheHitTokens = stats.PromptCacheHitTokens
		event.PromptCacheMissTokens = stats.PromptCacheMissTokens
		event.PromptCacheWriteTokens = stats.PromptCacheWriteTokens
		event.UsageStatus = stats.UsageStatus
		event.UsageReason = stats.UsageReason
		event.UsageDetailComplete = stats.UsageDetailComplete
		event.ReconcileStatus = stats.ReconcileStatus
		event.AttemptCount = stats.AttemptCount
		event.Committed = stats.Committed
		event.ResponseComplete = stats.ResponseComplete
		event.HasUncertainAttempt = stats.HasUncertainAttempt
		if len(stats.Attempts) > 0 {
			event.Attempts = append([]sse.AttemptRecord(nil), stats.Attempts...)
		}
		if stats.EstimatedTokens > 0 {
			event.EstimatedTokens = stats.EstimatedTokens
		}
		// Only mark ready_for_billing when usage is valid, has pricing breakdown, AND response completed cleanly.
		if stats.UsageStatus == sse.UsageStatusKnown && stats.UsageDetailComplete && stats.ResponseComplete {
			event.BillingState = BillingStateReadyForBilling
		} else if stats.UsageStatus == sse.UsageStatusKnown && !stats.UsageDetailComplete {
			event.BillingState = BillingStatePendingReconcile
			if event.UsageReason == "" || event.UsageReason == sse.UsageReasonProviderReported {
				event.UsageReason = "usage_detail_incomplete"
			}
		} else if stats.UsageStatus != "" {
			event.BillingState = BillingStatePendingReconcile
		}
		event.Failover = stats.Failover
		event.HTTPStatus = stats.UpstreamStatusCode
		event.TTFBMs = stats.TTFBMs
		event.DurationMs = stats.DurationMs
	}
	return event
}
