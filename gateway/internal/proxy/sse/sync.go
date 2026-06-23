package sse

import (
	"context"
	"errors"
	"fmt"
	"io"
)

const maxUpstreamResponseBytes = 8 << 20

func readAllWithContext(ctx context.Context, reader io.Reader, limit int64) ([]byte, error) {
	type readResult struct {
		body []byte
		err  error
	}

	resultCh := make(chan readResult, 1)
	go func() {
		body, err := io.ReadAll(io.LimitReader(reader, limit))
		resultCh <- readResult{body: body, err: err}
	}()

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case result := <-resultCh:
		return result.body, result.err
	}
}

func captureUsageFromJSONBody(body []byte, stats *attemptStats) {
	if len(body) == 0 || !containsUsageField(string(body)) {
		return
	}
	usage, ok := parseUsageFromSSEPayload(string(body))
	if !ok {
		return
	}
	stats.applyUsage(usage)
}

func wrapUpstreamUnavailable(err error) error {
	if err == nil {
		return ErrUpstreamUnavailable
	}
	return fmt.Errorf("%w: %w", ErrUpstreamUnavailable, err)
}

func isReadTimeout(err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}
