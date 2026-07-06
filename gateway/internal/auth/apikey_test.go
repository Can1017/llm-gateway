package auth

import (
	"context"
	"errors"
	"testing"
)

type fakeKeyStore struct {
	values map[string]string
}

func (f fakeKeyStore) Exists(_ context.Context, key string) (bool, error) {
	_, ok := f.values[key]
	return ok, nil
}

func (f fakeKeyStore) Get(_ context.Context, key string) (string, error) {
	value, ok := f.values[key]
	if !ok {
		return "", nil
	}
	return value, nil
}

func activeAPIKeyContextJSON() string {
	return `{"api_key_id":1,"tenant_id":1,"billing_scope":"TENANT","status":1,"key_prefix":"sk-test...","rate_limit_policy":{"rpm_limit":60,"tpm_limit":100000,"status":1}}`
}

func TestParseGatewayKey(t *testing.T) {
	digest, err := ParseGatewayKey("Bearer sk-test-secret")
	if err != nil {
		t.Fatalf("ParseGatewayKey returned error: %v", err)
	}

	wantHash := SHA256Hex("sk-test-secret")
	if digest.KeyHash != wantHash {
		t.Fatalf("KeyHash = %q, want %q", digest.KeyHash, wantHash)
	}
	if digest.RedisKey != RedisAPIKeyPrefix+wantHash {
		t.Fatalf("RedisKey = %q", digest.RedisKey)
	}
	if digest.KeyPrefix != "sk-test..." {
		t.Fatalf("KeyPrefix = %q", digest.KeyPrefix)
	}
}

func TestParseGatewayKeyRejectsMalformedHeader(t *testing.T) {
	if _, err := ParseGatewayKey(""); !errors.Is(err, ErrMissingAuthorization) {
		t.Fatalf("empty header error = %v, want %v", err, ErrMissingAuthorization)
	}
	if _, err := ParseGatewayKey("Basic abc"); !errors.Is(err, ErrInvalidBearerToken) {
		t.Fatalf("bad scheme error = %v, want %v", err, ErrInvalidBearerToken)
	}
}

func TestAuthenticateGatewayKeyFound(t *testing.T) {
	digest, err := ParseGatewayKey("Bearer sk-test-secret")
	if err != nil {
		t.Fatalf("ParseGatewayKey returned error: %v", err)
	}

	store := fakeKeyStore{values: map[string]string{
		digest.RedisKey: activeAPIKeyContextJSON(),
	}}
	ctx, authenticated, err := AuthenticateGatewayKey(context.Background(), "Bearer sk-test-secret", store)
	if err != nil {
		t.Fatalf("AuthenticateGatewayKey returned error: %v", err)
	}
	if authenticated.RedisKey != digest.RedisKey {
		t.Fatalf("RedisKey = %q, want %q", authenticated.RedisKey, digest.RedisKey)
	}

	apiKeyContext, ok := ApiKeyContextFromContext(ctx)
	if !ok {
		t.Fatal("ApiKeyContextFromContext returned false")
	}
	if apiKeyContext.ApiKeyId != 1 {
		t.Fatalf("ApiKeyId = %d, want 1", apiKeyContext.ApiKeyId)
	}
}

func TestAuthenticateGatewayKeyNotFound(t *testing.T) {
	store := fakeKeyStore{values: map[string]string{}}
	_, _, err := AuthenticateGatewayKey(context.Background(), "Bearer sk-test-secret", store)
	if !errors.Is(err, ErrAPIKeyNotFound) {
		t.Fatalf("error = %v, want %v", err, ErrAPIKeyNotFound)
	}
}

func TestAuthenticateGatewayKeyModelAccessTier(t *testing.T) {
	digest, err := ParseGatewayKey("Bearer sk-test-secret")
	if err != nil {
		t.Fatalf("ParseGatewayKey returned error: %v", err)
	}

	store := fakeKeyStore{values: map[string]string{
		digest.RedisKey: `{"api_key_id":1,"tenant_id":1,"billing_scope":"TENANT","status":1,"key_prefix":"sk-test...","model_access_tier":"NAMED_AND_CAPABILITY","rate_limit_policy":{"status":1}}`,
	}}
	ctx, _, err := AuthenticateGatewayKey(context.Background(), "Bearer sk-test-secret", store)
	if err != nil {
		t.Fatalf("AuthenticateGatewayKey returned error: %v", err)
	}

	apiKeyContext, ok := ApiKeyContextFromContext(ctx)
	if !ok {
		t.Fatal("ApiKeyContextFromContext returned false")
	}
	if apiKeyContext.ModelAccessTier != ModelAccessTierNamedAndCapability {
		t.Fatalf("ModelAccessTier = %q, want %q", apiKeyContext.ModelAccessTier, ModelAccessTierNamedAndCapability)
	}
	if apiKeyContext.EffectiveModelAccessTier() != ModelAccessTierNamedAndCapability {
		t.Fatalf("EffectiveModelAccessTier = %q", apiKeyContext.EffectiveModelAccessTier())
	}
}

func TestEffectiveModelAccessTierDefaultsToCapabilityOnly(t *testing.T) {
	ctx := ApiKeyContext{}
	if ctx.EffectiveModelAccessTier() != ModelAccessTierCapabilityOnly {
		t.Fatalf("EffectiveModelAccessTier = %q, want %q", ctx.EffectiveModelAccessTier(), ModelAccessTierCapabilityOnly)
	}
}

func TestAuthenticateGatewayKeyDisabled(t *testing.T) {
	digest, err := ParseGatewayKey("Bearer sk-test-secret")
	if err != nil {
		t.Fatalf("ParseGatewayKey returned error: %v", err)
	}

	store := fakeKeyStore{values: map[string]string{
		digest.RedisKey: `{"api_key_id":1,"tenant_id":1,"billing_scope":"TENANT","status":0,"key_prefix":"sk-test...","rate_limit_policy":{"status":1}}`,
	}}
	_, _, err = AuthenticateGatewayKey(context.Background(), "Bearer sk-test-secret", store)
	if !errors.Is(err, ErrAPIKeyDisabled) {
		t.Fatalf("error = %v, want %v", err, ErrAPIKeyDisabled)
	}
}
