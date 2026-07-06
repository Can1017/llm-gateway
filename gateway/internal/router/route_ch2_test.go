package router

import (
	"context"
	"testing"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/circuitbreaker"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
)

func TestRouteCapabilityBuildRouteChannel2Only(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 1, ChannelID: 1, ModelType: config.ModelTypeCapability, UpstreamModelName: "m1", Weight: 15, Status: config.StatusEnabled},
		{ID: 2, ChannelID: 2, ModelType: config.ModelTypeCapability, UpstreamModelName: "m2", Weight: 10, Status: config.StatusEnabled},
	}
	channel1 := config.ChannelConfigSnapshot{
		ID: 1, BaseURL: "https://c1.example", Status: config.StatusEnabled,
		APIKeys: []config.ChannelApiKeySnapshot{{ID: 1, UpstreamKey: "sk-1", Status: config.StatusEnabled}},
	}
	channel2 := config.ChannelConfigSnapshot{
		ID: 2, BaseURL: "https://c2.example", Status: config.StatusEnabled,
		APIKeys: []config.ChannelApiKeySnapshot{{ID: 2, UpstreamKey: "sk-2", Status: config.StatusEnabled}},
	}
	loader := fakeConfigLoader{values: map[string]string{
		config.ModelMappingsRedisKey("text-budget"): mustJSON(t, mappings),
		config.ChannelRedisKey(1):                   mustJSON(t, channel1),
		config.ChannelRedisKey(2):                   mustJSON(t, channel2),
	}}
	r := New(loader, circuitbreaker.NewRegistry())

	direct := BuildHashRingFromMappings(mappings)
	var channel2HashKey string
	for i := 0; i < 500; i++ {
		req := httpNewRequestForTest(i)
		hashKey := ExtractHashKey(req, []byte(`{"messages":[{"role":"user","content":"hi"}]}`), 1)
		if ch, ok := direct.Get(hashKey); ok && ch == 2 {
			channel2HashKey = hashKey
			break
		}
	}

	_, route, err := r.Route(context.Background(), Request{
		GatewayModelName:  "text-budget",
		HashKey:           channel2HashKey,
		ExcludeChannelIDs: []int64{1},
	})
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if route.ChannelID != 2 {
		t.Fatalf("got channel %d, want 2", route.ChannelID)
	}
}
