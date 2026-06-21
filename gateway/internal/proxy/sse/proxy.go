package sse

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/circuitbreaker"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

var (
	ErrStreamingUnsupported = errors.New("streaming is not supported by the HTTP server")
	ErrFirstChunkTimeout    = errors.New("upstream first chunk timeout")
	ErrClientDisconnected   = errors.New("client disconnected")
	ErrFailoverExhausted    = errors.New("upstream failover exhausted")
	ErrUpstreamUnavailable  = errors.New("upstream unavailable")
)

type Proxy struct {
	client   *http.Client
	router   *router.Router
	circuits circuitObserver
	logger   logger
}

func NewProxy(opts Options) *Proxy {
	lg := opts.Logger
	if lg == nil {
		lg = log.Default()
	}
	return &Proxy{
		client:   newUpstreamClient(),
		router:   opts.Router,
		circuits: opts.Circuits,
		logger:   lg,
	}
}

func (p *Proxy) ProxyChatCompletions(
	ctx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	input Input,
) (*Stats, error) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return nil, ErrStreamingUnsupported
	}

	excluded := make([]int64, 0, 2)
	stats := &Stats{
		PrimaryChannelID: input.InitialRoute.ChannelID,
	}
	startedAt := time.Now()
	useInitialRoute := input.InitialRoute.ChannelID > 0

	for attempt := 0; attempt < 8; attempt++ {
		route, err := p.resolveRoute(ctx, input, excluded, useInitialRoute)
		if err != nil {
			return nil, err
		}
		useInitialRoute = false
		stats.AttemptCount = attempt + 1
		if attempt > 0 {
			stats.Failover = true
		}

		attemptStats, err := p.streamOnce(ctx, w, r, flusher, input.Body, route)
		if err == nil {
			stats.ChannelID = route.ChannelID
			stats.TTFBMs = attemptStats.TTFBMs
			stats.DurationMs = time.Since(startedAt).Milliseconds()
			stats.applyAttemptStats(attemptStats)
			stats.UpstreamStatusCode = attemptStats.UpstreamStatusCode
			if p.circuits != nil {
				p.circuits.OnUpstreamSuccess(route.ChannelID)
			}
			p.logger.Printf(
				"sse proxy completed: channel_id=%d failover=%t attempts=%d ttfb_ms=%d duration_ms=%d",
				stats.ChannelID,
				stats.Failover,
				stats.AttemptCount,
				stats.TTFBMs,
				stats.DurationMs,
			)
			return stats, nil
		}

		if errors.Is(err, ErrClientDisconnected) {
			return nil, err
		}
		if !isFailoverEligible(err) {
			return nil, err
		}

		excluded = append(excluded, route.ChannelID)
		if p.circuits != nil {
			reason := circuitbreaker.FailureUpstreamStream
			if errors.Is(err, ErrFirstChunkTimeout) {
				reason = circuitbreaker.FailureFirstChunkTimeout
			} else if errors.Is(err, ErrUpstreamUnavailable) {
				reason = circuitbreaker.FailureUpstreamHTTP
			}
			p.circuits.OnUpstreamFailure(route.ChannelID, reason)
		}
		p.logger.Printf(
			"sse proxy failover: model=%s failed_channel_id=%d reason=%v excluded=%v",
			input.RouteRequest.GatewayModelName,
			route.ChannelID,
			err,
			excluded,
		)
	}

	return nil, ErrFailoverExhausted
}

func (p *Proxy) resolveRoute(
	ctx context.Context,
	input Input,
	excluded []int64,
	useInitialRoute bool,
) (router.ChannelRoute, error) {
	if useInitialRoute && input.InitialRoute.ChannelID > 0 {
		for _, channelID := range excluded {
			if channelID == input.InitialRoute.ChannelID {
				useInitialRoute = false
				break
			}
		}
		if useInitialRoute {
			return input.InitialRoute, nil
		}
	}
	if p.router == nil {
		return router.ChannelRoute{}, router.ErrNoAvailableChannel
	}

	req := input.RouteRequest
	req.ExcludeChannelIDs = excluded
	_, route, err := p.router.Route(ctx, req)
	return route, err
}

func isFailoverEligible(err error) bool {
	return errors.Is(err, ErrFirstChunkTimeout) || errors.Is(err, ErrUpstreamUnavailable)
}

func (p *Proxy) streamOnce(
	parentCtx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	flusher http.Flusher,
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

	upstreamReq, err := buildUpstreamRequest(connectCtx, body, route)
	if err != nil {
		return nil, err
	}

	upstreamResp, err := p.client.Do(upstreamReq)
	if err != nil {
		if errors.Is(err, context.Canceled) && r.Context().Err() != nil {
			return nil, ErrClientDisconnected
		}
		return nil, fmt.Errorf("upstream request failed: %w", err)
	}
	defer upstreamResp.Body.Close()

	if upstreamResp.StatusCode != http.StatusOK {
		detail := readUpstreamErrorBody(upstreamResp.Body)
		if detail != "" {
			return nil, fmt.Errorf("%w: status=%d body=%s", ErrUpstreamUnavailable, upstreamResp.StatusCode, detail)
		}
		return nil, fmt.Errorf("%w: status=%d", ErrUpstreamUnavailable, upstreamResp.StatusCode)
	}

	readCtx, cancelRead := readContext(attemptCtx, route.ReadTimeoutMs)
	defer cancelRead()

	reader := bufio.NewReader(upstreamResp.Body)
	firstLineCh := make(chan lineResult, 1)
	go func() {
		line, readErr := reader.ReadString('\n')
		select {
		case firstLineCh <- lineResult{line: line, err: readErr}:
		case <-readCtx.Done():
		}
	}()

	firstChunkTimer := time.NewTimer(time.Duration(route.FirstChunkTimeoutMs) * time.Millisecond)
	defer firstChunkTimer.Stop()

	stats := &attemptStats{UpstreamStatusCode: upstreamResp.StatusCode}
	probeStartedAt := time.Now()

	select {
	case <-readCtx.Done():
		if r.Context().Err() != nil {
			return nil, ErrClientDisconnected
		}
		return nil, ErrFirstChunkTimeout
	case <-firstChunkTimer.C:
		return nil, ErrFirstChunkTimeout
	case result := <-firstLineCh:
		if result.err != nil {
			if errors.Is(result.err, io.EOF) {
				return nil, ErrUpstreamUnavailable
			}
			if errors.Is(result.err, context.Canceled) && r.Context().Err() != nil {
				return nil, ErrClientDisconnected
			}
			return nil, fmt.Errorf("read upstream first sse line: %w", result.err)
		}
		stats.TTFBMs = time.Since(probeStartedAt).Milliseconds()

		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.WriteHeader(http.StatusOK)
		flusher.Flush()

		if err := writeSSELine(w, flusher, result.line); err != nil {
			return nil, err
		}
		captureUsageFromLine(result.line, stats)

		if isStreamDoneLine(result.line) {
			return stats, nil
		}

		if err := forwardRemainingLines(readCtx, w, flusher, reader, stats); err != nil {
			if errors.Is(err, context.Canceled) && r.Context().Err() != nil {
				return nil, ErrClientDisconnected
			}
			return nil, err
		}
		return stats, nil
	}
}

type lineResult struct {
	line string
	err  error
}

func forwardRemainingLines(
	ctx context.Context,
	w http.ResponseWriter,
	flusher http.Flusher,
	reader *bufio.Reader,
	stats *attemptStats,
) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		line, err := reader.ReadString('\n')
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("read upstream sse line: %w", err)
		}

		if err := writeSSELine(w, flusher, line); err != nil {
			return err
		}
		captureUsageFromLine(line, stats)

		if isStreamDoneLine(line) {
			return nil
		}
	}
}

func writeSSELine(w http.ResponseWriter, flusher http.Flusher, line string) error {
	if _, err := io.WriteString(w, line); err != nil {
		return err
	}
	if !strings.HasSuffix(line, "\n") {
		if _, err := io.WriteString(w, "\n"); err != nil {
			return err
		}
	}
	flusher.Flush()
	return nil
}

func isStreamDoneLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed == "data: [DONE]" || trimmed == "[DONE]"
}
