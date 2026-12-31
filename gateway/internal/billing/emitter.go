package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/proxy/sse"
)

// Log message identifiers consumed by cmd/billing-replay, including older gateway logs.
const (
	ReplayDropped = "billing event dropped; logged for manual replay"
	ReplayFailed  = "billing event produce failed; logged for manual replay"
)

// EmitterStats exposes live counters for observability and backpressure verification.
type EmitterStats struct {
	Enqueued  int64
	Delivered int64
	Dropped   int64
	Failed    int64
	QueueLen  int64
}

// Emitter assembles billing events and delivers billable events via a bounded worker pool
// so traffic bursts or stalled Kafka brokers do not spawn unbounded goroutines or wait for
// settlement queue capacity. Pending-reconcile audit events bypass the settlement queue and
// call auditProducer synchronously (and full-queue fallback logs synchronously), so a blocked
// log sink can still block the caller. EmitterStats.Enqueued counts both queued billable
// events and directly accepted audits; QueueLen tracks only the settlement queue.
type Emitter struct {
	producer        Producer
	auditProducer   Producer
	logger          *observability.Logger
	maxRetries      int
	shutdownTimeout time.Duration

	mu             sync.RWMutex
	queue          chan Event
	closed         bool
	closeOnce      sync.Once
	closeErr       error
	shutdownCtx    context.Context
	cancelShutdown context.CancelFunc
	wg             sync.WaitGroup

	enqueued  atomic.Int64
	delivered atomic.Int64
	dropped   atomic.Int64
	failed    atomic.Int64
}

// NewEmitter wires a billing producer. When Kafka is disabled, events fall back to structured logs.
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

	emitter := NewEmitterWithOptions(
		producer,
		NewAuditLogProducer(logger),
		logger,
		cfg.MaxRetries,
		cfg.Workers,
		cfg.QueueSize,
	)
	if cfg.ShutdownTimeout > 0 {
		emitter.shutdownTimeout = cfg.ShutdownTimeout
	}
	return emitter, nil
}

// NewEmitterWithProducer is for tests and custom wiring. Pending audit events default to local audit logs.
func NewEmitterWithProducer(producer Producer, logger *observability.Logger, maxRetries int) *Emitter {
	return NewEmitterWithProducers(producer, nil, logger, maxRetries)
}

// NewEmitterWithProducers configures separate producers for billable events and pending-reconcile audits.
func NewEmitterWithProducers(billingProducer Producer, auditProducer Producer, logger *observability.Logger, maxRetries int) *Emitter {
	return NewEmitterWithOptions(billingProducer, auditProducer, logger, maxRetries, defaultWorkers, defaultQueueSize)
}

// NewEmitterWithOptions configures bounded worker count and queue capacity explicitly.
func NewEmitterWithOptions(
	billingProducer Producer,
	auditProducer Producer,
	logger *observability.Logger,
	maxRetries int,
	workers int,
	queueSize int,
) *Emitter {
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
	if workers <= 0 {
		workers = defaultWorkers
	}
	if queueSize <= 0 {
		queueSize = defaultQueueSize
	}

	shutdownCtx, cancelShutdown := context.WithCancel(context.Background())
	e := &Emitter{
		producer:        billingProducer,
		auditProducer:   auditProducer,
		logger:          logger,
		maxRetries:      maxRetries,
		shutdownTimeout: defaultShutdownTimeout,
		queue:           make(chan Event, queueSize),
		shutdownCtx:     shutdownCtx,
		cancelShutdown:  cancelShutdown,
	}
	e.wg.Add(workers)
	for i := 0; i < workers; i++ {
		go e.worker()
	}
	return e
}

func (e *Emitter) worker() {
	defer e.wg.Done()
	for event := range e.queue {
		e.deliver(e.shutdownCtx, event)
	}
}

// Stats returns a point-in-time snapshot of emitter counters.
func (e *Emitter) Stats() EmitterStats {
	if e == nil {
		return EmitterStats{}
	}
	e.mu.RLock()
	qlen := int64(len(e.queue))
	e.mu.RUnlock()
	return EmitterStats{
		Enqueued:  e.enqueued.Load(),
		Delivered: e.delivered.Load(),
		Dropped:   e.dropped.Load(),
		Failed:    e.failed.Load(),
		QueueLen:  qlen,
	}
}

// Emit routes pending_reconcile audits directly to auditProducer so Kafka stalls never
// delay local audit records, and enqueues billable events onto the bounded worker queue
// without waiting for queue capacity (full-queue fallback logs synchronously, so a blocked
// log sink can still block the caller).
func (e *Emitter) Emit(ctx context.Context, event Event) {
	if e == nil {
		return
	}
	eventCopy := event
	if len(event.Attempts) > 0 {
		eventCopy.Attempts = append([]sse.AttemptRecord(nil), event.Attempts...)
	}

	e.mu.RLock()
	if e.closed {
		e.mu.RUnlock()
		e.dropped.Add(1)
		e.logDropped(ctx, eventCopy, "billing_emitter_closed")
		return
	}
	if eventCopy.BillingState == BillingStatePendingReconcile {
		e.enqueued.Add(1)
		e.wg.Add(1)
		e.mu.RUnlock()
		defer e.wg.Done()
		e.deliver(e.shutdownCtx, eventCopy)
		return
	}
	select {
	case e.queue <- eventCopy:
		e.enqueued.Add(1)
		e.mu.RUnlock()
	default:
		e.mu.RUnlock()
		e.dropped.Add(1)
		e.logDropped(ctx, eventCopy, "billing_queue_full")
	}
}

func (e *Emitter) logDropped(ctx context.Context, event Event, reason string) {
	payload, marshalErr := json.Marshal(event)
	if marshalErr != nil {
		e.logger.Error(ctx, observability.StageBilling, "billing event dropped; marshal failed",
			slog.String("reason", reason),
			slog.String("event_id", event.EventID),
			slog.String("request_id", event.RequestID),
			slog.String("billing_state", event.BillingState),
			slog.String("marshal_error", marshalErr.Error()),
		)
		return
	}
	e.logger.Error(ctx, observability.StageBilling, ReplayDropped,
		slog.String("reason", reason),
		slog.String("event_id", event.EventID),
		slog.String("request_id", event.RequestID),
		slog.String("billing_state", event.BillingState),
		slog.String("payload", string(payload)),
	)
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
		if ctx.Err() != nil {
			lastErr = ctx.Err()
			break
		}
		if err := target.Produce(ctx, event); err == nil {
			e.delivered.Add(1)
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
			if ctx.Err() != nil {
				lastErr = ctx.Err()
				break
			}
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

	e.failed.Add(1)
	payload, marshalErr := json.Marshal(event)
	if marshalErr != nil {
		e.logger.Error(ctx, observability.StageBilling, "billing event produce failed and marshal fallback failed",
			slog.String("error", lastErr.Error()),
			slog.String("marshal_error", marshalErr.Error()),
			slog.String("event_id", event.EventID),
			slog.String("request_id", event.RequestID),
			slog.String("billing_state", event.BillingState),
		)
		return
	}

	e.logger.Error(ctx, observability.StageBilling, ReplayFailed,
		slog.String("error", lastErr.Error()),
		slog.String("event_id", event.EventID),
		slog.String("request_id", event.RequestID),
		slog.String("billing_state", event.BillingState),
		slog.String("payload", string(payload)),
	)
}

// Close stops accepting new events, waits up to shutdownTimeout for queued settlement
// events and active deliveries to finish, then cancels in-flight delivery and flushes
// remaining events to manual replay logs before closing producers synchronously.
// Note: under kafka-go v0.4.51, Writer.Close waits for a batch already past metadata
// discovery until its write timeout or broker response completes.
func (e *Emitter) Close() error {
	if e == nil {
		return nil
	}
	e.closeOnce.Do(func() {
		e.mu.Lock()
		e.closed = true
		close(e.queue)
		e.mu.Unlock()

		done := make(chan struct{})
		go func() {
			e.wg.Wait()
			close(done)
		}()

		var drainErr error
		timer := time.NewTimer(e.shutdownTimeout)
		select {
		case <-done:
			timer.Stop()
		case <-timer.C:
			remaining := int64(len(e.queue))
			drainErr = fmt.Errorf("billing emitter drain timed out after %s (remaining_queue=%d)", e.shutdownTimeout, remaining)
			e.logger.Warn(context.Background(), observability.StageBilling,
				"billing emitter drain timed out before closing producers",
				slog.Int64("remaining_queue", remaining),
				slog.Duration("shutdown_timeout", e.shutdownTimeout),
			)
			e.cancelShutdown()
			<-done
		}
		e.cancelShutdown()

		closeStart := time.Now()
		var closeErr error
		if e.producer != nil {
			closeErr = e.producer.Close()
		}
		if e.auditProducer != nil && e.auditProducer != e.producer {
			if aErr := e.auditProducer.Close(); closeErr == nil {
				closeErr = aErr
			}
		}
		closeDur := time.Since(closeStart)
		if drainErr != nil || closeErr != nil {
			e.logger.Warn(context.Background(), observability.StageBilling,
				"billing emitter producers closed",
				slog.Int64("writer_close_ms", closeDur.Milliseconds()),
				slog.Bool("drain_timed_out", drainErr != nil),
			)
		}
		e.closeErr = errors.Join(drainErr, closeErr)
	})
	return e.closeErr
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
