package perftest

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

func TestRouterDistributionSpread(t *testing.T) {
	ring := router.BuildHashRingFromMappings([]config.ModelMappingSnapshot{
		{ChannelID: 1, Weight: 15, ModelType: config.ModelTypeCapability, Status: config.StatusEnabled},
		{ChannelID: 2, Weight: 10, ModelType: config.ModelTypeCapability, Status: config.StatusEnabled},
	})
	ringHits := map[int64]int{}
	for i := 0; i < 200; i++ {
		req, _ := http.NewRequest(http.MethodPost, "/", nil)
		req.Header.Set("X-Agent-Id", "dist-agent")
		req.Header.Set("X-Session-Id", fmt.Sprintf("session-%d", i))
		hashKey := extractHashKey(req, defaultStreamBody(testCapabilityName))
		ch, ok := ring.Get(hashKey)
		if !ok {
			t.Fatal("ring.Get false")
		}
		ringHits[ch]++
	}
	t.Logf("direct ring hits: %v len=%d", ringHits, ring.Len())
	if ringHits[2] == 0 {
		t.Fatal("direct ring never selected channel 2")
	}

	var channel2HashKey string
	for i := 0; i < 500; i++ {
		req, _ := http.NewRequest(http.MethodPost, "/", nil)
		req.Header.Set("X-Agent-Id", "dist-agent")
		req.Header.Set("X-Session-Id", fmt.Sprintf("probe-%d", i))
		hashKey := extractHashKey(req, defaultStreamBody(testCapabilityName))
		if ch, ok := ring.Get(hashKey); ok && ch == 2 {
			channel2HashKey = hashKey
			break
		}
	}
	if channel2HashKey == "" {
		t.Fatal("could not find hash key for channel 2")
	}

	mocks := []*MockUpstream{NewMockUpstream(MockBehaviorOK), NewMockUpstream(MockBehaviorOK)}
	bed := NewBed(t, mocks, WithChannelWeights(15, 10))

	mappings, err := bed.loadMappings()
	if err != nil {
		t.Fatalf("loadMappings: %v", err)
	}
	t.Logf("bed mappings: %+v", mappings)
	t.Logf("circuit ch1 open=%v ch2 open=%v", bed.Circuits.IsOpen(1), bed.Circuits.IsOpen(2))

	_, route, err := bed.ChannelRouter.Route(context.Background(), router.Request{
		GatewayModelName: testCapabilityName,
		HashKey:          channel2HashKey,
	})
	if err != nil {
		t.Fatalf("single route: %v", err)
	}
	t.Logf("channel2 hash key routed to channel %d", route.ChannelID)
	if route.ChannelID != 2 {
		t.Fatalf("expected channel 2 for known hash key, got %d", route.ChannelID)
	}

	hits := map[int64]int{}
	for i := 0; i < 200; i++ {
		req, _ := http.NewRequest(http.MethodPost, "/", nil)
		req.Header.Set("X-Agent-Id", "dist-agent")
		req.Header.Set("X-Session-Id", fmt.Sprintf("session-%d", i))
		hashKey := extractHashKey(req, defaultStreamBody(testCapabilityName))
		_, route, err := bed.ChannelRouter.Route(context.Background(), router.Request{
			GatewayModelName: testCapabilityName,
			HashKey:          hashKey,
		})
		if err != nil {
			t.Fatalf("route: %v", err)
		}
		hits[route.ChannelID]++
	}
	t.Logf("router hits: %v", hits)
	if hits[2] == 0 {
		t.Fatal("channel 2 never selected by router")
	}
}
