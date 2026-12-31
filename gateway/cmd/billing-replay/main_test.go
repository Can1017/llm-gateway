package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/billing"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
)

func sample() billing.Event {
	return billing.Event{EventID: "event-A", RequestID: "request-A", TraceID: "trace-A", TenantID: 5, APIKeyID: 7,
		ChannelID: 2, ModelName: "chat", BillingScope: "TENANT", BillingState: billing.BillingStateReadyForBilling,
		Timestamp: 1000, UsageStatus: "known", ResponseComplete: true, UsageDetailComplete: true,
		PromptTokens: 20, PromptCacheHitTokens: 5, CompletionTokens: 2, TotalTokens: 22}
}

func TestReplayEmitterFailureOnly(t *testing.T) {
	var buf bytes.Buffer
	failed := &billing.LogProducer{Err: errors.New("offline")}
	logger := observability.NewJSONLogger(&buf)
	emitter := billing.NewEmitterWithProducers(failed, billing.NewAuditLogProducer(logger), logger, 0)
	e := sample()
	pending := e
	pending.BillingState = billing.BillingStatePendingReconcile
	emitter.Emit(context.Background(), pending)
	emitter.Emit(context.Background(), e)
	if err := emitter.Close(); err != nil {
		t.Fatal(err)
	}
	closed := e
	closed.EventID = "event-B"
	closed.RequestID = "request-B"
	emitter.Emit(context.Background(), closed)
	target := &billing.LogProducer{}
	n, err := replay(context.Background(), &buf, target, time.Second)
	if err != nil || n != 2 || !reflect.DeepEqual(target.Snapshot(), []billing.Event{e, closed}) {
		t.Fatalf("count=%d err=%v events=%+v", n, err, target.Snapshot())
	}
}

func TestReplayRejectsCorruptOrUnsettledEvents(t *testing.T) {
	for _, mutate := range []func(*billing.Event){
		func(e *billing.Event) { e.EventID = "different" },
		func(e *billing.Event) { e.BillingState = billing.BillingStatePendingReconcile },
		func(e *billing.Event) { e.ResponseComplete = false },
		func(e *billing.Event) { e.TotalTokens = 0 },
		func(e *billing.Event) { e.PromptCacheWriteTokens = 18 },
	} {
		e := sample()
		mutate(&e)
		payload, _ := json.Marshal(e)
		row, _ := json.Marshal(map[string]string{"stage": "billing", "msg": "billing event produce failed; logged for manual replay",
			"billing_state": "ready_for_billing", "event_id": "event-A", "request_id": "request-A", "payload": string(payload)})
		target := &billing.LogProducer{}
		if _, err := replay(context.Background(), bytes.NewReader(row), target, time.Second); err == nil || len(target.Snapshot()) != 0 {
			t.Fatalf("invalid replay accepted: %+v", e)
		}
	}
	if _, err := replay(context.Background(), strings.NewReader(`{"stage":"billing","payload":`), nil, time.Second); err == nil {
		t.Fatal("truncated log accepted")
	}
}

func TestReplayCannotTurnMissingUsageIntoZero(t *testing.T) {
	e := sample()
	e.PromptTokens, e.PromptCacheHitTokens, e.CompletionTokens, e.TotalTokens = 0, 0, 0, 0
	raw, _ := json.Marshal(e)
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"", "promptTokens", "completionTokens", "totalTokens", "promptCacheHitTokens"} {
		if field != "" {
			fields[field] = nil
		}
		body, _ := json.Marshal(fields)
		row, _ := json.Marshal(logRow{Stage: "billing", Message: billing.ReplayFailed, State: e.BillingState, EventID: e.EventID, RequestID: e.RequestID, Payload: string(body)})
		n, err := replay(context.Background(), bytes.NewReader(row), nil, time.Second)
		if field == "" && (err != nil || n != 1) {
			t.Fatalf("explicit zero rejected: %v", err)
		}
		if field != "" && (err == nil || n != 0) {
			t.Errorf("accepted null %s", field)
		}
		if field != "" {
			fields[field] = 0
		}
	}
}
