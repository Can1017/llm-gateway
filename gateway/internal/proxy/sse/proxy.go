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
	if _, ok := w.(http.Flusher); !ok {
		return nil, ErrStreamingUnsupported
	}
	return p.failoverLoop(ctx, w, r, input, p.streamOnce, true)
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

func (p *Proxy) streamOnce(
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

	upstreamReq, err := buildUpstreamRequest(attemptCtx, body, route, true)
	if err != nil {
		return nil, err
	}

	// Bound the entire wait through the first complete data event. A deadline
	// on upstreamReq itself would also interrupt a healthy long-running tail.
	started := time.Now()
	var timer *time.Timer
	if route.FirstChunkTimeoutMs > 0 {
		timer = time.AfterFunc(time.Duration(route.FirstChunkTimeoutMs)*time.Millisecond, cancel)
		defer timer.Stop()
	}

	resp, err := doUpstreamWithConnectTimeout(p.client, upstreamReq, route.ConnectTimeoutMs)
	var scanner *bufio.Scanner
	var first event
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			err = fmt.Errorf("status=%d body=%s", resp.StatusCode, readUpstreamErrorBody(resp.Body))
		} else {
			scanner = bufio.NewScanner(resp.Body)
			scanner.Buffer(nil, maxEventBytes)
			for err == nil && first.data == "" {
				first, err = readEvent(scanner)
			}
		}
	}
	expired := timer != nil && !timer.Stop()
	if r.Context().Err() != nil {
		return nil, ErrClientDisconnected
	}
	if parentCtx.Err() != nil {
		return nil, parentCtx.Err()
	}
	if expired {
		return nil, ErrFirstChunkTimeout
	}
	if err != nil {
		return nil, wrapUpstreamUnavailable(err)
	}

	stats := &attemptStats{UpstreamStatusCode: resp.StatusCode, TTFBMs: time.Since(started).Milliseconds()}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)

	// Once committed, never switch providers or append a JSON error.
	controller := http.NewResponseController(w)
	for current := first; ; {
		if _, err := io.WriteString(w, current.wire); err != nil {
			return nil, fmt.Errorf("%w: write: %w", ErrClientDisconnected, err)
		}
		if err := controller.Flush(); err != nil {
			return nil, fmt.Errorf("%w: flush: %w", ErrClientDisconnected, err)
		}
		if r.Context().Err() != nil {
			return nil, ErrClientDisconnected
		}
		if err := parentCtx.Err(); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrStreamStarted, err)
		}
		if current.data == "[DONE]" {
			return stats, nil
		}
		if containsUsageField(current.data) {
			captureUsageFromLine("data: "+current.data, stats)
		}
		current, err = readEvent(scanner)
		if r.Context().Err() != nil {
			return nil, ErrClientDisconnected
		}
		if parentCtx.Err() != nil {
			return nil, fmt.Errorf("%w: %w", ErrStreamStarted, parentCtx.Err())
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrStreamStarted, err)
		}
	}
}

// Limit one event, including multi-line data and comments, not the entire stream.
const maxEventBytes = 1 << 20

type event struct {
	wire string
	data string
}

// Chat Completions uses blank-line-delimited SSE with LF or CRLF.
// Never dispatch a partial event at EOF, even if its last line says [DONE].
func readEvent(scanner *bufio.Scanner) (event, error) {
	var wire, data strings.Builder
	for scanner.Scan() {
		line := scanner.Text()
		if wire.Len()+len(line)+1 > maxEventBytes {
			return event{}, errors.New("SSE event too large")
		}
		wire.WriteString(line)
		wire.WriteByte('\n')
		if line == "" {
			return event{wire.String(), strings.TrimSpace(data.String())}, nil
		}
		if value, ok := strings.CutPrefix(line, "data:"); ok {
			data.WriteString(strings.TrimPrefix(value, " "))
			data.WriteByte('\n')
		}
	}
	if err := scanner.Err(); err != nil {
		return event{}, err
	}
	return event{}, io.ErrUnexpectedEOF
}
