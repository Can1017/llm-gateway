package billing

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/proxy/sse"
)

// Emitter assembles billing events and produces them asynchronously after streams end.
// Pending-reconcile audit events are routed exclusively to auditProducer so legacy billing
// consumers never deduct money for unverified/interrupted usage.
type Emitter struct {
	producer      Producer
	auditProducer Producer
	logger        *observability.Logger
	maxRetries    int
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
		producer:      producer,
		auditProducer: NewAuditLogProducer(logger),
		logger:        logger,
		maxRetries:    cfg.MaxRetries,
	}, nil
}

// NewEmitterWithProducer is for tests and custom wiring. Pending audit events default to local audit logs.
func NewEmitterWithProducer(producer Producer, logger *observability.Logger, maxRetries int) *Emitter {
	return NewEmitterWithProducers(producer, nil, logger, maxRetries)
}

// NewEmitterWithProducers configures separate producers for billable events and pending-reconcile audits.
func NewEmitterWithProducers(billingProducer Producer, auditProducer Producer, logger *observability.Logger, maxRetries int) *Emitter {
	if logger == nil {
		logger = observability.NopLogger()
	}
	if billingProducer == nil {
		billingProducer = noopProducer{}
	}
	if auditProducer == nil {
		auditProducer = NewAuditLogProducer(logger)
	}
	if maxRetries < 0 {
		maxRetries = 0
	}
	return &Emitter{
		producer:      billingProducer,
		auditProducer: auditProducer,
		logger:        logger,
		maxRetries:    maxRetries,
	}
}

// Emit schedules asynchronous delivery. It never blocks the SSE hot path.
func (e *Emitter) Emit(ctx context.Context, event Event) {
	if e == nil {
		return
	}
	eventCopy := event
	if len(event.Attempts) > 0 {
		eventCopy.Attempts = append([]sse.AttemptRecord(nil), event.Attempts...)
	}
	go e.deliver(context.Background(), eventCopy)
}

func (e *Emitter) deliver(ctx context.Context, event Event) {
	target := e.producer
	if event.BillingState == BillingStatePendingReconcile {
		target = e.auditProducer
	}
	var lastErr error
	attempts := e.maxRetries + 1
	if attempts < 1 {
		attempts = 1
	}

	for attempt := 1; attempt <= attempts; attempt++ {
		if err := target.Produce(ctx, event); err == nil {
			e.logger.Info(ctx, observability.StageBilling, "billing event produced",
				slog.String("event_id", event.EventID),
				slog.String("request_id", event.RequestID),
				slog.String("trace_id", event.TraceID),
				slog.Int64("api_key_id", event.APIKeyID),
				slog.Int64("channel_id", event.ChannelID),
				slog.String("model", event.ModelName),
				slog.String("billing_state", event.BillingState),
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

// Close flushes and closes the underlying producers.
func (e *Emitter) Close() error {
	if e == nil {
		return nil
	}
	var err error
	if e.producer != nil {
		err = e.producer.Close()
	}
	if e.auditProducer != nil && e.auditProducer != e.producer {
		if aErr := e.auditProducer.Close(); err == nil {
			err = aErr
		}
	}
	return err
}

type noopProducer struct{}

func (noopProducer) Produce(context.Context, Event) error { return nil }
func (noopProducer) Close() error                         { return nil }

// LogProducer records events in memory for tests.
type LogProducer struct {
	mu     sync.Mutex
	Events []Event
	Err    error
}

func (p *LogProducer) Produce(_ context.Context, event Event) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.Err != nil {
		return p.Err
	}
	p.Events = append(p.Events, event)
	return nil
}

func (p *LogProducer) Snapshot() []Event {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]Event, len(p.Events))
	copy(out, p.Events)
	return out
}

func (p *LogProducer) Close() error { return nil }

// NewLogFallbackProducer returns a producer that only logs JSON payloads.
func NewLogFallbackProducer(logger *observability.Logger) Producer {
	return &logFallbackProducer{logger: logger, msg: "billing event logged locally (kafka disabled)"}
}

// NewAuditLogProducer logs pending-reconcile events locally without sending them to the settlement topic.
func NewAuditLogProducer(logger *observability.Logger) Producer {
	return &logFallbackProducer{logger: logger, msg: "billing audit event logged locally (pending_reconcile isolated)"}
}

type logFallbackProducer struct {
	logger *observability.Logger
	msg    string
}

func (p *logFallbackProducer) Produce(ctx context.Context, event Event) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal billing event: %w", err)
	}
	if p.logger == nil {
		p.logger = observability.NopLogger()
	}
	p.logger.Warn(ctx, observability.StageBilling, p.msg,
		slog.String("payload", string(payload)),
	)
	return nil
}

func (p *logFallbackProducer) Close() error { return nil }
