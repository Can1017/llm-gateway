package auth

import (
	"context"
	"errors"
	"testing"
)

type fakeKeyStore struct {
	keys map[string]bool
}

func (f fakeKeyStore) Exists(_ context.Context, key string) (bool, error) {
	return f.keys[key], nil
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

	store := fakeKeyStore{keys: map[string]bool{digest.RedisKey: true}}
	authenticated, err := AuthenticateGatewayKey(context.Background(), "Bearer sk-test-secret", store)
	if err != nil {
		t.Fatalf("AuthenticateGatewayKey returned error: %v", err)
	}
	if authenticated.RedisKey != digest.RedisKey {
		t.Fatalf("RedisKey = %q, want %q", authenticated.RedisKey, digest.RedisKey)
	}
}

func TestAuthenticateGatewayKeyNotFound(t *testing.T) {
	store := fakeKeyStore{keys: map[string]bool{}}
	_, err := AuthenticateGatewayKey(context.Background(), "Bearer sk-test-secret", store)
	if !errors.Is(err, ErrAPIKeyNotFound) {
		t.Fatalf("error = %v, want %v", err, ErrAPIKeyNotFound)
	}
}
