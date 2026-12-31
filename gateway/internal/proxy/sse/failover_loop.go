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
	var (
		uncertainRecord *AttemptRecord
		uncertainStats  attemptStats
		uncertainReason string
		lastErr         error
	)

	rememberUncertain := func(rec AttemptRecord, partial *attemptStats, reason string) {
		uncertainRecord = &rec
		if partial != nil {
			uncertainStats = *partial
		}
		uncertainReason = reason
	}

	finalizeFailure := func(err error, fallbackReason string) error {
		stats.DurationMs = time.Since(startedAt).Milliseconds()
		stats.UsageStatus = UsageStatusUnknown
		if uncertainRecord != nil {
			stats.HasUncertainAttempt = true
			// Attribute uncertain failures (e.g. timeout on channel A followed by 503 on B) to channel A.
			stats.ChannelID = uncertainRecord.ChannelID
			stats.Provider = uncertainRecord.UpstreamProvider
			stats.UsageReason = uncertainReason
			stats.applyAttemptStats(&uncertainStats)
			stats.TTFBMs = uncertainStats.TTFBMs
			stats.UpstreamStatusCode = uncertainRecord.HTTPStatus
			stats.UpstreamRequestID = uncertainRecord.UpstreamRequestID
		} else if stats.UsageReason == "" {
			stats.UsageReason = fallbackReason
		}
		return wrapAttemptError(err, stats)
	}

	for try := 0; try < 8; try++ {
		route, err := p.resolveRoute(ctx, input, excluded, useInitialRoute, failoverFromRingIndex)
		if err != nil {
			if lastErr == nil {
				return nil, err
			}
			return nil, finalizeFailure(err, UsageReasonUpstreamFailed)
		}
		useInitialRoute = false
		stats.ChannelID = route.ChannelID
		stats.Provider = route.Provider
		stats.AttemptCount = try + 1
		if try > 0 {
			stats.Failover = true
		}

		attemptStart := time.Now()
		attemptStats, err := attempt(ctx, w, r, input.Body, route)
		attemptDur := time.Since(attemptStart).Milliseconds()

		rec := AttemptRecord{
			Attempt:          try + 1,
			ChannelID:        route.ChannelID,
			UpstreamProvider: route.Provider,
			DurationMs:       attemptDur,
		}
		if attemptStats != nil {
			// Never settle an earlier partial reading after a contradictory final frame.
			if attemptStats.SawInvalidUsage {
				attemptStats.UsageKnown = false
				attemptStats.tokenUsageStats = tokenUsageStats{}
			}
			rec.HTTPStatus = attemptStats.UpstreamStatusCode
			rec.UpstreamRequestID = attemptStats.UpstreamRequestID
			rec.Committed = attemptStats.Committed
			rec.UsageKnown = attemptStats.UsageKnown
			rec.TotalTokens = attemptStats.TotalTokens
		}

		if err == nil {
			rec.Outcome = "ok"
			stats.Attempts = append(stats.Attempts, rec)
			stats.TTFBMs = attemptStats.TTFBMs
			stats.DurationMs = time.Since(startedAt).Milliseconds()
			stats.applyAttemptStats(attemptStats)
			stats.UpstreamStatusCode = attemptStats.UpstreamStatusCode
			stats.UpstreamRequestID = attemptStats.UpstreamRequestID
			if attemptStats.UsageKnown {
				stats.UsageStatus = UsageStatusKnown
				stats.UsageReason = UsageReasonProviderReported
				stats.ReconcileStatus = p.reconcileTPM(ctx, stats.TotalTokens)
			} else {
				// Never coerce missing or invalid usage to zero; keep the Phase 1 reservation active.
				stats.UsageStatus = UsageStatusUnknown
				stats.UsageReason = UsageReasonMissingUsage
				if attemptStats.SawInvalidUsage {
					stats.UsageReason = UsageReasonInvalidUsage
				}
				stats.ReconcileStatus = "kept_reservation"
				if p.logger != nil {
					p.logger.Warn(ctx, observability.StageRateLimit, "upstream usage missing or invalid; keeping tpm reservation",
						slog.Int64("channel_id", route.ChannelID),
						slog.Bool("streaming", streaming),
						slog.String("usage_reason", stats.UsageReason),
					)
				}
			}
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
					slog.String("usage_status", stats.UsageStatus),
					slog.String("usage_reason", stats.UsageReason),
					slog.String("reconcile_status", stats.ReconcileStatus),
					slog.Int("total_tokens", stats.TotalTokens),
				)
			}
			return stats, nil
		}

		lastErr = err
		if attemptStats != nil {
			stats.TTFBMs = attemptStats.TTFBMs
			stats.UpstreamStatusCode = attemptStats.UpstreamStatusCode
			stats.UpstreamRequestID = attemptStats.UpstreamRequestID
			stats.applyAttemptStats(attemptStats)
		}
		stats.DurationMs = time.Since(startedAt).Milliseconds()

		// A committed response cannot be retried, but an interrupted upstream
		// still counts against its channel. Client and local cancellations do not.
		committed := errors.Is(err, ErrStreamStarted)
		var clientErr *UpstreamClientError
		var reason circuitbreaker.FailureReason
		switch {
		case errors.As(err, &clientErr):
			rec.Outcome = "client_error"
			stats.Attempts = append(stats.Attempts, rec)
			// Preserve any prior uncertain attempt (e.g. channel A timed out, channel B returned 400).
			if uncertainRecord != nil {
				return nil, finalizeFailure(err, "client_error")
			}
			stats.UsageStatus = UsageStatusUnknown
			stats.UsageReason = "client_error"
			// Single caller request error (e.g. 400 context limit): do not trip circuit breaker or fail over.
			return nil, finalizeFailure(err, "client_error")
		case errors.Is(err, ErrClientDisconnected), ctx.Err() != nil, r.Context().Err() != nil:
			rec.Outcome = UsageReasonClientDisconnected
			stats.Attempts = append(stats.Attempts, rec)
			stats.UsageStatus = UsageStatusUnknown
			stats.UsageReason = UsageReasonClientDisconnected
			stats.HasUncertainAttempt = true
			return nil, wrapAttemptError(err, stats)
		case committed:
			rec.Outcome = UsageReasonStreamInterrupted
			stats.Attempts = append(stats.Attempts, rec)
			reason = circuitbreaker.FailureUpstreamStream
			stats.UsageStatus = UsageStatusUnknown
			stats.UsageReason = UsageReasonStreamInterrupted
			stats.HasUncertainAttempt = true
			if p.circuits != nil {
				p.circuits.OnUpstreamFailure(route.ChannelID, reason)
			}
			return nil, wrapAttemptError(err, stats)
		case errors.Is(err, ErrFirstChunkTimeout), errors.Is(err, ErrUpstreamTimeout):
			rec.Outcome = UsageReasonUpstreamTimeout
			stats.Attempts = append(stats.Attempts, rec)
			if uncertainRecord == nil {
				rememberUncertain(rec, attemptStats, UsageReasonUpstreamTimeout)
			}
			stats.HasUncertainAttempt = true
			reason = circuitbreaker.FailureFirstChunkTimeout
			if errors.Is(err, ErrUpstreamTimeout) {
				reason = circuitbreaker.FailureUpstreamHTTP
			}
			stats.UsageStatus = UsageStatusUnknown
			stats.UsageReason = UsageReasonUpstreamTimeout
		case errors.Is(err, ErrUpstreamEmptyStream):
			rec.Outcome = UsageReasonEmptyStream
			stats.Attempts = append(stats.Attempts, rec)
			if uncertainRecord == nil {
				rememberUncertain(rec, attemptStats, UsageReasonEmptyStream)
			}
			stats.HasUncertainAttempt = true
			reason = circuitbreaker.FailureUpstreamHTTP
			stats.UsageStatus = UsageStatusUnknown
			stats.UsageReason = UsageReasonEmptyStream
		case errors.Is(err, ErrUpstreamUnavailable):
			rec.Outcome = UsageReasonUpstreamFailed
			stats.Attempts = append(stats.Attempts, rec)
			if attemptStats != nil && attemptStats.UpstreamAccepted && uncertainRecord == nil {
				rememberUncertain(rec, attemptStats, UsageReasonUpstreamFailed)
				stats.HasUncertainAttempt = true
			}
			reason = circuitbreaker.FailureUpstreamHTTP
			stats.UsageStatus = UsageStatusUnknown
			stats.UsageReason = UsageReasonUpstreamFailed
		default:
			outcome := UsageReasonUpstreamFailed
			if attemptStats != nil && attemptStats.UpstreamAccepted {
				outcome = UsageReasonStreamInterrupted
				rec.Outcome = outcome
				stats.Attempts = append(stats.Attempts, rec)
				if uncertainRecord == nil {
					rememberUncertain(rec, attemptStats, outcome)
				}
				stats.HasUncertainAttempt = true
				if p.circuits != nil {
					p.circuits.OnUpstreamFailure(route.ChannelID, circuitbreaker.FailureUpstreamHTTP)
				}
			} else {
				rec.Outcome = outcome
				stats.Attempts = append(stats.Attempts, rec)
			}
			stats.UsageStatus = UsageStatusUnknown
			stats.UsageReason = outcome
			return nil, finalizeFailure(err, outcome)
		}
		if p.circuits != nil {
			p.circuits.OnUpstreamFailure(route.ChannelID, reason)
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

	return nil, finalizeFailure(ErrFailoverExhausted, UsageReasonUpstreamFailed)
}

func (p *Proxy) reconcileTPM(ctx context.Context, actualTokens int) string {
	if p.rateLimit == nil {
		return "disabled"
	}
	reservation, ok := ratelimit.ReservationFromContext(ctx)
	if !ok {
		return "no_reservation"
	}
	reconcileCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	status, err := p.rateLimit.ReconcileTPMWithStatus(reconcileCtx, reservation.ApiKeyID, reservation.RandomSuffix, actualTokens)
	if err != nil {
		if p.logger != nil {
			p.logger.Warn(ctx, observability.StageRateLimit, "tpm reconcile failed",
				slog.Int64("api_key_id", reservation.ApiKeyID),
				slog.Int("actual_tokens", actualTokens),
				slog.String("error", err.Error()),
			)
		}
		return "failed"
	}
	switch status {
	case ratelimit.ReconcileUpdated:
		return "updated"
	case ratelimit.ReconcileLatePenalty:
		return "late_penalty"
	case ratelimit.ReconcileDuplicate:
		return "duplicate"
	default:
		return "expired_zero"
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
	stopWatching := context.AfterFunc(r.Context(), cancel)
	defer stopWatching()

	// Decouple TCP connect timeout (dial-only via context value) from response read timeout.
	readCtx, cancelRead := readContext(attemptCtx, route.ReadTimeoutMs)
	defer cancelRead()

	upstreamReq, err := buildUpstreamRequest(withConnectTimeout(readCtx, route.ConnectTimeoutMs), body, route, false)
	if err != nil {
		return nil, err
	}

	startedAt := time.Now()
	upstreamResp, err := p.client.Do(upstreamReq)
	if err != nil {
		if r.Context().Err() != nil {
			return nil, ErrClientDisconnected
		}
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(readCtx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("%w: %w", ErrUpstreamTimeout, err)
		}
		return nil, wrapUpstreamUnavailable(err)
	}
	respBody := wrapOnceClose(upstreamResp.Body)
	defer respBody.Close()

	stats := &attemptStats{
		UpstreamStatusCode: upstreamResp.StatusCode,
		UpstreamRequestID:  extractUpstreamRequestID(upstreamResp.Header),
	}
	if upstreamResp.StatusCode == http.StatusOK {
		stats.UpstreamAccepted = true
	}

	responseBody, err := readAllWithContext(readCtx, respBody, maxUpstreamResponseBytes)
	if err != nil {
		if r.Context().Err() != nil {
			return stats, ErrClientDisconnected
		}
		if isReadTimeout(err) {
			return stats, fmt.Errorf("%w: %w", ErrUpstreamTimeout, err)
		}
		return stats, fmt.Errorf("read upstream response body: %w", err)
	}

	stats.TTFBMs = time.Since(startedAt).Milliseconds()

	if isClientRejectionStatus(upstreamResp.StatusCode) {
		return stats, &UpstreamClientError{
			StatusCode:  upstreamResp.StatusCode,
			ContentType: upstreamResp.Header.Get("Content-Type"),
			Body:        responseBody,
		}
	}
	if upstreamResp.StatusCode != http.StatusOK {
		detail := strings.TrimSpace(string(responseBody))
		if detail != "" {
			return stats, fmt.Errorf("%w: status=%d body=%s", ErrUpstreamUnavailable, upstreamResp.StatusCode, detail)
		}
		return stats, fmt.Errorf("%w: status=%d", ErrUpstreamUnavailable, upstreamResp.StatusCode)
	}

	captureUsageFromJSONBody(responseBody, stats)

	contentType := upstreamResp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/json"
	}
	stats.Committed = true
	w.Header().Set("Content-Type", contentType)
	if stats.UpstreamRequestID != "" {
		w.Header().Set("X-Upstream-Request-Id", stats.UpstreamRequestID)
	}
	w.WriteHeader(upstreamResp.StatusCode)
	if _, err := w.Write(responseBody); err != nil {
		return stats, fmt.Errorf("%w: write: %w", ErrClientDisconnected, err)
	}
	stats.ResponseComplete = true
	return stats, nil
}
