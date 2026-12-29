package sse

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/ratelimit"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

var (
	ErrStreamingUnsupported     = errors.New("streaming is not supported by the HTTP server")
	ErrFirstChunkTimeout        = errors.New("upstream first chunk timeout")
	ErrStreamIdleTimeout        = errors.New("upstream stream idle timeout")
	ErrUpstreamTimeout          = errors.New("upstream timeout")
	ErrUpstreamEmptyStream      = errors.New("upstream closed stream before first event")
	ErrClientDisconnected       = errors.New("client disconnected")
	ErrFailoverExhausted        = errors.New("upstream failover exhausted")
	ErrUpstreamUnavailable      = errors.New("upstream unavailable")
	ErrUpstreamResponseTooLarge = errors.New("upstream response exceeds size limit")
	// ErrStreamStarted means response headers were already sent to the client.
	ErrStreamStarted = errors.New("upstream stream already started")
)

const (
	maxUpstreamClientErrorBytes = 64 << 10
	defaultStreamIdleTimeout    = 60 * time.Second
)

// UpstreamClientError represents a non-retryable 4xx rejection caused by the caller's request
// (e.g. HTTP 400 context length exceeded). It must not trip the channel circuit breaker or trigger failover.
type UpstreamClientError struct {
	StatusCode  int
	ContentType string
	Body        []byte
}

func (e *UpstreamClientError) Error() string {
	return fmt.Sprintf("upstream client error: status=%d body_bytes=%d", e.StatusCode, len(e.Body))
}

func isClientRejectionStatus(code int) bool {
	return code >= http.StatusBadRequest &&
		code < http.StatusInternalServerError &&
		code != http.StatusUnauthorized &&
		code != http.StatusForbidden &&
		code != http.StatusRequestTimeout &&
		code != http.StatusTooManyRequests
}

type Proxy struct {
	client            *http.Client
	router            *router.Router
	circuits          circuitObserver
	rateLimit         *ratelimit.Limiter
	logger            requestLogger
	injectStreamUsage bool
	streamIdleTimeout time.Duration
}

func NewProxy(opts Options) *Proxy {
	lg := opts.Logger
	if lg == nil {
		lg = observability.NopLogger()
	}
	idleTimeout := opts.StreamIdleTimeout
	if idleTimeout <= 0 {
		idleTimeout = defaultStreamIdleTimeout
	}
	return &Proxy{
		client:            newUpstreamClient(),
		router:            opts.Router,
		circuits:          opts.Circuits,
		rateLimit:         opts.RateLimit,
		logger:            lg,
		injectStreamUsage: opts.InjectStreamUsage,
		streamIdleTimeout: idleTimeout,
	}
}

var scannerBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, 8*1024)
		return &b
	},
}

// CloseIdleConnections releases idle connections in the shared upstream transport pool.
func (p *Proxy) CloseIdleConnections() {
	if p != nil && p.client != nil {
		p.client.CloseIdleConnections()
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

	upstreamBody, injectedUsage := prepareStreamBody(body, p.injectStreamUsage)

	// Bound the entire wait through the first forwardable data event. A deadline
	// on upstreamReq itself would also interrupt a healthy long-running tail.
	started := time.Now()
	var timer *time.Timer
	if route.FirstChunkTimeoutMs > 0 {
		timer = time.AfterFunc(time.Duration(route.FirstChunkTimeoutMs)*time.Millisecond, cancel)
		defer timer.Stop()
	}

	stats := &attemptStats{}
	var (
		resp    *http.Response
		scanner *bufio.Scanner
		first   event
		err     error
	)

	for {
		var upstreamReq *http.Request
		upstreamReq, err = buildUpstreamRequest(attemptCtx, upstreamBody, route, true)
		if err != nil {
			return nil, err
		}
		resp, err = doUpstreamWithConnectTimeout(p.client, upstreamReq, route.ConnectTimeoutMs)
		if err != nil {
			break
		}
		stats.UpstreamStatusCode = resp.StatusCode
		stats.UpstreamRequestID = extractUpstreamRequestID(resp.Header)
		// Controlled fallback: if our injected include_usage was rejected with HTTP 400
		// before generation began, retry the same channel once with the original body.
		if injectedUsage && resp.StatusCode == http.StatusBadRequest {
			_ = readUpstreamErrorBody(resp.Body)
			_ = resp.Body.Close()
			injectedUsage = false
			upstreamBody = body
			continue
		}
		if isClientRejectionStatus(resp.StatusCode) {
			errBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxUpstreamClientErrorBytes))
			ct := resp.Header.Get("Content-Type")
			_ = resp.Body.Close()
			resp = nil
			err = &UpstreamClientError{
				StatusCode:  stats.UpstreamStatusCode,
				ContentType: ct,
				Body:        errBody,
			}
			break
		}
		if resp.StatusCode != http.StatusOK {
			err = fmt.Errorf("status=%d body=%s", resp.StatusCode, readUpstreamErrorBody(resp.Body))
			_ = resp.Body.Close()
			resp = nil
			break
		}
		stats.UpstreamAccepted = true
		bufPtr := scannerBufPool.Get().(*[]byte)
		defer func() {
			if cap(*bufPtr) <= 64*1024 {
				scannerBufPool.Put(bufPtr)
			}
		}()
		scanner = bufio.NewScanner(resp.Body)
		scanner.Buffer(*bufPtr, maxEventBytes)
		// Wait until the first forwardable event (skip heartbeats and injected usage-only frames)
		// before stopping the first-event timer or committing HTTP 200.
		for {
			first, err = readEvent(scanner)
			if err != nil {
				break
			}
			if first.data == "" {
				continue
			}
			if first.data != "[DONE]" && containsUsageField(first.data) {
				captureUsageFromLine("data: "+first.data, stats)
				if injectedUsage && isSyntheticUsageOnlyEvent(first.data) {
					continue
				}
			}
			break
		}
		break
	}
	if resp != nil {
		resp.Body = wrapOnceClose(resp.Body)
		defer resp.Body.Close()
	}

	expired := timer != nil && !timer.Stop()
	if r.Context().Err() != nil {
		return stats, ErrClientDisconnected
	}
	if parentCtx.Err() != nil {
		return stats, parentCtx.Err()
	}
	if expired {
		return stats, ErrFirstChunkTimeout
	}
	if err != nil {
		if stats.UpstreamAccepted && errors.Is(err, io.ErrUnexpectedEOF) {
			return stats, fmt.Errorf("%w: %w", ErrUpstreamEmptyStream, err)
		}
		return stats, wrapUpstreamUnavailable(err)
	}

	stats.TTFBMs = time.Since(started).Milliseconds()
	stats.Committed = true
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if stats.UpstreamRequestID != "" {
		w.Header().Set("X-Upstream-Request-Id", stats.UpstreamRequestID)
	}
	w.WriteHeader(http.StatusOK)

	// Once committed, never switch providers or append a JSON error.
	controller := http.NewResponseController(w)
	for current := first; ; {
		if current.data != "[DONE]" && containsUsageField(current.data) {
			captureUsageFromLine("data: "+current.data, stats)
			if injectedUsage && isSyntheticUsageOnlyEvent(current.data) {
				var idleTimedOut bool
				current, idleTimedOut, err = readCommittedEvent(scanner, resp.Body, p.streamIdleTimeout, cancel)
				if r.Context().Err() != nil {
					return stats, ErrClientDisconnected
				}
				if idleTimedOut {
					return stats, fmt.Errorf("%w: %w", ErrStreamStarted, ErrStreamIdleTimeout)
				}
				if parentCtx.Err() != nil {
					return stats, fmt.Errorf("%w: %w", ErrStreamStarted, parentCtx.Err())
				}
				if err != nil {
					return stats, fmt.Errorf("%w: %w", ErrStreamStarted, err)
				}
				continue
			}
		}
		if _, err := io.WriteString(w, current.wire); err != nil {
			return stats, fmt.Errorf("%w: write: %w", ErrClientDisconnected, err)
		}
		if err := controller.Flush(); err != nil {
			return stats, fmt.Errorf("%w: flush: %w", ErrClientDisconnected, err)
		}
		if current.data == "[DONE]" {
			// Complete once [DONE] has been written and flushed cleanly, before checking
			// cancellation so a simultaneous client close does not downgrade verified usage.
			drainStreamTail(resp.Body, sseTailDrainBytes, sseTailDrainTimeout)
			stats.ResponseComplete = true
			return stats, nil
		}
		if r.Context().Err() != nil {
			return stats, ErrClientDisconnected
		}
		if err := parentCtx.Err(); err != nil {
			return stats, fmt.Errorf("%w: %w", ErrStreamStarted, err)
		}
		var idleTimedOut bool
		current, idleTimedOut, err = readCommittedEvent(scanner, resp.Body, p.streamIdleTimeout, cancel)
		if r.Context().Err() != nil {
			return stats, ErrClientDisconnected
		}
		if idleTimedOut {
			return stats, fmt.Errorf("%w: %w", ErrStreamStarted, ErrStreamIdleTimeout)
		}
		if parentCtx.Err() != nil {
			return stats, fmt.Errorf("%w: %w", ErrStreamStarted, parentCtx.Err())
		}
		if err != nil {
			return stats, fmt.Errorf("%w: %w", ErrStreamStarted, err)
		}
	}
}

// Limit one event, including multi-line data and comments, not the entire stream.
const (
	maxEventBytes       = 1 << 20
	sseTailDrainBytes   = 512
	sseTailDrainTimeout = 15 * time.Millisecond
)

func readCommittedEvent(
	scanner *bufio.Scanner,
	body io.ReadCloser,
	idleTimeout time.Duration,
	cancel context.CancelFunc,
) (event, bool, error) {
	if idleTimeout <= 0 {
		ev, err := readEvent(scanner)
		return ev, false, err
	}
	var expired atomic.Bool
	timer := time.AfterFunc(idleTimeout, func() {
		expired.Store(true)
		cancel()
		if body != nil {
			_ = body.Close()
		}
	})
	ev, err := readEvent(scanner)
	stopped := timer.Stop()
	timedOut := expired.Load() || (!stopped && err != nil)
	return ev, timedOut, err
}

func drainStreamTail(body io.ReadCloser, maxBytes int64, timeout time.Duration) {
	if body == nil {
		return
	}
	timer := time.AfterFunc(timeout, func() {
		_ = body.Close()
	})
	_, _ = io.Copy(io.Discard, io.LimitReader(body, maxBytes))
	timer.Stop()
}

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
