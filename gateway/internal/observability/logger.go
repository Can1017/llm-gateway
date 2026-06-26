package observability

import (
	"context"
	"io"
	"log/slog"
	"os"
)

type Logger struct {
	base *slog.Logger
}

func NewJSONLogger(w io.Writer) *Logger {
	if w == nil {
		w = os.Stdout
	}
	handler := slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})
	return &Logger{base: slog.New(handler)}
}

func NopLogger() *Logger {
	return &Logger{base: slog.New(slog.DiscardHandler)}
}

func (l *Logger) Log(ctx context.Context, level slog.Level, stage, msg string, attrs ...slog.Attr) {
	if l == nil || l.base == nil {
		return
	}
	l.base.Log(ctx, level, msg, l.buildAttrs(ctx, stage, attrs)...)
}

func (l *Logger) Info(ctx context.Context, stage, msg string, attrs ...slog.Attr) {
	l.Log(ctx, slog.LevelInfo, stage, msg, attrs...)
}

func (l *Logger) Warn(ctx context.Context, stage, msg string, attrs ...slog.Attr) {
	l.Log(ctx, slog.LevelWarn, stage, msg, attrs...)
}

func (l *Logger) Error(ctx context.Context, stage, msg string, attrs ...slog.Attr) {
	l.Log(ctx, slog.LevelError, stage, msg, attrs...)
}

func (l *Logger) buildAttrs(ctx context.Context, stage string, attrs []slog.Attr) []any {
	out := make([]any, 0, len(attrs)+3)
	if traceID, ok := TraceIDFromContext(ctx); ok {
		out = append(out, slog.String("trace_id", traceID))
	}
	if requestID, ok := RequestIDFromContext(ctx); ok {
		out = append(out, slog.String("request_id", requestID))
	}
	if stage != "" {
		out = append(out, slog.String("stage", stage))
	}
	for _, attr := range attrs {
		out = append(out, attr)
	}
	return out
}
