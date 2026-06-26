package observability

import (
	"context"
	"testing"
)

func TestBeginRequestGeneratesTraceAndRequestIDs(t *testing.T) {
	ctx := context.Background()
	ctx, traceID, requestID := BeginRequest(ctx, "")

	gotTrace, ok := TraceIDFromContext(ctx)
	if !ok || gotTrace != traceID || len(traceID) != 36 {
		t.Fatalf("trace_id = %q ok=%t", gotTrace, ok)
	}

	gotRequest, ok := RequestIDFromContext(ctx)
	if !ok || gotRequest != requestID || len(requestID) != 36 {
		t.Fatalf("request_id = %q ok=%t", gotRequest, ok)
	}
}

func TestBeginRequestUsesHeaderRequestID(t *testing.T) {
	ctx, traceID, requestID := BeginRequest(context.Background(), "client-req-123")
	if traceID == "" {
		t.Fatal("expected generated trace_id")
	}
	if requestID != "client-req-123" {
		t.Fatalf("request_id = %q, want client-req-123", requestID)
	}
	gotRequest, ok := RequestIDFromContext(ctx)
	if !ok || gotRequest != "client-req-123" {
		t.Fatalf("context request_id = %q", gotRequest)
	}
}

func TestNewTraceIDIsUUIDv4Shape(t *testing.T) {
	traceID := NewTraceID()
	if len(traceID) != 36 || traceID[14] != '4' {
		t.Fatalf("trace_id = %q", traceID)
	}
}
