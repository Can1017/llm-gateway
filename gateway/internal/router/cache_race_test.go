package router

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
)

type staticCacheLoader struct{}

func (staticCacheLoader) Get(_ context.Context, key string) (string, error) {
	if strings.HasPrefix(key, "config:model_mappings:") {
		return `[{"id":1,"gateway_model_name":"chat","model_type":"CAPABILITY","channel_id":1,"upstream_model_name":"m1","weight":10,"status":1}]`, nil
	}
	return `{"id":1,"name":"ch1","provider":"openai","base_url":"https://example.invalid","weight":10,"status":1,"api_keys":[]}`, nil
}

func TestLocalCacheConcurrentInvalidateAllAndClear(t *testing.T) {
	cache := NewLocalCache()
	loader := staticCacheLoader{}
	sampleMappings := []config.ModelMappingSnapshot{
		{ID: 1, GatewayModelName: "chat", ModelType: config.ModelTypeCapability, ChannelID: 1, UpstreamModelName: "m1", Weight: 10, Status: config.StatusEnabled},
	}

	var wg sync.WaitGroup
	const workers = 16
	const iters = 200
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func(id int) {
			defer wg.Done()
			ctx := context.Background()
			for i := 0; i < iters; i++ {
				switch (id + i) % 6 {
				case 0:
					_, _ = cache.GetModelMappings(ctx, loader, "chat")
				case 1:
					_ = cache.GetHashRing("chat", sampleMappings)
				case 2:
					_, _ = cache.GetChannel(ctx, loader, 1)
				case 3:
					cache.InvalidateAllModelMappings()
				case 4:
					cache.InvalidateChannel(1)
				case 5:
					cache.Clear()
				}
			}
		}(w)
	}
	wg.Wait()
}

type snapshotLoader func() string

func (f snapshotLoader) Get(context.Context, string) (string, error) { return f(), nil }

func TestInvalidationDuringLoadDoesNotRepopulateOldSnapshot(t *testing.T) {
	ctx := context.Background()
	cache := NewLocalCache()
	_, err := cache.GetModelMappings(ctx, snapshotLoader(func() string {
		cache.InvalidateAllModelMappings()
		return `[{"channel_id":1}]`
	}), "chat")
	if err != nil {
		t.Fatal(err)
	}
	mappings, err := cache.GetModelMappings(ctx, snapshotLoader(func() string {
		return `[{"channel_id":2}]`
	}), "chat")
	if err != nil || len(mappings) != 1 || mappings[0].ChannelID != 2 {
		t.Errorf("old mapping survived invalidation: %+v, %v", mappings, err)
	}

	_, err = cache.GetChannel(ctx, snapshotLoader(func() string {
		cache.InvalidateChannel(1)
		return `{"id":1,"name":"old"}`
	}), 1)
	if err != nil {
		t.Fatal(err)
	}
	channel, err := cache.GetChannel(ctx, snapshotLoader(func() string {
		return `{"id":1,"name":"new"}`
	}), 1)
	if err != nil || channel == nil || channel.Name != "new" {
		t.Errorf("old channel survived invalidation: %+v, %v", channel, err)
	}
}

func TestCapabilityRingFollowsEligiblePool(t *testing.T) {
	a, b := int64(1), int64(2)
	mappings := []config.ModelMappingSnapshot{
		{TenantID: &a, ChannelID: 1, ModelType: config.ModelTypeCapability, Weight: 10, Status: 1},
		{TenantID: &b, ChannelID: 2, ModelType: config.ModelTypeCapability, Weight: 10, Status: 1},
		{TenantID: &a, ChannelID: 3, ModelType: config.ModelTypeCapability, Weight: 10, Status: 1, CanaryPercent: 1},
	}
	values := map[string]string{config.ModelMappingsRedisKey("chat"): mustJSON(t, mappings)}
	for _, m := range mappings {
		values[config.ChannelRedisKey(m.ChannelID)] = mustJSON(t, config.ChannelConfigSnapshot{
			ID: m.ChannelID, Status: 1, APIKeys: []config.ChannelApiKeySnapshot{{Status: 1, UpstreamKey: "test"}},
		})
	}
	r := New(fakeConfigLoader{values: values}, nil)
	r.randIntn = func(n int) int { return n - 1 }
	for _, tc := range []struct {
		tenant int64
		canary bool
		want   int64
	}{{1, false, 1}, {2, false, 2}, {1, true, 3}, {1, false, 1}} {
		_, route, err := r.Route(context.Background(), Request{GatewayModelName: "chat", TenantID: tc.tenant, ForceCanary: tc.canary, HashKey: "same"})
		if err != nil || route.ChannelID != tc.want {
			t.Errorf("%+v: got %d, %v", tc, route.ChannelID, err)
		}
	}
}

func TestFailoverAfterRingShrinks(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{{ChannelID: 2, ModelType: config.ModelTypeCapability, Weight: 1, Status: 1}}
	r := New(fakeConfigLoader{values: map[string]string{
		config.ModelMappingsRedisKey("chat"): mustJSON(t, mappings),
		config.ChannelRedisKey(2):            `{"id":2,"status":1,"api_keys":[{"status":1,"upstream_key":"test"}]}`,
	}}, nil)
	_, route, err := r.Route(context.Background(), Request{GatewayModelName: "chat", HashKey: "session", FailoverStep: true, FailoverFromRingIndex: 100, ExcludeChannelIDs: []int64{1}})
	if err != nil || route.ChannelID != 2 {
		t.Fatalf("lost healthy backup after ring change: %+v %v", route, err)
	}
}
