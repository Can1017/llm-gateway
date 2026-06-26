package observability

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
)

type traceIDKey struct{}
type requestIDKey struct{}

const requestIDHeader = "X-Request-Id"

func NewTraceID() string {
	return newUUIDv4()
}

func NewRequestID() string {
	return newUUIDv4()
}

func WithTraceID(ctx context.Context, traceID string) context.Context {
	if strings.TrimSpace(traceID) == "" {
		return ctx
	}
	return context.WithValue(ctx, traceIDKey{}, strings.TrimSpace(traceID))
}

func TraceIDFromContext(ctx context.Context) (string, bool) {
	traceID, ok := ctx.Value(traceIDKey{}).(string)
	if !ok || strings.TrimSpace(traceID) == "" {
		return "", false
	}
	return traceID, true
}

func WithRequestID(ctx context.Context, requestID string) context.Context {
	if strings.TrimSpace(requestID) == "" {
		return ctx
	}
	return context.WithValue(ctx, requestIDKey{}, strings.TrimSpace(requestID))
}

func RequestIDFromContext(ctx context.Context) (string, bool) {
	requestID, ok := ctx.Value(requestIDKey{}).(string)
	if !ok || strings.TrimSpace(requestID) == "" {
		return "", false
	}
	return requestID, true
}

// BeginRequest injects trace_id and request_id into ctx for the hot path.
// request_id is taken from headerRequestID when present, otherwise a new UUID is generated.
func BeginRequest(ctx context.Context, headerRequestID string) (context.Context, string, string) {
	traceID := NewTraceID()
	requestID := strings.TrimSpace(headerRequestID)
	if requestID == "" {
		requestID = NewRequestID()
	}
	ctx = WithTraceID(ctx, traceID)
	ctx = WithRequestID(ctx, requestID)
	return ctx, traceID, requestID
}

func newUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf(
		"%08x-%04x-%04x-%04x-%012x",
		b[0:4],
		b[4:6],
		b[6:8],
		b[8:10],
		b[10:16],
	)
}
