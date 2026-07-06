package config

import "encoding/json"

const (
	EventTypeAPIKeyUpdated        = "APIKEY_UPDATED"
	EventTypeChannelUpdated       = "CHANNEL_UPDATED"
	EventTypeChannelAPIKeyUpdated = "CHANNEL_APIKEY_UPDATED"
	EventTypeModelMappingUpdated  = "MODEL_MAPPING_UPDATED"
	EventTypeModelPriceUpdated    = "MODEL_PRICE_UPDATED"
)

// ChangeEvent mirrors Admin GatewayConfigNotifier.ConfigChangeEvent (snake_case JSON).
type ChangeEvent struct {
	EventType  string `json:"event_type"`
	ConfigType string `json:"config_type"`
	ResourceID string `json:"resource_id"`
	Version    int64  `json:"version"`
}

func ParseChangeEvent(payload string) (ChangeEvent, error) {
	var event ChangeEvent
	if err := json.Unmarshal([]byte(payload), &event); err != nil {
		return ChangeEvent{}, err
	}
	return event, nil
}
