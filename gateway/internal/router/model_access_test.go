package router

import (
	"context"
	"errors"
	"testing"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/circuitbreaker"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
)

func TestValidateModelAccessAllowsCapabilityModel(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 1, ChannelID: 1, ModelType: config.ModelTypeCapability, UpstreamModelName: "qwen-turbo", Weight: 10, Status: config.StatusEnabled},
		{ID: 2, ChannelID: 2, ModelType: config.ModelTypeCapability, UpstreamModelName: "deepseek-chat", Weight: 10, Status: config.StatusEnabled},
	}
	loader := fakeConfigLoader{
		values: map[string]string{
			config.ModelMappingsRedisKey("text-budget"): mustJSON(t, mappings),
		},
	}
	r := New(loader, circuitbreaker.NewRegistry())

	err := r.ValidateModelAccess(context.Background(), Request{
		GatewayModelName: "text-budget",
		TenantID:         1,
	}, auth.ModelAccessTierCapabilityOnly)
	if err != nil {
		t.Fatalf("ValidateModelAccess returned error: %v", err)
	}
}

func TestValidateModelAccessRejectsNamedModelForStandardKey(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 1, ChannelID: 1, ModelType: config.ModelTypeNamed, UpstreamModelName: "qwen-max", Weight: 10, Status: config.StatusEnabled},
	}
	loader := fakeConfigLoader{
		values: map[string]string{
			config.ModelMappingsRedisKey("gpt-4"): mustJSON(t, mappings),
		},
	}
	r := New(loader, circuitbreaker.NewRegistry())

	err := r.ValidateModelAccess(context.Background(), Request{
		GatewayModelName: "gpt-4",
		TenantID:         1,
	}, auth.ModelAccessTierCapabilityOnly)
	if !errors.Is(err, ErrNamedModelForbidden) {
		t.Fatalf("error = %v, want %v", err, ErrNamedModelForbidden)
	}
}

func TestValidateModelAccessAllowsNamedModelForPrivilegedKey(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 1, ChannelID: 1, ModelType: config.ModelTypeNamed, UpstreamModelName: "qwen-max", Weight: 10, Status: config.StatusEnabled},
	}
	loader := fakeConfigLoader{
		values: map[string]string{
			config.ModelMappingsRedisKey("gpt-4"): mustJSON(t, mappings),
		},
	}
	r := New(loader, circuitbreaker.NewRegistry())

	err := r.ValidateModelAccess(context.Background(), Request{
		GatewayModelName: "gpt-4",
		TenantID:         1,
	}, auth.ModelAccessTierNamedAndCapability)
	if err != nil {
		t.Fatalf("ValidateModelAccess returned error: %v", err)
	}
}

func TestValidateModelAccessModelNotFound(t *testing.T) {
	r := New(fakeConfigLoader{values: map[string]string{}}, circuitbreaker.NewRegistry())
	err := r.ValidateModelAccess(context.Background(), Request{
		GatewayModelName: "missing-model",
		TenantID:         1,
	}, auth.ModelAccessTierCapabilityOnly)
	if !errors.Is(err, ErrModelNotRoutable) {
		t.Fatalf("error = %v, want %v", err, ErrModelNotRoutable)
	}
}

func TestResolveModelTypeRejectsMixedMappings(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 1, ChannelID: 1, ModelType: config.ModelTypeNamed, Status: config.StatusEnabled},
		{ID: 2, ChannelID: 2, ModelType: config.ModelTypeCapability, Status: config.StatusEnabled},
	}
	_, err := resolveModelType(1, mappings)
	if !errors.Is(err, ErrModelNotRoutable) {
		t.Fatalf("error = %v, want %v", err, ErrModelNotRoutable)
	}
}

func TestRouteRejectsMixedModelTypeMappings(t *testing.T) {
	mappings := []config.ModelMappingSnapshot{
		{ID: 1, ChannelID: 1, ModelType: config.ModelTypeNamed, UpstreamModelName: "qwen-max", Weight: 100, Status: config.StatusEnabled},
		{ID: 2, ChannelID: 2, ModelType: config.ModelTypeCapability, UpstreamModelName: "deepseek-chat", Weight: 10, Status: config.StatusEnabled},
	}
	loader := fakeConfigLoader{
		values: map[string]string{
			config.ModelMappingsRedisKey("gpt-4"): mustJSON(t, mappings),
		},
	}
	r := New(loader, circuitbreaker.NewRegistry())

	_, _, err := r.Route(context.Background(), Request{GatewayModelName: "gpt-4"})
	if !errors.Is(err, ErrModelNotRoutable) {
		t.Fatalf("error = %v, want %v", err, ErrModelNotRoutable)
	}
}

func TestRouteRechecksAccessAfterModelTypeChange(t *testing.T) {
	key := config.ModelMappingsRedisKey("chat")
	loader := fakeConfigLoader{values: map[string]string{
		key:                       `[{"channel_id":1,"status":1,"model_type":"CAPABILITY"}]`,
		config.ChannelRedisKey(1): `{"id":1,"status":1,"api_keys":[{"status":1,"upstream_key":"test"}]}`,
	}}
	r := New(loader, nil)
	ctx := auth.WithApiKeyContext(context.Background(), auth.ApiKeyContext{ModelAccessTier: auth.ModelAccessTierCapabilityOnly})
	req := Request{GatewayModelName: "chat"}
	if err := r.ValidateModelAccess(ctx, req, auth.ModelAccessTierCapabilityOnly); err != nil {
		t.Fatal(err)
	}
	loader.values[key] = `[{"channel_id":1,"status":1,"model_type":"NAMED"}]`
	r.Cache().InvalidateAllModelMappings()
	if _, _, err := r.Route(ctx, req); !errors.Is(err, ErrNamedModelForbidden) {
		t.Fatalf("expected access denial, got %v", err)
	}
}
