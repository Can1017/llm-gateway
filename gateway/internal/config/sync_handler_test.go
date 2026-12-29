package config

import (
	"log"
	"testing"
)

type recordingRouterCache struct {
	modelNames         []string
	allMappingsCleared bool
	cleared            bool
	channels           []int64
}

func (c *recordingRouterCache) InvalidateModelMappings(gatewayModelName string) {
	c.modelNames = append(c.modelNames, gatewayModelName)
}

func (c *recordingRouterCache) InvalidateAllModelMappings() {
	c.allMappingsCleared = true
}

func (c *recordingRouterCache) InvalidateChannel(channelID int64) {
	c.channels = append(c.channels, channelID)
}

func (c *recordingRouterCache) Clear() {
	c.cleared = true
}

func TestSyncHandlerInvalidatesChannel(t *testing.T) {
	cache := &recordingRouterCache{}
	handler := NewSyncHandler(cache, log.Default())

	handler.Handle(ChangeEvent{
		EventType:  EventTypeChannelUpdated,
		ConfigType: "CHANNEL",
		ResourceID: "42",
		Version:    3,
	})

	if len(cache.channels) != 1 || cache.channels[0] != 42 {
		t.Fatalf("channels = %v, want [42]", cache.channels)
	}
}

func TestSyncHandlerInvalidatesChannelFromAPIKeyResource(t *testing.T) {
	cache := &recordingRouterCache{}
	handler := NewSyncHandler(cache, log.Default())

	handler.Handle(ChangeEvent{
		EventType:  EventTypeChannelAPIKeyUpdated,
		ConfigType: "CHANNEL",
		ResourceID: "7:15",
		Version:    2,
	})

	if len(cache.channels) != 1 || cache.channels[0] != 7 {
		t.Fatalf("channels = %v, want [7]", cache.channels)
	}
}

func TestSyncHandlerClearsModelMappings(t *testing.T) {
	cache := &recordingRouterCache{}
	handler := NewSyncHandler(cache, log.Default())

	handler.Handle(ChangeEvent{
		EventType:  EventTypeModelMappingUpdated,
		ConfigType: "MODEL_MAPPING",
		ResourceID: "99",
		Version:    5,
	})

	if !cache.allMappingsCleared {
		t.Fatal("expected all model mappings to be cleared")
	}
}

func TestSyncHandlerOnReconnectClearsCache(t *testing.T) {
	cache := &recordingRouterCache{}
	handler := NewSyncHandler(cache, log.Default())

	handler.OnReconnect()

	if !cache.cleared {
		t.Fatal("expected cache to be cleared on reconnect")
	}
}

func TestParseChangeEvent(t *testing.T) {
	event, err := ParseChangeEvent(`{"event_type":"CHANNEL_UPDATED","config_type":"CHANNEL","resource_id":"1","version":10}`)
	if err != nil {
		t.Fatalf("ParseChangeEvent: %v", err)
	}
	if event.EventType != EventTypeChannelUpdated || event.ResourceID != "1" || event.Version != 10 {
		t.Fatalf("event = %+v", event)
	}
}
