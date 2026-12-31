package router

import (
	"sync"
	"testing"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
)

func TestGetHashRingMatchesDirectBuild(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 1, ChannelID: 1, ModelType: config.ModelTypeCapability, Weight: 15, Status: config.StatusEnabled},
		{ID: 2, ChannelID: 2, ModelType: config.ModelTypeCapability, Weight: 10, Status: config.StatusEnabled},
	}
	cache := NewLocalCache()
	cached := cache.GetHashRing("text-budget", mappings)
	direct := BuildHashRingFromMappings(mappings)
	if cached.Len() != direct.Len() {
		t.Fatalf("ring sizes differ: cached=%d direct=%d", cached.Len(), direct.Len())
	}

	for i := 0; i < 200; i++ {
		req := httpNewRequestForTest(i)
		hashKey := ExtractHashKey(req, []byte(`{"messages":[{"role":"user","content":"hi"}]}`), 1)
		fromCached, ok1 := cached.Get(hashKey)
		fromDirect, ok2 := direct.Get(hashKey)
		if !ok1 || !ok2 {
			t.Fatal("lookup failed")
		}
		if fromCached != fromDirect {
			t.Fatalf("hash %s: cached=%d direct=%d", hashKey[:8], fromCached, fromDirect)
		}
	}
}

// Single-pool diagnostics used by the routing tests.
func (c *LocalCache) getHashRingForTest(name string) (ring *ConsistentHashRing) {
	if pools, ok := loadOrInitMap(&c.hashRings).Load(name); ok {
		pools.(*sync.Map).Range(func(_, v any) bool { ring = v.(*ConsistentHashRing); return false })
	}
	return ring
}

func (c *LocalCache) RingLenForTest(name string) int {
	if ring := c.getHashRingForTest(name); ring != nil {
		return ring.Len()
	}
	return -1
}

func (c *LocalCache) LookupRingGet(name, key string) (int64, bool) {
	if ring := c.getHashRingForTest(name); ring != nil {
		return ring.Get(key)
	}
	return 0, false
}
