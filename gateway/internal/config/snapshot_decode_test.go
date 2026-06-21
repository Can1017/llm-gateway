package config

import (
	"encoding/json"
	"testing"
)

func TestDecodeChannelConfigSnapshotFromAdminRedis(t *testing.T) {
	raw := `{"id":2,"name":"DeepSeek主渠道","provider":"deepseek","base_url":"https://api.deepseek.com","weight":10,"priority":2,"first_chunk_timeout_ms":3000,"connect_timeout_ms":5000,"read_timeout_ms":600000,"health_check_path":"/models","status":1,"api_keys":[{"id":5,"name":"测试用key","upstream_key":"sk-feafce1ccb5c4b598fd2beb2d89469dd","key_prefix":"sk-feaf...","status":1,"expires_at":null}],"updated_at":"2026-06-16T07:58:34.634"}`

	var snapshot ChannelConfigSnapshot
	if err := json.Unmarshal([]byte(raw), &snapshot); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if snapshot.ID != 2 || len(snapshot.APIKeys) != 1 || snapshot.APIKeys[0].UpstreamKey == "" {
		t.Fatalf("snapshot = %+v", snapshot)
	}
}

func TestDecodeModelMappingsFromAdminRedis(t *testing.T) {
	raw := `[{"id":4,"tenant_id":null,"gateway_model_name":"deepseek-flash","channel_id":2,"upstream_model_name":"deepseek-v4-flash","weight":100,"canary_percent":0,"status":1}]`

	var mappings []ModelMappingSnapshot
	if err := json.Unmarshal([]byte(raw), &mappings); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if len(mappings) != 1 || mappings[0].ChannelID != 2 {
		t.Fatalf("mappings = %+v", mappings)
	}
}
