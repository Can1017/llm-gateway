package sse

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/ratelimit"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

var (
	ErrStreamingUnsupported = errors.New("streaming is not supported by the HTTP server")
	ErrFirstChunkTimeout    = errors.New("upstream first chunk timeout")
	ErrClientDisconnected   = errors.New("client disconnected")
	ErrFailoverExhausted    = errors.New("upstream failover exhausted")
	ErrUpstreamUnavailable  = errors.New("upstream unavailable")
	// ErrStreamStarted means response headers were already sent to the client.
	ErrStreamStarted = errors.New("upstream stream already started")
)

type Proxy struct {
	client    *http.Client
	router    *router.Router
	circuits  circuitObserver
	rateLimit *ratelimit.Limiter
	logger    requestLogger
}

func NewProxy(opts Options) *Proxy {
	lg := opts.Logger
	if lg == nil {
		lg = observability.NopLogger()
	}
	return &Proxy{
		client:    newUpstreamClient(),
		router:    opts.Router,
		circuits:  opts.Circuits,
		rateLimit: opts.RateLimit,
		logger:    lg,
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

	return p.failoverLoop(ctx, w, r, input, func(
		attemptCtx context.Context,
		writer http.ResponseWriter,
		request *http.Request,
		body []byte,
		route router.ChannelRoute,
		_ http.Flusher,
	) (*attemptStats, error) {
		return p.streamOnce(attemptCtx, writer, request, flusher, body, route)
	}, true)
}

func (p *Proxy) ProxySyncChatCompletions(
	ctx context.Context,
	w http.ResponseWriter,
	r *http.Request,
	input Input,
) (*Stats, error) {
	return p.failoverLoop(ctx, w, r, input, p.syncOnce, false)
}

func (p *Proxy) resolveRoute(
	ctx context.Context,
	input Input,
	excluded []int64,
	useInitialRoute bool,
	failoverFromRingIndex int,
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
	if input.InitialRoute.ModelType == config.ModelTypeCapability && failoverFromRingIndex >= 0 {
		req.FailoverStep = true
		req.FailoverFromRingIndex = failoverFromRingIndex
	}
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

	upstreamReq, err := buildUpstreamRequest(attemptCtx, body, route, true)
	if err != nil {
		return nil, err
	}

	upstreamResp, err := doUpstreamWithConnectTimeout(p.client, upstreamReq, route.ConnectTimeoutMs)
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

	firstChunkCtx, cancelFirstChunk := firstChunkContext(attemptCtx, route.FirstChunkTimeoutMs)
	defer cancelFirstChunk()

	reader := bufio.NewReader(upstreamResp.Body)
	firstLineCh := make(chan lineResult, 1)
	go func() {
		line, readErr := reader.ReadString('\n')
		select {
		case firstLineCh <- lineResult{line: line, err: readErr}:
		case <-firstChunkCtx.Done():
		}
	}()

	stats := &attemptStats{UpstreamStatusCode: upstreamResp.StatusCode}
	probeStartedAt := time.Now()

	select {
	case <-firstChunkCtx.Done():
		if r.Context().Err() != nil {
			return nil, ErrClientDisconnected
		}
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

		if err := forwardRemainingLines(attemptCtx, w, flusher, reader, stats); err != nil {
			if errors.Is(err, context.Canceled) && r.Context().Err() != nil {
				return nil, ErrClientDisconnected
			}
			return nil, fmt.Errorf("%w: %w", ErrStreamStarted, err)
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
