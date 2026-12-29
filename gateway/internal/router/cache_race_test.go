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
