package sse

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/circuitbreaker"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/ratelimit"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

type upstreamAttempt func(
	ctx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	body []byte,
	route router.ChannelRoute,
) (*attemptStats, error)

func (p *Proxy) failoverLoop(
	ctx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	input Input,
	attempt upstreamAttempt,
	streaming bool,
) (*Stats, error) {
	excluded := make([]int64, 0, 2)
	stats := &Stats{
		PrimaryChannelID: input.InitialRoute.ChannelID,
	}
	startedAt := time.Now()
	useInitialRoute := input.InitialRoute.ChannelID > 0
	failoverFromRingIndex := router.HashRingIndexUnset

	for try := 0; try < 8; try++ {
		route, err := p.resolveRoute(ctx, input, excluded, useInitialRoute, failoverFromRingIndex)
		if err != nil {
			return nil, err
		}
		useInitialRoute = false
		stats.AttemptCount = try + 1
		if try > 0 {
			stats.Failover = true
		}

		attemptStats, err := attempt(ctx, w, r, input.Body, route)
		if err == nil {
			stats.ChannelID = route.ChannelID
			stats.Provider = route.Provider
			stats.TTFBMs = attemptStats.TTFBMs
			stats.DurationMs = time.Since(startedAt).Milliseconds()
			stats.applyAttemptStats(attemptStats)
			stats.UpstreamStatusCode = attemptStats.UpstreamStatusCode
			p.reconcileTPM(ctx, stats.TotalTokens)
			if p.circuits != nil {
				p.circuits.OnUpstreamSuccess(route.ChannelID)
			}
			if p.logger != nil {
				p.logger.Info(ctx, observability.StageProxy, "upstream proxy completed",
					slog.Int64("channel_id", route.ChannelID),
					slog.Bool("failover", stats.Failover),
					slog.Int("attempt_count", stats.AttemptCount),
					slog.Int64("ttfb_ms", stats.TTFBMs),
					slog.Int64("duration_ms", stats.DurationMs),
					slog.Bool("streaming", streaming),
					slog.Int("total_tokens", stats.TotalTokens),
				)
			}
			return stats, nil
		}

		// A committed response cannot be retried, but an interrupted upstream
		// still counts against its channel. Client and local cancellations do not.
		committed := errors.Is(err, ErrStreamStarted)
		var reason circuitbreaker.FailureReason
		switch {
		case errors.Is(err, ErrClientDisconnected), ctx.Err() != nil, r.Context().Err() != nil:
			return nil, err
		case committed:
			reason = circuitbreaker.FailureUpstreamStream
		case errors.Is(err, ErrFirstChunkTimeout):
			reason = circuitbreaker.FailureFirstChunkTimeout
		case errors.Is(err, ErrUpstreamUnavailable):
			reason = circuitbreaker.FailureUpstreamHTTP
		default:
			return nil, err
		}
		if p.circuits != nil {
			p.circuits.OnUpstreamFailure(route.ChannelID, reason)
		}
		if committed {
			return nil, err
		}

		excluded = append(excluded, route.ChannelID)
		if route.ModelType == config.ModelTypeCapability && route.RingIndex >= 0 {
			failoverFromRingIndex = route.RingIndex
		}
		if p.logger != nil {
			p.logger.Warn(ctx, observability.StageFailover, "upstream attempt failed, retrying",
				slog.String("model", input.RouteRequest.GatewayModelName),
				slog.Int64("failed_channel_id", route.ChannelID),
				slog.String("error", err.Error()),
				slog.Any("excluded_channel_ids", excluded),
				slog.Int("attempt", try+1),
			)
		}
	}

	return nil, ErrFailoverExhausted
}

func (p *Proxy) reconcileTPM(ctx context.Context, actualTokens int) {
	if p.rateLimit == nil {
		return
	}
	reservation, ok := ratelimit.ReservationFromContext(ctx)
	if !ok {
		return
	}
	if err := p.rateLimit.ReconcileTPM(ctx, reservation.ApiKeyID, reservation.RandomSuffix, actualTokens); err != nil && p.logger != nil {
		p.logger.Warn(ctx, observability.StageRateLimit, "tpm reconcile failed",
			slog.Int64("api_key_id", reservation.ApiKeyID),
			slog.Int("actual_tokens", actualTokens),
			slog.String("error", err.Error()),
		)
	}
}

func (p *Proxy) syncOnce(
	parentCtx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	body []byte,
	route router.ChannelRoute,
) (*attemptStats, error) {
	attemptCtx, cancel := context.WithCancel(parentCtx)
	defer cancel()

	go func() {
		select {
		case <-r.Context().Done():
			cancel()
		case <-attemptCtx.Done():
		}
	}()

	connectCtx, cancelConnect := connectContext(attemptCtx, route.ConnectTimeoutMs)
	defer cancelConnect()

	upstreamReq, err := buildUpstreamRequest(connectCtx, body, route, false)
	if err != nil {
		return nil, err
	}

	startedAt := time.Now()
	upstreamResp, err := p.client.Do(upstreamReq)
	if err != nil {
		if errors.Is(err, context.Canceled) && r.Context().Err() != nil {
			return nil, ErrClientDisconnected
		}
		return nil, wrapUpstreamUnavailable(err)
	}
	defer upstreamResp.Body.Close()

	readCtx, cancelRead := readContext(attemptCtx, route.ReadTimeoutMs)
	defer cancelRead()

	responseBody, err := readAllWithContext(readCtx, upstreamResp.Body, maxUpstreamResponseBytes)
	if err != nil {
		if r.Context().Err() != nil {
			return nil, ErrClientDisconnected
		}
		if isReadTimeout(err) {
			return nil, wrapUpstreamUnavailable(err)
		}
		return nil, fmt.Errorf("read upstream response body: %w", err)
	}

	stats := &attemptStats{UpstreamStatusCode: upstreamResp.StatusCode}
	stats.TTFBMs = time.Since(startedAt).Milliseconds()

	if upstreamResp.StatusCode != http.StatusOK {
		detail := strings.TrimSpace(string(responseBody))
		if detail != "" {
			return nil, fmt.Errorf("%w: status=%d body=%s", ErrUpstreamUnavailable, upstreamResp.StatusCode, detail)
		}
		return nil, fmt.Errorf("%w: status=%d", ErrUpstreamUnavailable, upstreamResp.StatusCode)
	}

	captureUsageFromJSONBody(responseBody, stats)

	contentType := upstreamResp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/json"
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(upstreamResp.StatusCode)
	if _, err := w.Write(responseBody); err != nil {
		return nil, err
	}
	return stats, nil
}
