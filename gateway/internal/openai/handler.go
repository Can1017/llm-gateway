package openai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/balance"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/billing"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/proxy/sse"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/ratelimit"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

const maxRequestBodyBytes = 8 << 20

type Handler struct {
	logger          *observability.Logger
	keyStore        auth.KeyStore
	rateLimit       *ratelimit.Limiter
	balancePrecheck *balance.Precheck
	channelRouter   *router.Router
	sseProxy        *sse.Proxy
	billingEmitter  *billing.Emitter
}

func NewHandler(
	logger *observability.Logger,
	keyStore auth.KeyStore,
	rateLimit *ratelimit.Limiter,
	balancePrecheck *balance.Precheck,
	channelRouter *router.Router,
	sseProxy *sse.Proxy,
	billingEmitter *billing.Emitter,
) *Handler {
	if logger == nil {
		logger = observability.NopLogger()
	}
	return &Handler{
		logger:          logger,
		keyStore:        keyStore,
		rateLimit:       rateLimit,
		balancePrecheck: balancePrecheck,
		channelRouter:   channelRouter,
		sseProxy:        sseProxy,
		billingEmitter:  billingEmitter,
	}
}

type chatCompletionRequest struct {
	Model               string            `json:"model"`
	Messages            []json.RawMessage `json:"messages"`
	Tools               json.RawMessage   `json:"tools"`
	Stream              bool              `json:"stream"`
	MaxTokens           *int              `json:"max_tokens"`
	MaxCompletionTokens *int              `json:"max_completion_tokens"`
}

func (h *Handler) ChatCompletions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	// 可观测性初始化
	ctx, traceID, requestID := observability.BeginRequest(ctx, r.Header.Get("X-Request-Id"))
	w.Header().Set("X-Trace-Id", traceID)
	// ApiKey 鉴权
	ctx, keyDigest, err := auth.AuthenticateGatewayKey(ctx, r.Header.Get("Authorization"), h.keyStore)
	if err != nil {
		if auth.IsUnauthorizedKeyError(err) {
			writeOpenAIError(w, http.StatusUnauthorized, "invalid_api_key", err.Error())
			return
		}
		if auth.IsApiKeyDisableError(err) {
			writeOpenAIError(w, http.StatusForbidden, "invalid_api_key", err.Error())
			return
		}
		h.logger.Error(ctx, observability.StageAuth, "api key auth failed",
			slog.String("error", err.Error()),
		)
		writeOpenAIError(w, http.StatusServiceUnavailable, "server_error", "Auth cache is temporarily unavailable")
		return
	}
	// 请求体JSON反序列化、请求参数校验
	var request chatCompletionRequest
	bodyBytes, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes))
	if err != nil {
		writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", "Request body must be valid JSON")
		return
	}
	if err := json.Unmarshal(bodyBytes, &request); err != nil {
		writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", "Request body must be valid JSON")
		return
	}
	if request.Model == "" {
		writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", "model is required")
		return
	}
	if len(request.Messages) == 0 {
		writeOpenAIError(w, http.StatusBadRequest, "invalid_request_error", "messages is required")
		return
	}

	h.logger.Info(ctx, observability.StageEntry, "chat completions request accepted",
		slog.String("model", request.Model),
		slog.Bool("stream", request.Stream),
		slog.Int("message_count", len(request.Messages)),
		slog.String("request_id", requestID),
	)

	apiKeyContext, ok := auth.ApiKeyContextFromContext(ctx)
	if !ok {
		h.logger.Error(ctx, observability.StageAuth, "api key context missing after auth")
		writeOpenAIError(w, http.StatusServiceUnavailable, "server_error", "Auth context is temporarily unavailable")
		return
	}

	h.logger.Info(ctx, observability.StageAuth, "api key authenticated",
		slog.Int64("api_key_id", apiKeyContext.ApiKeyId),
		slog.Int64("tenant_id", apiKeyContext.TenantId),
		slog.String("key_prefix", keyDigest.KeyPrefix),
		slog.String("billing_scope", apiKeyContext.BillingScope),
		slog.String("model_access_tier", apiKeyContext.EffectiveModelAccessTier()),
	)

	// 模型访问权限校验
	if h.channelRouter != nil {
		if err := h.channelRouter.ValidateModelAccess(ctx, router.Request{
			GatewayModelName: request.Model,
			TenantID:         apiKeyContext.TenantId,
		}, apiKeyContext.EffectiveModelAccessTier()); err != nil {
			switch {
			case errors.Is(err, router.ErrNamedModelForbidden):
				h.logger.Warn(ctx, observability.StageRouter, "named model access denied",
					slog.String("model", request.Model),
					slog.String("model_access_tier", apiKeyContext.EffectiveModelAccessTier()),
				)
				writeOpenAIError(
					w,
					http.StatusForbidden,
					"model_access_denied",
					"This API key cannot access named models; use a capability model instead",
				)
			case errors.Is(err, router.ErrModelNotRoutable):
				writeOpenAIError(
					w,
					http.StatusNotFound,
					"model_not_found",
					"The model '"+request.Model+"' does not exist or is not available",
				)
			default:
				h.logger.Error(ctx, observability.StageRouter, "model access validation failed",
					slog.String("model", request.Model),
					slog.String("error", err.Error()),
				)
				writeOpenAIError(w, http.StatusServiceUnavailable, "server_error", "Routing service is temporarily unavailable")
			}
			return
		}
	}

	var route router.ChannelRoute
	hasRoute := false
	routeRequest := router.Request{
		GatewayModelName: request.Model,
		TenantID:         apiKeyContext.TenantId,
		ForceCanary:      strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Canary")), "true"),
		HashKey:          router.AffinityKey(r, request.Messages, request.Tools, apiKeyContext.TenantId),
	}

	if routeRequest.HashKey == "" {
		routeRequest.HashKey = traceID
	}

	// 余额预检（先做只读余额快检，避免欠费请求触发限流预扣与回滚）
	if h.balancePrecheck != nil {
		_, err = h.balancePrecheck.Check(ctx, apiKeyContext)
		if err != nil {
			if errors.Is(err, balance.ErrInsufficientBalance) {
				h.logger.Warn(ctx, observability.StageBalance, "insufficient balance",
					slog.Int64("api_key_id", apiKeyContext.ApiKeyId),
					slog.Int64("tenant_id", apiKeyContext.TenantId),
				)
				writeOpenAIError(w, http.StatusPaymentRequired, "insufficient_balance", "Insufficient balance for this API key")
				return
			}
			if errors.Is(err, balance.ErrInvalidBillingScope) || errors.Is(err, balance.ErrMissingBillingUser) {
				h.logger.Error(ctx, observability.StageBalance, "invalid billing context",
					slog.String("error", err.Error()),
				)
				writeOpenAIError(w, http.StatusServiceUnavailable, "server_error", "Billing context is temporarily unavailable")
				return
			}
			h.logger.Error(ctx, observability.StageBalance, "balance precheck failed",
				slog.String("error", err.Error()),
			)
			writeOpenAIError(w, http.StatusServiceUnavailable, "server_error", "Balance service is temporarily unavailable")
			return
		}
		h.logger.Info(ctx, observability.StageBalance, "balance precheck passed",
			slog.Int64("api_key_id", apiKeyContext.ApiKeyId),
			slog.String("billing_scope", apiKeyContext.BillingScope),
		)
	}

	// 限流
	if h.rateLimit != nil {
		estimate := ratelimit.EstimateRequestTokensBreakdown(ratelimit.TokenEstimateInput{
			Messages:  request.Messages,
			Tools:     request.Tools,
			MaxTokens: request.reservedOutputTokens(),
		})
		estimatedTokens := estimate.TotalTokens
		rateResult, err := h.rateLimit.CheckAndDeduct(ctx, apiKeyContext, estimatedTokens)
		if err != nil {
			if errors.Is(err, ratelimit.ErrRateLimitExceeded) {
				h.logger.Warn(ctx, observability.StageRateLimit, "rate limit exceeded",
					slog.Int64("api_key_id", apiKeyContext.ApiKeyId),
					slog.Int("estimated_tokens", estimatedTokens),
					slog.Int("estimated_prompt_tokens", estimate.PromptTokens),
					slog.Int("estimated_tool_tokens", estimate.ToolTokens),
					slog.Int("estimated_output_tokens", estimate.OutputTokens),
				)
				w.Header().Set("Retry-After", "60")
				writeOpenAIError(w, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded for this API key")
				return
			}
			h.logger.Error(ctx, observability.StageRateLimit, "rate limit check failed",
				slog.String("error", err.Error()),
			)
			writeOpenAIError(w, http.StatusServiceUnavailable, "server_error", "Rate limit service is temporarily unavailable")
			return
		}
		ctx = ratelimit.WithReservation(ctx, ratelimit.Reservation{
			ApiKeyID:        apiKeyContext.ApiKeyId,
			RandomSuffix:    rateResult.RandomSuffix,
			EstimatedTokens: estimatedTokens,
		})
		h.logger.Info(ctx, observability.StageRateLimit, "rate limit passed",
			slog.Int64("api_key_id", apiKeyContext.ApiKeyId),
			slog.Int("estimated_tokens", estimatedTokens),
			slog.Int("estimated_prompt_tokens", estimate.PromptTokens),
			slog.Int("estimated_tool_tokens", estimate.ToolTokens),
			slog.Int("estimated_output_tokens", estimate.OutputTokens),
		)
	}

	// 通道路由
	if h.channelRouter != nil {
		ctx, route, err = h.channelRouter.Route(ctx, routeRequest)
		if err != nil {
			h.releaseReservation(ctx, true)
			switch {
			case errors.Is(err, router.ErrNamedModelForbidden):
				writeOpenAIError(w, http.StatusForbidden, "model_access_denied", "This API key cannot access named models")
			case errors.Is(err, router.ErrModelNotRoutable):
				writeOpenAIError(w, http.StatusNotFound, "model_not_found", "The model '"+request.Model+"' does not exist or is not available")
			case errors.Is(err, router.ErrNoAvailableChannel),
				errors.Is(err, router.ErrChannelConfigMissing),
				errors.Is(err, router.ErrNoEnabledUpstreamKey):
				h.logger.Warn(ctx, observability.StageRouter, "no upstream channel available",
					slog.String("model", request.Model),
					slog.String("error", err.Error()),
				)
				writeOpenAIError(w, http.StatusServiceUnavailable, "server_error", "No upstream channel is currently available for this model")
			default:
				h.logger.Error(ctx, observability.StageRouter, "channel route failed",
					slog.String("model", request.Model),
					slog.String("error", err.Error()),
				)
				writeOpenAIError(w, http.StatusServiceUnavailable, "server_error", "Routing service is temporarily unavailable")
			}
			return
		}

		h.logger.Info(ctx, observability.StageRouter, "channel routed",
			slog.String("model", request.Model),
			slog.String("model_type", route.ModelType),
			slog.Int64("channel_id", route.ChannelID),
			slog.String("provider", route.Provider),
			slog.String("upstream_model", route.UpstreamModelName),
			slog.String("upstream_key_prefix", route.UpstreamKeyPrefix),
		)
		hasRoute = true
	}

	if h.sseProxy == nil || !hasRoute {
		h.releaseReservation(ctx, true)
		writeOpenAIError(w, http.StatusServiceUnavailable, "server_error", "Upstream proxy is not available")
		return
	}

	proxyInput := sse.Input{
		RouteRequest: routeRequest,
		InitialRoute: route,
		Body:         bodyBytes,
	}

	if request.Stream {
		stats, err := h.sseProxy.ProxyChatCompletions(ctx, w, r, proxyInput)
		if err != nil {
			partial, hasPartial := sse.PartialStatsFromError(err)
			var clientErr *sse.UpstreamClientError
			if errors.As(err, &clientErr) {
				if hasPartial && (partial.HasUncertainAttempt || partial.UsageReason == sse.UsageReasonUpstreamTimeout || partial.UsageReason == sse.UsageReasonEmptyStream) {
					errorCode := partial.UsageReason
					if errorCode == "" {
						errorCode = "upstream_uncertain"
					}
					h.logPendingAuditEvent(ctx, apiKeyContext, request.Model, request.Stream, partial, errorCode)
				} else {
					h.releaseReservation(ctx, false)
				}
				h.logger.Warn(ctx, observability.StageProxy, "upstream rejected streaming request with 4xx",
					slog.String("model", request.Model),
					slog.Int("status", clientErr.StatusCode),
					slog.Bool("has_uncertain_attempt", hasPartial && partial.HasUncertainAttempt),
				)
				writeUpstreamClientError(w, clientErr)
				return
			}
			if errors.Is(err, sse.ErrClientDisconnected) {
				h.logger.Info(ctx, observability.StageProxy, "client disconnected during stream")
				if hasPartial {
					h.logPendingAuditEvent(ctx, apiKeyContext, request.Model, request.Stream, partial, "client_disconnected")
				}
				return
			}
			if errors.Is(err, sse.ErrStreamStarted) {
				h.logger.Warn(ctx, observability.StageProxy, "stream interrupted after headers sent",
					slog.String("model", request.Model),
					slog.String("error", err.Error()),
				)
				if hasPartial {
					h.logPendingAuditEvent(ctx, apiKeyContext, request.Model, request.Stream, partial, "stream_interrupted")
				}
				return
			}
			if errors.Is(err, sse.ErrStreamingUnsupported) {
				h.releaseReservation(ctx, true)
				writeOpenAIError(w, http.StatusInternalServerError, "server_error", err.Error())
				return
			}
			if hasPartial && (partial.HasUncertainAttempt || partial.UsageReason == sse.UsageReasonUpstreamTimeout || partial.UsageReason == sse.UsageReasonEmptyStream) {
				// Local cancel/empty-EOF/timeout does not prove remote inference did not start; retain TPM and audit.
				errorCode := partial.UsageReason
				if errorCode == "" {
					errorCode = "upstream_uncertain"
				}
				h.logPendingAuditEvent(ctx, apiKeyContext, request.Model, request.Stream, partial, errorCode)
			} else {
				h.releaseReservation(ctx, false)
			}
			h.logger.Error(ctx, observability.StageProxy, "sse proxy failed",
				slog.String("model", request.Model),
				slog.String("error", err.Error()),
			)
			writeOpenAIError(w, http.StatusBadGateway, "upstream_error", "Upstream streaming request failed")
			return
		}
		h.logBillingEvent(ctx, apiKeyContext, request.Model, request.Stream, stats)
		return
	}

	stats, err := h.sseProxy.ProxySyncChatCompletions(ctx, w, r, proxyInput)
	if err != nil {
		partial, hasPartial := sse.PartialStatsFromError(err)
		var clientErr *sse.UpstreamClientError
		if errors.As(err, &clientErr) {
			if hasPartial && (partial.HasUncertainAttempt || partial.UsageReason == sse.UsageReasonUpstreamTimeout || partial.UsageReason == sse.UsageReasonEmptyStream) {
				errorCode := partial.UsageReason
				if errorCode == "" {
					errorCode = "upstream_uncertain"
				}
				h.logPendingAuditEvent(ctx, apiKeyContext, request.Model, request.Stream, partial, errorCode)
			} else {
				h.releaseReservation(ctx, false)
			}
			h.logger.Warn(ctx, observability.StageProxy, "upstream rejected sync request with 4xx",
				slog.String("model", request.Model),
				slog.Int("status", clientErr.StatusCode),
				slog.Bool("has_uncertain_attempt", hasPartial && partial.HasUncertainAttempt),
			)
			writeUpstreamClientError(w, clientErr)
			return
		}
		if errors.Is(err, sse.ErrClientDisconnected) {
			h.logger.Info(ctx, observability.StageProxy, "client disconnected during sync request")
			if hasPartial {
				h.logPendingAuditEvent(ctx, apiKeyContext, request.Model, request.Stream, partial, "client_disconnected")
			}
			return
		}
		if hasPartial && (partial.HasUncertainAttempt || partial.UsageReason == sse.UsageReasonUpstreamTimeout || partial.UsageReason == sse.UsageReasonEmptyStream) {
			errorCode := partial.UsageReason
			if errorCode == "" {
				errorCode = "upstream_uncertain"
			}
			h.logPendingAuditEvent(ctx, apiKeyContext, request.Model, request.Stream, partial, errorCode)
		} else {
			h.releaseReservation(ctx, false)
		}
		h.logger.Error(ctx, observability.StageProxy, "sync proxy failed",
			slog.String("model", request.Model),
			slog.String("error", err.Error()),
		)
		writeOpenAIError(w, http.StatusBadGateway, "upstream_error", "Upstream request failed")
		return
	}
	h.logBillingEvent(ctx, apiKeyContext, request.Model, request.Stream, stats)
}

func writeUpstreamClientError(w http.ResponseWriter, err *sse.UpstreamClientError) {
	ct := err.ContentType
	if ct == "" {
		ct = "application/json"
	}
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(err.StatusCode)
	_, _ = w.Write(err.Body)
}

func (request chatCompletionRequest) reservedOutputTokens() *int {
	if request.MaxCompletionTokens != nil && *request.MaxCompletionTokens > 0 {
		return request.MaxCompletionTokens
	}
	return request.MaxTokens
}

func (h *Handler) reconcileTPM(ctx context.Context, actualTokens int) {
	if h.rateLimit == nil {
		return
	}
	reservation, ok := ratelimit.ReservationFromContext(ctx)
	if !ok {
		return
	}
	if err := h.rateLimit.ReconcileTPM(ctx, reservation.ApiKeyID, reservation.RandomSuffix, actualTokens); err != nil {
		h.logger.Warn(ctx, observability.StageRateLimit, "tpm reconcile failed",
			slog.Int64("api_key_id", reservation.ApiKeyID),
			slog.Int("actual_tokens", actualTokens),
			slog.String("error", err.Error()),
		)
	}
}

func (h *Handler) releaseReservation(ctx context.Context, releaseRPM bool) {
	if h.rateLimit == nil {
		return
	}
	reservation, ok := ratelimit.ReservationFromContext(ctx)
	if !ok {
		return
	}
	if err := h.rateLimit.ReleaseReservation(ctx, reservation.ApiKeyID, reservation.RandomSuffix, releaseRPM); err != nil {
		h.logger.Warn(ctx, observability.StageRateLimit, "reservation release failed",
			slog.Int64("api_key_id", reservation.ApiKeyID),
			slog.Bool("release_rpm", releaseRPM),
			slog.String("error", err.Error()),
		)
	}
}

func (h *Handler) logPendingAuditEvent(ctx context.Context, apiKey auth.ApiKeyContext, model string, streaming bool, stats *sse.Stats, errorCode string) {
	event := billing.NewEvent(ctx, apiKey, model, streaming, stats.Provider, stats)
	event.ErrorCode = errorCode
	event.BillingState = billing.BillingStatePendingReconcile
	h.logger.Warn(ctx, observability.StageBilling, "billing audit event pending reconcile",
		slog.String("event_id", event.EventID),
		slog.String("trace_id", event.TraceID),
		slog.String("request_id", event.RequestID),
		slog.Int64("api_key_id", event.APIKeyID),
		slog.Int64("channel_id", event.ChannelID),
		slog.String("model", event.ModelName),
		slog.String("usage_status", event.UsageStatus),
		slog.String("usage_reason", event.UsageReason),
		slog.String("billing_state", event.BillingState),
		slog.Int("estimated_tokens", event.EstimatedTokens),
		slog.Int("attempt_count", event.AttemptCount),
		slog.Bool("committed", event.Committed),
		slog.String("error_code", event.ErrorCode),
	)
	if h.billingEmitter != nil {
		h.billingEmitter.Emit(ctx, event)
	}
}

func (h *Handler) logBillingEvent(ctx context.Context, apiKey auth.ApiKeyContext, model string, streaming bool, stats *sse.Stats) {
	event := billing.NewEvent(ctx, apiKey, model, streaming, stats.Provider, stats)
	h.logger.Info(ctx, observability.StageBilling, "billing event assembled",
		slog.String("event_id", event.EventID),
		slog.String("trace_id", event.TraceID),
		slog.String("request_id", event.RequestID),
		slog.Int64("api_key_id", event.APIKeyID),
		slog.Int64("tenant_id", event.TenantID),
		slog.Int64("channel_id", event.ChannelID),
		slog.String("model", event.ModelName),
		slog.Int("total_tokens", event.TotalTokens),
		slog.String("usage_status", event.UsageStatus),
		slog.String("usage_reason", event.UsageReason),
		slog.String("billing_state", event.BillingState),
		slog.Int("estimated_tokens", event.EstimatedTokens),
		slog.Int("attempt_count", event.AttemptCount),
		slog.Bool("committed", event.Committed),
		slog.Int("prompt_cache_hit_tokens", event.PromptCacheHitTokens),
		slog.Int("prompt_cache_miss_tokens", event.PromptCacheMissTokens),
		slog.Int("prompt_cache_write_tokens", event.PromptCacheWriteTokens),
		slog.Bool("failover", event.Failover),
	)
	if h.billingEmitter != nil {
		h.billingEmitter.Emit(ctx, event)
	}
}

type openAIErrorResponse struct {
	Error openAIError `json:"error"`
}

type openAIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeOpenAIError(w http.ResponseWriter, status int, code string, message string) {
	writeJSON(w, status, openAIErrorResponse{
		Error: openAIError{
			Code:    code,
			Message: message,
		},
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
