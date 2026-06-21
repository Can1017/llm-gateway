package router

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/circuitbreaker"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
)

const (
	defaultFirstChunkTimeoutMs = 30_000
	defaultConnectTimeoutMs    = 5_000
	defaultReadTimeoutMs       = 120_000
)

var (
	ErrModelNotRoutable     = errors.New("model is not routable")
	ErrNoAvailableChannel   = errors.New("no available upstream channel")
	ErrChannelConfigMissing = errors.New("channel config is missing")
	ErrNoEnabledUpstreamKey = errors.New("no enabled upstream api key")
)

type Request struct {
	GatewayModelName  string
	TenantID          int64
	ForceCanary       bool
	ExcludeChannelIDs []int64
}

type Router struct {
	loader   ConfigLoader
	cache    *LocalCache
	circuits circuitbreaker.Checker
	randIntn func(int) int
}

func New(loader ConfigLoader, circuits circuitbreaker.Checker) *Router {
	return &Router{
		loader:   loader,
		cache:    NewLocalCache(),
		circuits: circuits,
		randIntn: secureRandIntn,
	}
}

func (r *Router) Cache() *LocalCache {
	return r.cache
}

func (r *Router) Route(ctx context.Context, req Request) (context.Context, ChannelRoute, error) {
	gatewayModelName := strings.TrimSpace(req.GatewayModelName)
	if gatewayModelName == "" {
		return ctx, ChannelRoute{}, ErrModelNotRoutable
	}

	mappings, err := r.cache.GetModelMappings(ctx, r.loader, gatewayModelName)
	if err != nil {
		return ctx, ChannelRoute{}, err
	}
	if len(mappings) == 0 {
		return ctx, ChannelRoute{}, ErrModelNotRoutable
	}

	candidates, err := r.rankMappings(req, mappings)
	if err != nil {
		return ctx, ChannelRoute{}, err
	}

	var lastErr error
	for _, mapping := range candidates {
		route, err := r.buildRoute(ctx, mapping)
		if err == nil {
			return WithChannelRoute(ctx, route), route, nil
		}
		if !isRecoverableRouteError(err) {
			return ctx, ChannelRoute{}, err
		}
		lastErr = err
	}
	if lastErr != nil {
		return ctx, ChannelRoute{}, lastErr
	}
	return ctx, ChannelRoute{}, ErrNoAvailableChannel
}

func (r *Router) buildRoute(ctx context.Context, mapping config.ModelMappingSnapshot) (ChannelRoute, error) {
	channelSnapshot, err := r.cache.GetChannel(ctx, r.loader, mapping.ChannelID)
	if err != nil {
		return ChannelRoute{}, err
	}
	if channelSnapshot == nil {
		return ChannelRoute{}, ErrChannelConfigMissing
	}
	if channelSnapshot.Status == config.StatusDisabled {
		return ChannelRoute{}, ErrNoAvailableChannel
	}
	if channelSnapshot.ID != mapping.ChannelID {
		return ChannelRoute{}, fmt.Errorf("channel config id mismatch: got %d want %d", channelSnapshot.ID, mapping.ChannelID)
	}

	upstreamKey, err := pickRandomEnabledUpstreamKey(channelSnapshot.APIKeys, r.randIntn)
	if err != nil {
		return ChannelRoute{}, err
	}

	return ChannelRoute{
		ChannelID:           channelSnapshot.ID,
		ChannelName:         channelSnapshot.Name,
		Provider:            channelSnapshot.Provider,
		BaseURL:             channelSnapshot.BaseURL,
		UpstreamKeyID:       upstreamKey.ID,
		UpstreamKey:         upstreamKey.UpstreamKey,
		UpstreamKeyPrefix:   upstreamKey.KeyPrefix,
		UpstreamModelName:   mapping.UpstreamModelName,
		FirstChunkTimeoutMs: defaultTimeout(channelSnapshot.FirstChunkTimeoutMs, defaultFirstChunkTimeoutMs),
		ConnectTimeoutMs:    defaultTimeout(channelSnapshot.ConnectTimeoutMs, defaultConnectTimeoutMs),
		ReadTimeoutMs:       defaultTimeout(channelSnapshot.ReadTimeoutMs, defaultReadTimeoutMs),
	}, nil
}

func isRecoverableRouteError(err error) bool {
	return errors.Is(err, ErrChannelConfigMissing) ||
		errors.Is(err, ErrNoEnabledUpstreamKey) ||
		errors.Is(err, ErrNoAvailableChannel)
}

func (r *Router) rankMappings(
	req Request,
	mappings []config.ModelMappingSnapshot,
) ([]config.ModelMappingSnapshot, error) {
	eligible := make([]config.ModelMappingSnapshot, 0, len(mappings))
	for _, mapping := range mappings {
		if !mappingEligible(req.TenantID, mapping) {
			continue
		}
		if mapping.Status == config.StatusDisabled {
			continue
		}
		if r.circuits != nil && r.circuits.IsOpen(mapping.ChannelID) {
			continue
		}
		if req.isExcluded(mapping.ChannelID) {
			continue
		}
		eligible = append(eligible, mapping)
	}
	if len(eligible) == 0 {
		return nil, ErrNoAvailableChannel
	}

	pool := eligible
	if !req.ForceCanary {
		stable := filterMappingsByCanary(eligible, false)
		canary := filterMappingsByCanary(eligible, true)
		if len(canary) > 0 && shouldUseCanaryPool(canary, r.randIntn) {
			pool = canary
		} else if len(stable) > 0 {
			pool = stable
		}
	} else {
		canary := filterMappingsByCanary(eligible, true)
		if len(canary) > 0 {
			pool = canary
		}
	}

	return sortMappingsByWeight(pool), nil
}

func sortMappingsByWeight(mappings []config.ModelMappingSnapshot) []config.ModelMappingSnapshot {
	sorted := append([]config.ModelMappingSnapshot(nil), mappings...)
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			leftWeight := normalizedWeight(sorted[i].Weight)
			rightWeight := normalizedWeight(sorted[j].Weight)
			if rightWeight > leftWeight ||
				(rightWeight == leftWeight && sorted[j].ChannelID < sorted[i].ChannelID) {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}
	return sorted
}

func (req Request) isExcluded(channelID int64) bool {
	for _, excludedID := range req.ExcludeChannelIDs {
		if excludedID == channelID {
			return true
		}
	}
	return false
}

func mappingEligible(tenantID int64, mapping config.ModelMappingSnapshot) bool {
	if mapping.TenantID == nil || *mapping.TenantID == 0 {
		return true
	}
	return *mapping.TenantID == tenantID
}

func filterMappingsByCanary(mappings []config.ModelMappingSnapshot, canary bool) []config.ModelMappingSnapshot {
	filtered := make([]config.ModelMappingSnapshot, 0, len(mappings))
	for _, mapping := range mappings {
		isCanary := mapping.CanaryPercent > 0
		if isCanary == canary {
			filtered = append(filtered, mapping)
		}
	}
	return filtered
}

func shouldUseCanaryPool(canaryMappings []config.ModelMappingSnapshot, randIntn func(int) int) bool {
	maxPercent := 0
	for _, mapping := range canaryMappings {
		if mapping.CanaryPercent > maxPercent {
			maxPercent = mapping.CanaryPercent
		}
	}
	if maxPercent <= 0 {
		return false
	}
	if maxPercent > 100 {
		maxPercent = 100
	}
	return randIntn(100) < maxPercent
}

func normalizedWeight(weight int) int {
	if weight <= 0 {
		return 1
	}
	return weight
}

func pickRandomEnabledUpstreamKey(
	keys []config.ChannelApiKeySnapshot,
	randIntn func(int) int,
) (config.ChannelApiKeySnapshot, error) {
	now := time.Now()
	enabled := make([]config.ChannelApiKeySnapshot, 0, len(keys))
	for _, key := range keys {
		if key.Status != config.StatusEnabled {
			continue
		}
		if key.ExpiresAt != nil && !key.ExpiresAt.After(now) {
			continue
		}
		if strings.TrimSpace(key.UpstreamKey) == "" {
			continue
		}
		enabled = append(enabled, key)
	}
	if len(enabled) == 0 {
		return config.ChannelApiKeySnapshot{}, ErrNoEnabledUpstreamKey
	}
	return enabled[randIntn(len(enabled))], nil
}

func defaultTimeout(value, fallback int) int {
	if value > 0 {
		return value
	}
	return fallback
}

func secureRandIntn(n int) int {
	if n <= 1 {
		return 0
	}
	limit, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(limit.Int64())
}
