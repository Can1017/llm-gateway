package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

func TestLoggerEmitsJSONWithTraceFields(t *testing.T) {
	var buf bytes.Buffer
	logger := NewJSONLogger(&buf)
	ctx, traceID, requestID := BeginRequest(context.Background(), "")

	logger.Info(ctx, StageAuth, "authenticated", slog.Int64("api_key_id", 42))

	var payload map[string]any
	if err := json.Unmarshal(buf.Bytes(), &payload); err != nil {
		t.Fatalf("json.Unmarshal: %v body=%q", err, buf.String())
	}
	if payload["trace_id"] != traceID {
		t.Fatalf("trace_id = %v", payload["trace_id"])
	}
	if payload["request_id"] != requestID {
		t.Fatalf("request_id = %v", payload["request_id"])
	}
	if payload["stage"] != StageAuth {
		t.Fatalf("stage = %v", payload["stage"])
	}
	if !strings.Contains(buf.String(), `"api_key_id":42`) {
		t.Fatalf("body = %q", buf.String())
	}
}
