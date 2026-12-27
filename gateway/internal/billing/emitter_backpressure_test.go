package billing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
)

type slowProducer struct {
	delay time.Duration
	count atomic.Int64
}

func (p *slowProducer) Produce(_ context.Context, _ Event) error {
	time.Sleep(p.delay)
	p.count.Add(1)
	return nil
}

func (p *slowProducer) Close() error { return nil }

func TestEmitterBackpressureBoundsGoroutinesAndDrainsOnClose(t *testing.T) {
	runtime.GC()
	baseGoroutines := runtime.NumGoroutine()

	prod := &slowProducer{delay: 50 * time.Millisecond}
	emitter := NewEmitterWithOptions(prod, prod, observability.NopLogger(), 0, 2, 16)

	start := time.Now()
	const total = 200
	for i := 0; i < total; i++ {
		emitter.Emit(context.Background(), Event{
			EventID:      "evt-bp",
			RequestID:    "req-bp",
			BillingState: BillingStateReadyForBilling,
		})
	}
	emitElapsed := time.Since(start)
	if emitElapsed > 50*time.Millisecond {
		t.Fatalf("Emit loop blocked hot path: elapsed=%s", emitElapsed)
	}

	peakDelta := runtime.NumGoroutine() - baseGoroutines
	if peakDelta > 10 {
		t.Fatalf("expected bounded worker goroutines (<=10 delta), got delta=%d", peakDelta)
	}

	// Emitting concurrently or right after Close must not panic.
	if err := emitter.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	emitter.Emit(context.Background(), Event{EventID: "after-close"})

	stats := emitter.Stats()
	if stats.Dropped == 0 {
		t.Fatalf("expected drops under stalled producer & small queue, stats=%+v", stats)
	}
	if stats.Enqueued+stats.Dropped != total+1 {
		t.Fatalf("expected enqueued+dropped == %d, got stats=%+v", total+1, stats)
	}
	if stats.Delivered != stats.Enqueued {
		t.Fatalf("expected Close to drain all enqueued events: delivered=%d enqueued=%d",
			stats.Delivered, stats.Enqueued)
	}
	if got := prod.count.Load(); got != stats.Enqueued {
		t.Fatalf("producer count=%d != enqueued=%d", got, stats.Enqueued)
	}
}

type blockingCancelProducer struct {
	started     chan struct{}
	startOnce   sync.Once
	closed      atomic.Bool
	afterClosed atomic.Int32
}

func (p *blockingCancelProducer) Produce(ctx context.Context, _ Event) error {
	if p.closed.Load() {
		p.afterClosed.Add(1)
		return fmt.Errorf("producer closed")
	}
	p.startOnce.Do(func() { close(p.started) })
	<-ctx.Done()
	return ctx.Err()
}

func (p *blockingCancelProducer) Close() error {
	p.closed.Store(true)
	return nil
}

func TestEmitterCloseTimeoutCancelsInFlightAndFlushesQueueToReplayLog(t *testing.T) {
	var logBuf bytes.Buffer
	var logMu sync.Mutex
	logger := observability.NewJSONLogger(syncWriter{mu: &logMu, buf: &logBuf})

	prod := &blockingCancelProducer{started: make(chan struct{})}
	emitter := NewEmitterWithOptions(prod, prod, logger, 3, 1, 8)
	emitter.shutdownTimeout = 40 * time.Millisecond

	expected := make(map[string]bool, 9)
	expected["evt-running"] = false
	emitter.Emit(context.Background(), Event{
		EventID:      "evt-running",
		RequestID:    "req-running",
		BillingState: BillingStateReadyForBilling,
		TotalTokens:  12,
	})
	<-prod.started

	for i := 0; i < 8; i++ {
		id := fmt.Sprintf("evt-q-%d", i)
		expected[id] = false
		emitter.Emit(context.Background(), Event{
			EventID:      id,
			RequestID:    fmt.Sprintf("req-q-%d", i),
			BillingState: BillingStateReadyForBilling,
			TotalTokens:  10 + i,
		})
	}

	start := time.Now()
	err := emitter.Close()
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("expected drain timeout error from Close()")
	}
	if elapsed > 300*time.Millisecond {
		t.Fatalf("Close() took too long after shutdownTimeout=40ms: %v", elapsed)
	}
	if prod.afterClosed.Load() != 0 {
		t.Fatalf("expected 0 Produce calls after Close(), got %d", prod.afterClosed.Load())
	}

	stats := emitter.Stats()
	if stats.Enqueued != 9 || stats.Failed != 9 || stats.Delivered != 0 || stats.QueueLen != 0 {
		t.Fatalf("unexpected stats after timeout close: %+v", stats)
	}

	logMu.Lock()
	lines := strings.Split(strings.TrimSpace(logBuf.String()), "\n")
	logMu.Unlock()
	for _, line := range lines {
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var entry map[string]any
		if json.Unmarshal([]byte(line), &entry) != nil {
			continue
		}
		rawPayload, ok := entry["payload"].(string)
		if !ok {
			continue
		}
		var ev Event
		if json.Unmarshal([]byte(rawPayload), &ev) == nil {
			if _, tracked := expected[ev.EventID]; tracked {
				expected[ev.EventID] = true
			}
		}
	}
	for id, seen := range expected {
		if !seen {
			t.Fatalf("missing replay log payload for event %s", id)
		}
	}
}

type syncWriter struct {
	mu  *sync.Mutex
	buf *bytes.Buffer
}

func (w syncWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

func TestEmitterAuditBypassesStalledSettlementWorkers(t *testing.T) {
	settlement := &blockingCancelProducer{started: make(chan struct{})}
	auditCh := make(chan Event, 4)
	auditSink := &channelProducer{ch: auditCh}

	emitter := NewEmitterWithOptions(settlement, auditSink, observability.NopLogger(), 0, 4, 16)
	emitter.shutdownTimeout = 50 * time.Millisecond

	for _, id := range []string{"s1", "s2", "s3", "s4"} {
		emitter.Emit(context.Background(), Event{
			EventID:      id,
			BillingState: BillingStateReadyForBilling,
		})
	}
	<-settlement.started

	start := time.Now()
	emitter.Emit(context.Background(), Event{
		EventID:      "audit-urgent",
		BillingState: BillingStatePendingReconcile,
	})
	select {
	case ev := <-auditCh:
		if ev.EventID != "audit-urgent" {
			t.Fatalf("unexpected event on audit sink: %+v", ev)
		}
		if elapsed := time.Since(start); elapsed > 50*time.Millisecond {
			t.Fatalf("audit delayed too long behind stalled settlement workers: %v", elapsed)
		}
	case <-time.After(150 * time.Millisecond):
		t.Fatal("pending_reconcile audit blocked behind stalled settlement workers")
	}

	_ = emitter.Close()
	stats := emitter.Stats()
	if stats.Enqueued != 5 || stats.Delivered != 1 || stats.Failed != 4 || stats.QueueLen != 0 {
		t.Fatalf("unexpected stats after close: %+v", stats)
	}
}

type channelProducer struct {
	ch chan Event
}

func (p *channelProducer) Produce(_ context.Context, ev Event) error {
	p.ch <- ev
	return nil
}

func (p *channelProducer) Close() error { return nil }
