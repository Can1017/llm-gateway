package router

import (
	"context"
	"testing"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/circuitbreaker"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
)

func TestCapabilitySkipFuncDoesNotAlterRingSelection(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 1, ChannelID: 1, ModelType: config.ModelTypeCapability, Weight: 15, Status: config.StatusEnabled},
		{ID: 2, ChannelID: 2, ModelType: config.ModelTypeCapability, Weight: 10, Status: config.StatusEnabled},
	}
	loader := fakeConfigLoader{values: map[string]string{
		config.ModelMappingsRedisKey("text-budget"): mustJSON(t, mappings),
		config.ChannelRedisKey(1): mustJSON(t, config.ChannelConfigSnapshot{
			ID: 1, BaseURL: "https://c1.example", Status: config.StatusEnabled,
			APIKeys: []config.ChannelApiKeySnapshot{{ID: 1, UpstreamKey: "sk-1", Status: config.StatusEnabled}},
		}),
		config.ChannelRedisKey(2): mustJSON(t, config.ChannelConfigSnapshot{
			ID: 2, BaseURL: "https://c2.example", Status: config.StatusEnabled,
			APIKeys: []config.ChannelApiKeySnapshot{{ID: 2, UpstreamKey: "sk-2", Status: config.StatusEnabled}},
		}),
	}}
	circuits := circuitbreaker.NewRegistry()
	r := New(loader, circuits)

	_, _, err := r.Route(context.Background(), Request{
		GatewayModelName: "text-budget",
		HashKey:          "warmup",
	})
	if err != nil {
		t.Fatalf("warmup route: %v", err)
	}

	skip := r.capabilitySkipFunc(Request{})
	for i := 0; i < 200; i++ {
		hashKey := ExtractHashKey(httpNewRequestForTest(i), []byte(`{"messages":[{"role":"user","content":"hi"}]}`), 1)
		fromGet, ok := r.Cache().LookupRingGet("text-budget", hashKey)
		if !ok {
			t.Fatal("lookup failed")
		}
		ring := r.Cache().getHashRingForTest("text-budget")
		if ring == nil {
			t.Fatal("missing cached ring")
		}
		fromIndex, _, ok := ring.GetWithIndex(hashKey, skip)
		if !ok {
			t.Fatal("GetWithIndex failed")
		}
		if fromGet != fromIndex {
			t.Fatalf("hash %s: Get=%d GetWithIndex=%d open1=%v open2=%v",
				hashKey[:8], fromGet, fromIndex, circuits.IsOpen(1), circuits.IsOpen(2))
		}
	}
}
