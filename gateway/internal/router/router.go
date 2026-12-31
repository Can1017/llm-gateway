package router

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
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
	GatewayModelName      string
	TenantID              int64
	ForceCanary           bool
	ExcludeChannelIDs     []int64
	HashKey               string
	FailoverStep          bool // when true, step the hash ring from FailoverFromRingIndex
	FailoverFromRingIndex int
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

	modelType, err := resolveModelType(req.TenantID, mappings)
	if err != nil {
		return ctx, ChannelRoute{}, err
	}

	// The model may have changed since the admission check, including on failover.
	if key, ok := auth.ApiKeyContextFromContext(ctx); ok {
		if err := validateModelAccessTier(modelType, key.EffectiveModelAccessTier()); err != nil {
			return ctx, ChannelRoute{}, err
		}
	}
	if modelType == config.ModelTypeCapability {
		candidates, err := r.capabilityCandidates(req, mappings, modelType)
		if err != nil {
			return ctx, ChannelRoute{}, err
		}
		return r.routeCapability(ctx, req, candidates, modelType)
	}

	candidates, err := r.namedCandidates(req, mappings, modelType)
	if err != nil {
		return ctx, ChannelRoute{}, err
	}
	return r.routeNamed(ctx, req, candidates, modelType)
}

func (r *Router) routeNamed(
	ctx context.Context,
	req Request,
	candidates []config.ModelMappingSnapshot,
	modelType string,
) (context.Context, ChannelRoute, error) {
	var lastErr error
	// The pool is request-local. Draw without replacement on stale config/key failures.
	for len(candidates) > 0 {
		index := weightedIndex(candidates, r.randIntn)
		mapping := candidates[index]
		candidates[index] = candidates[len(candidates)-1]
		candidates = candidates[:len(candidates)-1]
		route, err := r.buildRoute(ctx, mapping, modelType, req.HashKey)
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

func (r *Router) routeCapability(
	ctx context.Context,
	req Request,
	candidates []config.ModelMappingSnapshot,
	modelType string,
) (context.Context, ChannelRoute, error) {
	if len(candidates) == 0 {
		return ctx, ChannelRoute{}, ErrNoAvailableChannel
	}

	mappingByChannel := make(map[int64]config.ModelMappingSnapshot, len(candidates))
	for _, mapping := range candidates {
		mappingByChannel[mapping.ChannelID] = mapping
	}

	ring := r.cache.GetHashRing(strings.TrimSpace(req.GatewayModelName), candidates)
	skip := r.capabilitySkipFunc(req)
	tried := excludedChannelSet(req.ExcludeChannelIDs)
	if tried == nil {
		tried = make(map[int64]struct{})
	}
	isHealthy := r.capabilityHealthyFunc()

	var channelID int64
	var ringIndex int
	var ok bool

	// A hot update or a canary pool change can invalidate the old index.
	// Only advance it if it still identifies the failed channel on this ring.
	if req.FailoverStep && req.FailoverFromRingIndex >= 0 && req.FailoverFromRingIndex < ring.Len() &&
		len(req.ExcludeChannelIDs) > 0 && ring.nodes[req.FailoverFromRingIndex].channelID == req.ExcludeChannelIDs[len(req.ExcludeChannelIDs)-1] {
		var err error
		channelID, ringIndex, err = ring.NextHealthy(req.FailoverFromRingIndex, tried, isHealthy)
		if err != nil {
			return ctx, ChannelRoute{}, ErrNoAvailableChannel
		}
	} else {
		channelID, ringIndex, ok = ring.GetWithIndex(req.HashKey, skip)
		if !ok {
			return ctx, ChannelRoute{}, ErrNoAvailableChannel
		}
	}

	maxAttempts := len(mappingByChannel)
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			var err error
			channelID, ringIndex, err = ring.NextHealthy(ringIndex, tried, isHealthy)
			if err != nil {
				return ctx, ChannelRoute{}, ErrNoAvailableChannel
			}
		}

		mapping, ok := mappingByChannel[channelID]
		if !ok {
			tried[channelID] = struct{}{}
			continue
		}

		route, err := r.buildRoute(ctx, mapping, modelType, req.HashKey)
		if err == nil {
			route.RingIndex = ringIndex
			return WithChannelRoute(ctx, route), route, nil
		}
		if !isRecoverableRouteError(err) {
			return ctx, ChannelRoute{}, err
		}
		tried[channelID] = struct{}{}
	}

	return ctx, ChannelRoute{}, ErrNoAvailableChannel
}

func (r *Router) capabilitySkipFunc(req Request) func(int64) bool {
	return func(channelID int64) bool {
		if req.isExcluded(channelID) {
			return true
		}
		return r.circuits != nil && r.circuits.IsOpen(channelID)
	}
}

func (r *Router) capabilityHealthyFunc() func(int64) bool {
	return func(channelID int64) bool {
		if r.circuits == nil {
			return true
		}
		return !r.circuits.IsOpen(channelID)
	}
}

func excludedChannelSet(ids []int64) map[int64]struct{} {
	if len(ids) == 0 {
		return nil
	}
	set := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		set[id] = struct{}{}
	}
	return set
}

func (r *Router) capabilityCandidates(
	req Request,
	mappings []config.ModelMappingSnapshot,
	modelType string,
) ([]config.ModelMappingSnapshot, error) {
	eligible := make([]config.ModelMappingSnapshot, 0, len(mappings))
	for _, mapping := range mappings {
		if !mappingEligible(req.TenantID, mapping) {
			continue
		}
		if mapping.Status == config.StatusDisabled {
			continue
		}
		if !mappingMatchesModelType(mapping, modelType) {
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
		if len(canary) > 0 && shouldUseCanaryPool(canary, r.randIntn, req.HashKey) {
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

	return pool, nil
}

func (r *Router) buildRoute(
	ctx context.Context,
	mapping config.ModelMappingSnapshot,
	modelType string,
	hashKey string,
) (ChannelRoute, error) {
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
		ModelType:           modelType,
		HashKey:             hashKey,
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

func (r *Router) namedCandidates(
	req Request,
	mappings []config.ModelMappingSnapshot,
	modelType string,
) ([]config.ModelMappingSnapshot, error) {
	eligible := make([]config.ModelMappingSnapshot, 0, len(mappings))
	for _, mapping := range mappings {
		if !mappingEligible(req.TenantID, mapping) {
			continue
		}
		if mapping.Status == config.StatusDisabled {
			continue
		}
		if !mappingMatchesModelType(mapping, modelType) {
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
		if len(canary) > 0 && shouldUseCanaryPool(canary, r.randIntn, "") {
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

	return pool, nil
}

func weightedIndex(pool []config.ModelMappingSnapshot, draw func(int) int) int {
	if len(pool) == 1 {
		return 0
	}
	total := 0
	for _, m := range pool {
		total += normalizedWeight(m.Weight)
	}
	ticket := draw(total)
	for i, m := range pool {
		ticket -= normalizedWeight(m.Weight)
		if ticket < 0 {
			return i
		}
	}
	return len(pool) - 1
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

func shouldUseCanaryPool(canaryMappings []config.ModelMappingSnapshot, randIntn func(int) int, affinity string) bool {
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
	if affinity != "" {
		return int(fnv1a64("canary:"+affinity)%100) < maxPercent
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
