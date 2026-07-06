package config

const (
	StatusEnabled  = 1
	StatusDisabled = 2
)

type ModelMappingSnapshot struct {
	ID                int64  `json:"id"`
	TenantID          *int64 `json:"tenant_id"`
	GatewayModelName  string `json:"gateway_model_name"`
	ModelType         string `json:"model_type"`
	ChannelID         int64  `json:"channel_id"`
	UpstreamModelName string `json:"upstream_model_name"`
	Weight            int    `json:"weight"`
	CanaryPercent     int    `json:"canary_percent"`
	Status            int    `json:"status"`
}

type ChannelConfigSnapshot struct {
	ID                  int64                   `json:"id"`
	Name                string                  `json:"name"`
	Provider            string                  `json:"provider"`
	BaseURL             string                  `json:"base_url"`
	Weight              int                     `json:"weight"`
	Priority            int                     `json:"priority"`
	FirstChunkTimeoutMs int                     `json:"first_chunk_timeout_ms"`
	ConnectTimeoutMs    int                     `json:"connect_timeout_ms"`
	ReadTimeoutMs       int                     `json:"read_timeout_ms"`
	HealthCheckPath     string                  `json:"health_check_path"`
	Status              int                     `json:"status"`
	APIKeys             []ChannelApiKeySnapshot `json:"api_keys"`
}

type ChannelApiKeySnapshot struct {
	ID          int64         `json:"id"`
	Name        string        `json:"name"`
	UpstreamKey string        `json:"upstream_key"`
	KeyPrefix   string        `json:"key_prefix"`
	Status      int           `json:"status"`
	ExpiresAt   *FlexibleTime `json:"expires_at"`
}
