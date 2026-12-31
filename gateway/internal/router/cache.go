package router

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
)

type ConfigLoader interface {
	Get(ctx context.Context, key string) (string, error)
}

type LocalCache struct {
	modelMappings atomic.Pointer[sync.Map]
	hashRings     atomic.Pointer[sync.Map]
	channels      atomic.Pointer[sync.Map]
}

func NewLocalCache() *LocalCache {
	c := &LocalCache{}
	c.modelMappings.Store(new(sync.Map))
	c.hashRings.Store(new(sync.Map))
	c.channels.Store(new(sync.Map))
	return c
}

func loadOrInitMap(p *atomic.Pointer[sync.Map]) *sync.Map {
	if m := p.Load(); m != nil {
		return m
	}
	fresh := new(sync.Map)
	if p.CompareAndSwap(nil, fresh) {
		return fresh
	}
	return p.Load()
}

// Load into a slot obtained BEFORE the Redis read. Delete and full-map swaps
// detach that slot, so an in-flight miss cannot resurrect an invalidated value.
func snapshot[T any](ctx context.Context, entries *sync.Map, key any, loader ConfigLoader, redisKey func() string) (*T, error) {
	rawSlot, ok := entries.Load(key)
	if !ok {
		rawSlot, _ = entries.LoadOrStore(key, new(atomic.Pointer[T]))
	}
	slot := rawSlot.(*atomic.Pointer[T])
	if value := slot.Load(); value != nil {
		return value, nil
	}
	raw, err := loader.Get(ctx, redisKey())
	if err != nil || raw == "" {
		entries.CompareAndDelete(key, slot)
		return nil, err
	}
	var value T
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		entries.CompareAndDelete(key, slot)
		return nil, err
	}
	slot.CompareAndSwap(nil, &value)
	return slot.Load(), nil
}

func (c *LocalCache) GetModelMappings(ctx context.Context, loader ConfigLoader, name string) ([]config.ModelMappingSnapshot, error) {
	value, err := snapshot[[]config.ModelMappingSnapshot](ctx, loadOrInitMap(&c.modelMappings), name, loader, func() string { return config.ModelMappingsRedisKey(name) })
	if err != nil {
		return nil, fmt.Errorf("load model mappings: %w", err)
	}
	if value == nil {
		return nil, nil
	}
	return *value, nil
}

// Only channels and weights affect ring construction. Tenants sharing a pool
// share the ring, while different tenant/canary pools get distinct entries.
func (c *LocalCache) GetHashRing(name string, mappings []config.ModelMappingSnapshot) *ConsistentHashRing {
	entries := loadOrInitMap(&c.hashRings)
	pools, ok := entries.Load(name)
	if !ok {
		pools, _ = entries.LoadOrStore(name, new(sync.Map))
	}
	rings := pools.(*sync.Map)
	var key strings.Builder
	for _, m := range mappings {
		key.WriteString(strconv.FormatInt(m.ChannelID, 10))
		key.WriteByte(':')
		key.WriteString(strconv.Itoa(normalizedWeight(m.Weight)))
		key.WriteByte(',')
	}
	value, ok := rings.Load(key.String())
	if !ok {
		value, _ = rings.LoadOrStore(key.String(), BuildHashRingFromMappings(mappings))
	}
	return value.(*ConsistentHashRing)
}

func (c *LocalCache) GetChannel(ctx context.Context, loader ConfigLoader, id int64) (*config.ChannelConfigSnapshot, error) {
	value, err := snapshot[config.ChannelConfigSnapshot](ctx, loadOrInitMap(&c.channels), id, loader, func() string { return config.ChannelRedisKey(id) })
	if err != nil {
		return nil, fmt.Errorf("load channel config: %w", err)
	}
	if value == nil {
		return nil, nil
	}
	copy := *value
	return &copy, nil
}

func (c *LocalCache) InvalidateModelMappings(gatewayModelName string) {
	loadOrInitMap(&c.modelMappings).Delete(gatewayModelName)
	loadOrInitMap(&c.hashRings).Delete(gatewayModelName)
}

func (c *LocalCache) InvalidateAllModelMappings() {
	c.modelMappings.Store(new(sync.Map))
	c.hashRings.Store(new(sync.Map))
}

func (c *LocalCache) InvalidateChannel(channelID int64) {
	loadOrInitMap(&c.channels).Delete(channelID)
}

func (c *LocalCache) Clear() {
	c.modelMappings.Store(new(sync.Map))
	c.hashRings.Store(new(sync.Map))
	c.channels.Store(new(sync.Map))
}
