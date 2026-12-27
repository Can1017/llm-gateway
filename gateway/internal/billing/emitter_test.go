package billing

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/proxy/sse"
)

func TestNewEventCarriesTraceAndRequestIDs(t *testing.T) {
	ctx, traceID, requestID := observability.BeginRequest(context.Background(), "client-req-1")
	apiKey := auth.ApiKeyContext{
		ApiKeyId:     10,
		TenantId:     20,
		BillingScope: "TENANT",
	}
	stats := &sse.Stats{
		ChannelID:              3,
		TotalTokens:            100,
		PromptCacheHitTokens:   10,
		PromptCacheMissTokens:  20,
		PromptCacheWriteTokens: 5,
		Failover:               true,
	}

	event := NewEvent(ctx, apiKey, "deepseek-flash", true, "deepseek", stats)
	if event.TraceID != traceID {
		t.Fatalf("TraceID = %q, want %q", event.TraceID, traceID)
	}
	if event.RequestID != "client-req-1" || requestID != "client-req-1" {
		t.Fatalf("RequestID = %q", event.RequestID)
	}
	if event.APIKeyID != 10 || event.ChannelID != 3 || event.TotalTokens != 100 {
		t.Fatalf("event = %+v", event)
	}
	if event.ModelName != "deepseek-flash" {
		t.Fatalf("ModelName = %q", event.ModelName)
	}
	if event.Streaming != true || event.UpstreamProvider != "deepseek" {
		t.Fatalf("audit fields = streaming:%v provider:%q", event.Streaming, event.UpstreamProvider)
	}

	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if decoded["eventId"] == "" || decoded["modelName"] != "deepseek-flash" {
		t.Fatalf("payload = %s", payload)
	}
}

func TestEmitterProducesAsync(t *testing.T) {
	producer := &LogProducer{}
	emitter := NewEmitterWithProducer(producer, observability.NopLogger(), 0)

	event := Event{
		EventID:   "evt-1",
		RequestID: "req-1",
		TraceID:   "trace-1",
		APIKeyID:  1,
		ModelName: "text-budget",
	}
	emitter.Emit(context.Background(), event)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		events := producer.Snapshot()
		if len(events) == 1 {
			if events[0].EventID != "evt-1" {
				t.Fatalf("event = %+v", events[0])
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out waiting for async billing produce")
}

func TestEmitterRetriesAndLogsFallback(t *testing.T) {
	producer := &LogProducer{Err: errors.New("kafka down")}
	emitter := NewEmitterWithProducer(producer, observability.NopLogger(), 2)

	event := Event{
		EventID:   "evt-2",
		RequestID: "req-2",
		ModelName: "text-budget",
	}
	emitter.deliver(context.Background(), event)

	if len(producer.Events) != 0 {
		t.Fatalf("expected produce failures, got events=%+v", producer.Events)
	}
}

func TestLoadConfigFromEnvDefaults(t *testing.T) {
	t.Setenv("KAFKA_BILLING_ENABLED", "")
	t.Setenv("KAFKA_BOOTSTRAP_SERVERS", "")
	t.Setenv("KAFKA_BILLING_TOPIC", "")

	cfg := LoadConfigFromEnv()
	if !cfg.Enabled {
		t.Fatalf("Enabled = false, want true")
	}
	if cfg.Topic != defaultTopic {
		t.Fatalf("Topic = %q", cfg.Topic)
	}
	if len(cfg.BootstrapServers) != 1 || cfg.BootstrapServers[0] != defaultBootstrapServers {
		t.Fatalf("BootstrapServers = %#v", cfg.BootstrapServers)
	}
}

func TestLogFallbackProducer(t *testing.T) {
	producer := NewLogFallbackProducer(observability.NopLogger())
	err := producer.Produce(context.Background(), Event{
		EventID:   "evt-3",
		RequestID: "req-3",
		ModelName: "text-budget",
	})
	if err != nil {
		t.Fatalf("Produce: %v", err)
	}
}

func TestEmitterIsolatesPendingReconcileFromBillingProducer(t *testing.T) {
	billingProd := &LogProducer{}
	auditProd := &LogProducer{}
	emitter := NewEmitterWithProducers(billingProd, auditProd, observability.NopLogger(), 0)

	emitter.deliver(context.Background(), Event{EventID: "e-ready", BillingState: BillingStateReadyForBilling})
	emitter.deliver(context.Background(), Event{EventID: "e-pending", BillingState: BillingStatePendingReconcile})

	if len(billingProd.Events) != 1 || billingProd.Events[0].EventID != "e-ready" {
		t.Fatalf("billingProd got unexpected events: %+v", billingProd.Events)
	}
	if len(auditProd.Events) != 1 || auditProd.Events[0].EventID != "e-pending" {
		t.Fatalf("auditProd got unexpected events: %+v", auditProd.Events)
	}
}

func TestTotalOnlyUsageRoutesToAuditProducer(t *testing.T) {
	ctx, _, _ := observability.BeginRequest(context.Background(), "req-total-only")
	apiKey := auth.ApiKeyContext{ApiKeyId: 1, TenantId: 304, BillingScope: "TENANT"}
	ev := NewEvent(ctx, apiKey, "only-total", true, "mock", &sse.Stats{
		ChannelID:           2,
		TotalTokens:         25,
		UsageStatus:         sse.UsageStatusKnown,
		UsageReason:         sse.UsageReasonProviderReported,
		UsageDetailComplete: false,
		ResponseComplete:    true,
		Committed:           true,
	})
	if ev.BillingState != BillingStatePendingReconcile {
		t.Fatalf("BillingState = %q, want %q", ev.BillingState, BillingStatePendingReconcile)
	}
	if ev.UsageReason != "usage_detail_incomplete" {
		t.Fatalf("UsageReason = %q, want usage_detail_incomplete", ev.UsageReason)
	}

	billingProd := &LogProducer{}
	auditProd := &LogProducer{}
	emitter := NewEmitterWithProducers(billingProd, auditProd, observability.NopLogger(), 0)
	emitter.deliver(ctx, ev)
	if len(billingProd.Events) != 0 {
		t.Fatalf("expected total-only event excluded from billingProd, got %+v", billingProd.Events)
	}
	if len(auditProd.Events) != 1 || auditProd.Events[0].EventID != ev.EventID {
		t.Fatalf("expected total-only event in auditProd, got %+v", auditProd.Events)
	}
}
