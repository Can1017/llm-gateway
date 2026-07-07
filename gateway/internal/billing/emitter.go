package billing

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
)

// Emitter assembles billing events and produces them asynchronously after streams end.
type Emitter struct {
	producer   Producer
	logger     *observability.Logger
	maxRetries int
}

// NewEmitter wires a billing producer. When Kafka is disabled or unavailable, events fall back to structured logs.
func NewEmitter(cfg Config, logger *observability.Logger) (*Emitter, error) {
	if logger == nil {
		logger = observability.NopLogger()
	}

	var producer Producer
	switch {
	case !cfg.Enabled:
		producer = NewLogFallbackProducer(logger)
	default:
		kafkaProducer, err := NewKafkaProducer(cfg)
		if err != nil {
			return nil, err
		}
		producer = kafkaProducer
	}

	return &Emitter{
		producer:   producer,
		logger:     logger,
		maxRetries: cfg.MaxRetries,
	}, nil
}

// NewEmitterWithProducer is for tests and custom wiring.
func NewEmitterWithProducer(producer Producer, logger *observability.Logger, maxRetries int) *Emitter {
	if logger == nil {
		logger = observability.NopLogger()
	}
	if producer == nil {
		producer = noopProducer{}
	}
	if maxRetries < 0 {
		maxRetries = 0
	}
	return &Emitter{
		producer:   producer,
		logger:     logger,
		maxRetries: maxRetries,
	}
}

// Emit schedules asynchronous delivery. It never blocks the SSE hot path.
func (e *Emitter) Emit(ctx context.Context, event Event) {
	if e == nil {
		return
	}
	eventCopy := event
	go e.deliver(context.Background(), eventCopy)
}

func (e *Emitter) deliver(ctx context.Context, event Event) {
	var lastErr error
	attempts := e.maxRetries + 1
	if attempts < 1 {
		attempts = 1
	}

	for attempt := 1; attempt <= attempts; attempt++ {
		if err := e.producer.Produce(ctx, event); err == nil {
			e.logger.Info(ctx, observability.StageBilling, "billing event produced",
				slog.String("event_id", event.EventID),
				slog.String("request_id", event.RequestID),
				slog.String("trace_id", event.TraceID),
				slog.Int64("api_key_id", event.APIKeyID),
				slog.Int64("channel_id", event.ChannelID),
				slog.String("model", event.ModelName),
				slog.Int("total_tokens", event.TotalTokens),
			)
			return
		} else {
			lastErr = err
		}

		if attempt < attempts {
			backoff := time.Duration(attempt) * 200 * time.Millisecond
			select {
			case <-ctx.Done():
				lastErr = ctx.Err()
				attempt = attempts
			case <-time.After(backoff):
			}
		}
	}

	payload, marshalErr := json.Marshal(event)
	if marshalErr != nil {
		e.logger.Error(ctx, observability.StageBilling, "billing event produce failed and marshal fallback failed",
			slog.String("error", lastErr.Error()),
			slog.String("marshal_error", marshalErr.Error()),
			slog.String("event_id", event.EventID),
			slog.String("request_id", event.RequestID),
		)
		return
	}

	e.logger.Error(ctx, observability.StageBilling, "billing event produce failed; logged for manual replay",
		slog.String("error", lastErr.Error()),
		slog.String("event_id", event.EventID),
		slog.String("request_id", event.RequestID),
		slog.String("payload", string(payload)),
	)
}

// Close flushes and closes the underlying producer.
func (e *Emitter) Close() error {
	if e == nil || e.producer == nil {
		return nil
	}
	return e.producer.Close()
}

type noopProducer struct{}

func (noopProducer) Produce(context.Context, Event) error { return nil }
func (noopProducer) Close() error                         { return nil }

// LogProducer records events in memory for tests.
type LogProducer struct {
	Events []Event
	Err    error
}

func (p *LogProducer) Produce(_ context.Context, event Event) error {
	if p.Err != nil {
		return p.Err
	}
	p.Events = append(p.Events, event)
	return nil
}

func (p *LogProducer) Close() error { return nil }

// NewLogFallbackProducer returns a producer that only logs JSON payloads.
func NewLogFallbackProducer(logger *observability.Logger) Producer {
	return &logFallbackProducer{logger: logger}
}

type logFallbackProducer struct {
	logger *observability.Logger
}

func (p *logFallbackProducer) Produce(ctx context.Context, event Event) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal billing event: %w", err)
	}
	if p.logger == nil {
		p.logger = observability.NopLogger()
	}
	p.logger.Warn(ctx, observability.StageBilling, "billing event logged locally (kafka disabled)",
		slog.String("payload", string(payload)),
	)
	return nil
}

func (p *logFallbackProducer) Close() error { return nil }
