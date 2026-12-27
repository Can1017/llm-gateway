package sse

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
)

const maxUpstreamResponseBytes = 8 << 20

type onceCloseReadCloser struct {
	io.ReadCloser
	once sync.Once
	err  error
}

func (b *onceCloseReadCloser) Close() error {
	b.once.Do(func() {
		b.err = b.ReadCloser.Close()
	})
	return b.err
}

func wrapOnceClose(body io.ReadCloser) io.ReadCloser {
	if body == nil {
		return nil
	}
	if oc, ok := body.(*onceCloseReadCloser); ok {
		return oc
	}
	return &onceCloseReadCloser{ReadCloser: body}
}

func readAllWithContext(ctx context.Context, body io.ReadCloser, limit int64) ([]byte, error) {
	body = wrapOnceClose(body)
	stop := context.AfterFunc(ctx, func() {
		_ = body.Close()
	})
	defer stop()

	readLimit := limit
	if limit > 0 {
		readLimit = limit + 1
	}
	data, err := io.ReadAll(io.LimitReader(body, readLimit))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if limit > 0 && int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: limit=%d", ErrUpstreamResponseTooLarge, limit)
	}
	return data, nil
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
