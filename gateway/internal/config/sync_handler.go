package config

import (
	"log"
	"strconv"
	"strings"
)

// RouterCache is the in-process routing snapshot cache invalidated by Admin config events.
type RouterCache interface {
	InvalidateModelMappings(gatewayModelName string)
	InvalidateAllModelMappings()
	InvalidateChannel(channelID int64)
	Clear()
}

type SyncHandler struct {
	cache  RouterCache
	logger logger
}

type logger interface {
	Printf(format string, args ...any)
}

func NewSyncHandler(cache RouterCache, lg *log.Logger) *SyncHandler {
	if lg == nil {
		lg = log.Default()
	}
	return &SyncHandler{cache: cache, logger: lg}
}

// OnReconnect clears all local routing snapshots after Pub/Sub recovery
// so events missed while disconnected cannot leave stale configs cached.
func (h *SyncHandler) OnReconnect() {
	if h == nil || h.cache == nil {
		return
	}
	h.cache.Clear()
	h.logger.Printf("config sync: local cache cleared after reconnect")
}

func (h *SyncHandler) Handle(event ChangeEvent) {
	if h == nil || h.cache == nil {
		return
	}

	switch event.EventType {
	case EventTypeAPIKeyUpdated:
		// Auth/rate-limit policy is read from Redis on every request; no local cache to invalidate.
		h.logger.Printf(
			"config sync: api key updated resource_id=%s version=%d",
			event.ResourceID,
			event.Version,
		)
	case EventTypeChannelUpdated, EventTypeChannelAPIKeyUpdated:
		channelID, ok := parseChannelResourceID(event.ResourceID)
		if !ok {
			h.logger.Printf("config sync: invalid channel resource_id=%q", event.ResourceID)
			return
		}
		h.cache.InvalidateChannel(channelID)
		h.logger.Printf(
			"config sync: channel cache invalidated channel_id=%d event_type=%s version=%d",
			channelID,
			event.EventType,
			event.Version,
		)
	case EventTypeModelMappingUpdated:
		// Admin publishes mapping id; gateway caches by gateway model name, so drop all mapping entries.
		h.cache.InvalidateAllModelMappings()
		h.logger.Printf(
			"config sync: model mappings cache cleared resource_id=%s version=%d",
			event.ResourceID,
			event.Version,
		)
	case EventTypeModelPriceUpdated:
		// Billing Engine owns model_price; Gateway does not cache pricing snapshots.
		h.logger.Printf(
			"config sync: model price updated resource_id=%s version=%d (no gateway cache)",
			event.ResourceID,
			event.Version,
		)
	default:
		h.logger.Printf(
			"config sync: ignored unknown event_type=%s config_type=%s resource_id=%s",
			event.EventType,
			event.ConfigType,
			event.ResourceID,
		)
	}
}

func parseChannelResourceID(resourceID string) (int64, bool) {
	resourceID = strings.TrimSpace(resourceID)
	if resourceID == "" {
		return 0, false
	}
	if idx := strings.IndexByte(resourceID, ':'); idx >= 0 {
		resourceID = resourceID[:idx]
	}
	channelID, err := strconv.ParseInt(resourceID, 10, 64)
	if err != nil || channelID <= 0 {
		return 0, false
	}
	return channelID, true
}
