package billing

import (
	"context"
	"testing"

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
		ChannelID:   3,
		TotalTokens: 100,
		Failover:    true,
	}

	event := NewEvent(ctx, apiKey, "deepseek-flash", stats)
	if event.TraceID != traceID {
		t.Fatalf("TraceID = %q, want %q", event.TraceID, traceID)
	}
	if event.RequestID != "client-req-1" || requestID != "client-req-1" {
		t.Fatalf("RequestID = %q", event.RequestID)
	}
	if event.APIKeyID != 10 || event.ChannelID != 3 || event.TotalTokens != 100 {
		t.Fatalf("event = %+v", event)
	}
	if event.CostUnits != 0 {
		t.Fatalf("CostUnits = %d, want 0", event.CostUnits)
	}
}
