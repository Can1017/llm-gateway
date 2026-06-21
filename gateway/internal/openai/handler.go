package openai

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/balance"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/ratelimit"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

const maxRequestBodyBytes = 8 << 20

type Handler struct {
	logger          *log.Logger
	keyStore        auth.KeyStore
	rateLimit       *ratelimit.Limiter
	balancePrecheck *balance.Precheck
	channelRouter   *router.Router
}

func NewHandler(
	logger *log.Logger,
	keyStore auth.KeyStore,
	rateLimit *ratelimit.Limiter,
	balancePrecheck *balance.Precheck,
	channelRouter *router.Router,
) *Handler {
	return &Handler{
		logger:          logger,
		keyStore:        keyStore,
		rateLimit:       rateLimit,
		balancePrecheck: balancePrecheck,
		channelRouter:   channelRouter,
	}
}

type chatCompletionRequest struct {
	Model    string            `json:"model"`
	Messages []json.RawMessage `json:"messages"`
	Stream   bool              `json:"stream"`
}

func (h *Handler) ChatCompletions(w http.ResponseWriter, r *http.Request) {
	ctx, keyDigest, err := auth.AuthenticateGatewayKey(r.Context(), r.Header.Get("Authorization"), h.keyStore)
	if err != nil {
		if auth.IsUnauthorizedKeyError(err) {
			writeOpenAIError(w, http.StatusUnauthorized, "invalid_api_key", err.Error())
			return
		}
		if auth.IsApiKeyDisableError(err) {
			writeOpenAIError(w, http.StatusForbidden, "invalid_api_key", err.Error())
			return
		}
		h.logger.Printf("gateway api key auth failed: %v", err)
		writeOpenAIError(w, http.StatusServiceUnavailable, "server_error", "Auth cache is temporarily unavailable")
		return
	}

	h.logger.Printf(
		"gateway api key parsed: key_prefix=%s key_hash=%s redis_key=%s",
		keyDigest.KeyPrefix,
		keyDigest.KeyHash,
		keyDigest.RedisKey,
	)

	var request chatCompletionRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes))
	if err := decoder.Decode(&request); err != nil {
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

	apiKeyContext, ok := auth.ApiKeyContextFromContext(ctx)
	if !ok {
		h.logger.Printf("gateway api key context missing after auth")
		writeOpenAIError(w, http.StatusServiceUnavailable, "server_error", "Auth context is temporarily unavailable")
		return
	}

	if h.rateLimit != nil {
		messagesJSONLen := 0
		for _, message := range request.Messages {
			messagesJSONLen += len(message)
		}
		_, err = h.rateLimit.CheckAndDeduct(ctx, apiKeyContext, ratelimit.EstimateRequestTokens(messagesJSONLen))
		if err != nil {
			if errors.Is(err, ratelimit.ErrRateLimitExceeded) {
				w.Header().Set("Retry-After", "60")
				writeOpenAIError(w, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded for this API key")
				return
			}
			h.logger.Printf("gateway rate limit check failed: %v", err)
			writeOpenAIError(w, http.StatusServiceUnavailable, "server_error", "Rate limit service is temporarily unavailable")
			return
		}
	}

	if h.balancePrecheck != nil {
		_, err = h.balancePrecheck.Check(ctx, apiKeyContext)
		if err != nil {
			if errors.Is(err, balance.ErrInsufficientBalance) {
				writeOpenAIError(w, http.StatusPaymentRequired, "insufficient_balance", "Insufficient balance for this API key")
				return
			}
			if errors.Is(err, balance.ErrInvalidBillingScope) || errors.Is(err, balance.ErrMissingBillingUser) {
				h.logger.Printf("gateway balance precheck invalid billing context: %v", err)
				writeOpenAIError(w, http.StatusServiceUnavailable, "server_error", "Billing context is temporarily unavailable")
				return
			}
			h.logger.Printf("gateway balance precheck failed: %v", err)
			writeOpenAIError(w, http.StatusServiceUnavailable, "server_error", "Balance service is temporarily unavailable")
			return
		}
	}

	if h.channelRouter != nil {
		var route router.ChannelRoute
		ctx, route, err = h.channelRouter.Route(ctx, router.Request{
			GatewayModelName: request.Model,
			TenantID:         apiKeyContext.TenantId,
			ForceCanary:      strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Canary")), "true"),
		})
		if err != nil {
			switch {
			case errors.Is(err, router.ErrModelNotRoutable):
				writeOpenAIError(w, http.StatusNotFound, "model_not_found", "The model '"+request.Model+"' does not exist or is not available")
			case errors.Is(err, router.ErrNoAvailableChannel),
				errors.Is(err, router.ErrChannelConfigMissing),
				errors.Is(err, router.ErrNoEnabledUpstreamKey):
				h.logger.Printf("gateway channel route unavailable: model=%s err=%v", request.Model, err)
				writeOpenAIError(w, http.StatusServiceUnavailable, "server_error", "No upstream channel is currently available for this model")
			default:
				h.logger.Printf("gateway channel route failed: model=%s err=%v", request.Model, err)
				writeOpenAIError(w, http.StatusServiceUnavailable, "server_error", "Routing service is temporarily unavailable")
			}
			return
		}

		h.logger.Printf(
			"gateway channel routed: model=%s channel_id=%d provider=%s upstream_model=%s key_prefix=%s base_url=%s",
			request.Model,
			route.ChannelID,
			route.Provider,
			route.UpstreamModelName,
			route.UpstreamKeyPrefix,
			route.BaseURL,
		)
	}

	h.logger.Printf(
		"openai chat completions entry: model=%s stream=%t message_count=%d",
		request.Model,
		request.Stream,
		len(request.Messages),
	)

	if request.Stream {
		writeStreamPlaceholder(w, request.Model)
		return
	}

	writeJSON(w, http.StatusOK, chatCompletionResponse{
		ID:      newCompletionID(),
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   request.Model,
		Choices: []chatCompletionChoice{
			{
				Index: 0,
				Message: chatMessage{
					Role:    "assistant",
					Content: "ArkGateway OpenAI-compatible entry is ready. Upstream routing will be attached in a later day.",
				},
				FinishReason: "stop",
			},
		},
		Usage: tokenUsage{},
	})
}

type openAIErrorResponse struct {
	Error openAIError `json:"error"`
}

type openAIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type chatCompletionResponse struct {
	ID      string                 `json:"id"`
	Object  string                 `json:"object"`
	Created int64                  `json:"created"`
	Model   string                 `json:"model"`
	Choices []chatCompletionChoice `json:"choices"`
	Usage   tokenUsage             `json:"usage"`
}

type chatCompletionChoice struct {
	Index        int         `json:"index"`
	Message      chatMessage `json:"message"`
	FinishReason string      `json:"finish_reason"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type tokenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type streamChunk struct {
	ID      string         `json:"id"`
	Object  string         `json:"object"`
	Created int64          `json:"created"`
	Model   string         `json:"model"`
	Choices []streamChoice `json:"choices"`
}

type streamChoice struct {
	Index        int         `json:"index"`
	Delta        streamDelta `json:"delta"`
	FinishReason *string     `json:"finish_reason"`
}

type streamDelta struct {
	Role    string `json:"role,omitempty"`
	Content string `json:"content,omitempty"`
}

func writeStreamPlaceholder(w http.ResponseWriter, model string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeOpenAIError(w, http.StatusInternalServerError, "server_error", "Streaming is not supported by the HTTP server")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	id := newCompletionID()
	created := time.Now().Unix()
	writeSSE(w, streamChunk{
		ID:      id,
		Object:  "chat.completion.chunk",
		Created: created,
		Model:   model,
		Choices: []streamChoice{
			{
				Index: 0,
				Delta: streamDelta{
					Role:    "assistant",
					Content: "ArkGateway OpenAI-compatible streaming entry is ready.",
				},
				FinishReason: nil,
			},
		},
	})
	flusher.Flush()

	stop := "stop"
	writeSSE(w, streamChunk{
		ID:      id,
		Object:  "chat.completion.chunk",
		Created: created,
		Model:   model,
		Choices: []streamChoice{
			{
				Index:        0,
				Delta:        streamDelta{},
				FinishReason: &stop,
			},
		},
	})
	_, _ = w.Write([]byte("data: [DONE]\n\n"))
	flusher.Flush()
}

func writeSSE(w http.ResponseWriter, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_, _ = w.Write([]byte("data: "))
	_, _ = w.Write(data)
	_, _ = w.Write([]byte("\n\n"))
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

func newCompletionID() string {
	var randomBytes [8]byte
	if _, err := rand.Read(randomBytes[:]); err != nil {
		return "chatcmpl-" + time.Now().Format("20060102150405")
	}
	return "chatcmpl-" + hex.EncodeToString(randomBytes[:])
}
