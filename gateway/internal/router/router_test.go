package router

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/circuitbreaker"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
)

type fakeConfigLoader struct {
	values map[string]string
}

func (f fakeConfigLoader) Get(_ context.Context, key string) (string, error) {
	return f.values[key], nil
}

func TestRouteSelectsHighestWeightStableMapping(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 1, ChannelID: 1, UpstreamModelName: "qwen-max", Weight: 10, Status: config.StatusEnabled},
		{ID: 2, ChannelID: 2, UpstreamModelName: "deepseek-chat", Weight: 20, Status: config.StatusEnabled},
	}
	channel := config.ChannelConfigSnapshot{
		ID:       2,
		Name:     "DeepSeek",
		Provider: "deepseek",
		BaseURL:  "https://api.deepseek.com",
		Status:   config.StatusEnabled,
		APIKeys: []config.ChannelApiKeySnapshot{
			{ID: 1, UpstreamKey: "sk-deepseek", KeyPrefix: "sk-deep...", Status: config.StatusEnabled},
		},
	}

	loader := fakeConfigLoader{
		values: map[string]string{
			config.ModelMappingsRedisKey("gpt-4"): mustJSON(t, mappings),
			config.ChannelRedisKey(2):             mustJSON(t, channel),
		},
	}

	r := New(loader, circuitbreaker.NewRegistry())
	r.randIntn = func(n int) int {
		if n == 100 {
			return 99
		}
		return 0
	}

	_, route, err := r.Route(context.Background(), Request{GatewayModelName: "gpt-4"})
	if err != nil {
		t.Fatalf("Route returned error: %v", err)
	}
	if route.ChannelID != 2 || route.UpstreamModelName != "deepseek-chat" || route.UpstreamKey != "sk-deepseek" {
		t.Fatalf("route = %+v", route)
	}
}

func TestRouteSkipsOpenCircuitChannel(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 1, ChannelID: 1, UpstreamModelName: "qwen-max", Weight: 30, Status: config.StatusEnabled},
		{ID: 2, ChannelID: 2, UpstreamModelName: "deepseek-chat", Weight: 10, Status: config.StatusEnabled},
	}
	channel := config.ChannelConfigSnapshot{
		ID:      2,
		Name:    "DeepSeek",
		BaseURL: "https://api.deepseek.com",
		Status:  config.StatusEnabled,
		APIKeys: []config.ChannelApiKeySnapshot{
			{ID: 1, UpstreamKey: "sk-deepseek", Status: config.StatusEnabled},
		},
	}

	loader := fakeConfigLoader{
		values: map[string]string{
			config.ModelMappingsRedisKey("gpt-4"): mustJSON(t, mappings),
			config.ChannelRedisKey(2):             mustJSON(t, channel),
		},
	}

	circuits := circuitbreaker.NewRegistry()
	circuits.SetState(1, circuitbreaker.StateOpen)

	r := New(loader, circuits)
	r.randIntn = func(n int) int {
		if n == 100 {
			return 99
		}
		return 0
	}

	_, route, err := r.Route(context.Background(), Request{GatewayModelName: "gpt-4"})
	if err != nil {
		t.Fatalf("Route returned error: %v", err)
	}
	if route.ChannelID != 2 {
		t.Fatalf("route.ChannelID = %d, want 2", route.ChannelID)
	}
}

func TestRouteUsesCanaryPoolWhenRollHits(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 1, ChannelID: 1, UpstreamModelName: "qwen-max", Weight: 100, Status: config.StatusEnabled},
		{ID: 2, ChannelID: 2, UpstreamModelName: "deepseek-canary", Weight: 5, CanaryPercent: 10, Status: config.StatusEnabled},
	}
	channel := config.ChannelConfigSnapshot{
		ID:      2,
		Name:    "DeepSeek Canary",
		BaseURL: "https://api.deepseek.com",
		Status:  config.StatusEnabled,
		APIKeys: []config.ChannelApiKeySnapshot{
			{ID: 1, UpstreamKey: "sk-canary", Status: config.StatusEnabled},
		},
	}

	loader := fakeConfigLoader{
		values: map[string]string{
			config.ModelMappingsRedisKey("gpt-4"): mustJSON(t, mappings),
			config.ChannelRedisKey(2):             mustJSON(t, channel),
		},
	}

	r := New(loader, circuitbreaker.NewRegistry())
	r.randIntn = func(n int) int { return 0 }

	_, route, err := r.Route(context.Background(), Request{GatewayModelName: "gpt-4"})
	if err != nil {
		t.Fatalf("Route returned error: %v", err)
	}
	if route.UpstreamModelName != "deepseek-canary" {
		t.Fatalf("route = %+v", route)
	}
}

func TestRouteFallsBackWhenPrimaryChannelHasNoUpstreamKey(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 5, ChannelID: 1, UpstreamModelName: "deepseek-v4-flash", Weight: 100, Status: config.StatusEnabled},
		{ID: 4, ChannelID: 2, UpstreamModelName: "deepseek-v4-flash", Weight: 100, Status: config.StatusEnabled},
	}
	channel1Stale := `{"id":1,"name":"阿里百炼主渠道","provider":"bailian","base_url":"https://dashscope.aliyuncs.com","status":1,"api_keys":[{"id":3,"name":"gateway","upstream_key_encrypted":"v1:abc:def","key_prefix":"sk-f57b...","status":1,"expires_at":null}]}`
	channel2 := config.ChannelConfigSnapshot{
		ID:      2,
		Name:    "DeepSeek",
		BaseURL: "https://api.deepseek.com",
		Status:  config.StatusEnabled,
		APIKeys: []config.ChannelApiKeySnapshot{
			{ID: 5, UpstreamKey: "sk-feafce1ccb5c4b598fd2beb2d89469dd", Status: config.StatusEnabled},
		},
	}

	loader := fakeConfigLoader{
		values: map[string]string{
			config.ModelMappingsRedisKey("deepseek-flash"): mustJSON(t, mappings),
			config.ChannelRedisKey(1):                      channel1Stale,
			config.ChannelRedisKey(2):                      mustJSON(t, channel2),
		},
	}

	r := New(loader, circuitbreaker.NewRegistry())
	r.randIntn = func(n int) int {
		if n == 100 {
			return 99
		}
		return 0
	}

	_, route, err := r.Route(context.Background(), Request{GatewayModelName: "deepseek-flash"})
	if err != nil {
		t.Fatalf("Route returned error: %v", err)
	}
	if route.ChannelID != 2 || route.UpstreamKey == "" {
		t.Fatalf("route = %+v", route)
	}
}

func TestRouteModelNotRoutable(t *testing.T) {
	r := New(fakeConfigLoader{values: map[string]string{}}, circuitbreaker.NewRegistry())
	_, _, err := r.Route(context.Background(), Request{GatewayModelName: "missing-model"})
	if !errors.Is(err, ErrModelNotRoutable) {
		t.Fatalf("error = %v, want %v", err, ErrModelNotRoutable)
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return string(data)
}
