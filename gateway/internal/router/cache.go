package router

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
)

type ConfigLoader interface {
	Get(ctx context.Context, key string) (string, error)
}

type LocalCache struct {
	modelMappings sync.Map
	hashRings     sync.Map
	channels      sync.Map
}

func NewLocalCache() *LocalCache {
	return &LocalCache{}
}

func (c *LocalCache) GetModelMappings(
	ctx context.Context,
	loader ConfigLoader,
	gatewayModelName string,
) ([]config.ModelMappingSnapshot, error) {
	if value, ok := c.modelMappings.Load(gatewayModelName); ok {
		return value.([]config.ModelMappingSnapshot), nil
	}

	raw, err := loader.Get(ctx, config.ModelMappingsRedisKey(gatewayModelName))
	if err != nil {
		return nil, fmt.Errorf("load model mappings: %w", err)
	}
	if raw == "" {
		return nil, nil
	}

	var mappings []config.ModelMappingSnapshot
	if err := json.Unmarshal([]byte(raw), &mappings); err != nil {
		return nil, fmt.Errorf("decode model mappings: %w", err)
	}

	c.modelMappings.Store(gatewayModelName, mappings)
	return mappings, nil
}

func (c *LocalCache) GetHashRing(gatewayModelName string, mappings []config.ModelMappingSnapshot) *ConsistentHashRing {
	if value, ok := c.hashRings.Load(gatewayModelName); ok {
		return value.(*ConsistentHashRing)
	}

	ring := BuildHashRingFromMappings(mappings)
	c.hashRings.Store(gatewayModelName, ring)
	return ring
}

func (c *LocalCache) GetChannel(
	ctx context.Context,
	loader ConfigLoader,
	channelID int64,
) (*config.ChannelConfigSnapshot, error) {
	if value, ok := c.channels.Load(channelID); ok {
		snapshot := value.(config.ChannelConfigSnapshot)
		return &snapshot, nil
	}

	raw, err := loader.Get(ctx, config.ChannelRedisKey(channelID))
	if err != nil {
		return nil, fmt.Errorf("load channel config: %w", err)
	}
	if raw == "" {
		return nil, nil
	}

	var snapshot config.ChannelConfigSnapshot
	if err := json.Unmarshal([]byte(raw), &snapshot); err != nil {
		return nil, fmt.Errorf("decode channel config: %w", err)
	}

	c.channels.Store(channelID, snapshot)
	return &snapshot, nil
}

func (c *LocalCache) InvalidateModelMappings(gatewayModelName string) {
	c.modelMappings.Delete(gatewayModelName)
	c.hashRings.Delete(gatewayModelName)
}

func (c *LocalCache) InvalidateAllModelMappings() {
	c.modelMappings = sync.Map{}
	c.hashRings = sync.Map{}
}

func (c *LocalCache) InvalidateChannel(channelID int64) {
	c.channels.Delete(channelID)
}

// RingLenForTest returns cached hash ring vnode count for diagnostics in tests.
func (c *LocalCache) RingLenForTest(gatewayModelName string) int {
	if value, ok := c.hashRings.Load(gatewayModelName); ok {
		return value.(*ConsistentHashRing).Len()
	}
	return -1
}

// LookupRingGet returns the channel selected by the cached hash ring for diagnostics.
func (c *LocalCache) LookupRingGet(gatewayModelName, hashKey string) (int64, bool) {
	if value, ok := c.hashRings.Load(gatewayModelName); ok {
		return value.(*ConsistentHashRing).Get(hashKey)
	}
	return 0, false
}

// getHashRingForTest returns the cached ring instance for diagnostics.
func (c *LocalCache) getHashRingForTest(gatewayModelName string) *ConsistentHashRing {
	if value, ok := c.hashRings.Load(gatewayModelName); ok {
		return value.(*ConsistentHashRing)
	}
	return nil
}

func (c *LocalCache) Clear() {
	c.modelMappings = sync.Map{}
	c.hashRings = sync.Map{}
	c.channels = sync.Map{}
}
