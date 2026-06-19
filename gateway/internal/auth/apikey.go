package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const RedisAPIKeyPrefix = "auth:apikey:"

var (
	ErrMissingAuthorization = errors.New("missing authorization header")
	ErrInvalidBearerToken   = errors.New("authorization must be Bearer token")
	ErrAPIKeyNotFound       = errors.New("gateway api key not found in auth cache")
)

type KeyStore interface {
	Exists(ctx context.Context, key string) (bool, error)
}

type GatewayKeyDigest struct {
	KeyHash   string
	KeyPrefix string
	RedisKey  string
}

func ParseGatewayKey(headerValue string) (GatewayKeyDigest, error) {
	if strings.TrimSpace(headerValue) == "" {
		return GatewayKeyDigest{}, ErrMissingAuthorization
	}

	parts := strings.Fields(headerValue)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
		return GatewayKeyDigest{}, ErrInvalidBearerToken
	}

	plaintextKey := strings.TrimSpace(parts[1])
	keyHash := SHA256Hex(plaintextKey)
	return GatewayKeyDigest{
		KeyHash:   keyHash,
		KeyPrefix: safeKeyPrefix(plaintextKey),
		RedisKey:  RedisAPIKeyPrefix + keyHash,
	}, nil
}

func AuthenticateGatewayKey(ctx context.Context, headerValue string, store KeyStore) (GatewayKeyDigest, error) {
	digest, err := ParseGatewayKey(headerValue)
	if err != nil {
		return GatewayKeyDigest{}, err
	}

	exists, err := store.Exists(ctx, digest.RedisKey)
	if err != nil {
		return digest, fmt.Errorf("auth cache lookup failed: %w", err)
	}
	if !exists {
		return digest, fmt.Errorf("%w: redis_key=%s", ErrAPIKeyNotFound, digest.RedisKey)
	}

	return digest, nil
}

func IsUnauthorizedKeyError(err error) bool {
	return errors.Is(err, ErrMissingAuthorization) ||
		errors.Is(err, ErrInvalidBearerToken) ||
		errors.Is(err, ErrAPIKeyNotFound)
}

func SHA256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func safeKeyPrefix(plaintextKey string) string {
	visibleLength := min(7, len(plaintextKey))
	return plaintextKey[:visibleLength] + "..."
}
