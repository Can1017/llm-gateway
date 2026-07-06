package ratelimit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
)

const (
	RedisRatePrefix     = "rate:apikey:"
	SlidingWindowMillis = 60_000
	KeyTTLSeconds       = 120
)

var ErrRateLimitExceeded = errors.New("rate limit exceeded")

type ScriptRunner interface {
	ScriptLoad(ctx context.Context, script string) (string, error)
	EvalSHA(ctx context.Context, sha string, keys []string, args ...interface{}) (interface{}, error)
}

type Result struct {
	Allowed      bool
	Current      int
	RandomSuffix string
}

type Limiter struct {
	runner ScriptRunner
}

func NewLimiter(runner ScriptRunner) *Limiter {
	return &Limiter{runner: runner}
}

func (l *Limiter) CheckAndDeduct(ctx context.Context, apiKeyCtx auth.ApiKeyContext, estimatedTokens int) (Result, error) {
	if apiKeyCtx.RateLimitPolicy.Status != 1 {
		return Result{Allowed: true}, nil
	}
	if estimatedTokens <= 0 {
		estimatedTokens = 1
	}

	sha, err := checkAndDeductScriptSHA(ctx, l.runner)
	if err != nil {
		return Result{}, fmt.Errorf("load rate limit script: %w", err)
	}

	randomSuffix, err := randomSuffixHex(8)
	if err != nil {
		return Result{}, fmt.Errorf("generate rate limit member suffix: %w", err)
	}

	nowMillis := time.Now().UnixMilli()
	raw, err := l.runner.EvalSHA(ctx, sha, []string{
		rpmRedisKey(apiKeyCtx.ApiKeyId),
		tpmRedisKey(apiKeyCtx.ApiKeyId),
	}, apiKeyCtx.RateLimitPolicy.RpmLimit,
		apiKeyCtx.RateLimitPolicy.TpmLimit,
		estimatedTokens,
		nowMillis,
		SlidingWindowMillis,
		randomSuffix,
		KeyTTLSeconds,
	)
	if err != nil {
		return Result{}, fmt.Errorf("execute rate limit script: %w", err)
	}

	allowed, current, err := parseScriptResult(raw)
	if err != nil {
		return Result{}, err
	}
	if !allowed {
		return Result{Allowed: false, Current: current}, ErrRateLimitExceeded
	}
	return Result{Allowed: true, Current: current, RandomSuffix: randomSuffix}, nil
}

func (l *Limiter) ReconcileTPM(ctx context.Context, apiKeyID int64, randomSuffix string, actualTokens int) error {
	if apiKeyID <= 0 || randomSuffix == "" {
		return nil
	}
	if actualTokens < 0 {
		actualTokens = 0
	}

	sha, err := reconcileTPMScriptSHA(ctx, l.runner)
	if err != nil {
		return fmt.Errorf("load tpm reconcile script: %w", err)
	}

	nowMillis := time.Now().UnixMilli()
	_, err = l.runner.EvalSHA(ctx, sha, []string{
		tpmRedisKey(apiKeyID),
	}, randomSuffix,
		actualTokens,
		nowMillis,
		SlidingWindowMillis,
		KeyTTLSeconds,
	)
	if err != nil {
		return fmt.Errorf("execute tpm reconcile script: %w", err)
	}
	return nil
}

func rpmRedisKey(apiKeyID int64) string {
	return fmt.Sprintf("%s%d:rpm", RedisRatePrefix, apiKeyID)
}

func tpmRedisKey(apiKeyID int64) string {
	return fmt.Sprintf("%s%d:tpm", RedisRatePrefix, apiKeyID)
}

func randomSuffixHex(byteLength int) (string, error) {
	buf := make([]byte, byteLength)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func parseScriptResult(raw interface{}) (allowed bool, current int, err error) {
	values, ok := raw.([]interface{})
	if !ok || len(values) != 2 {
		return false, 0, fmt.Errorf("unexpected rate limit script result: %#v", raw)
	}

	allowedInt, err := toInt(values[0])
	if err != nil {
		return false, 0, fmt.Errorf("parse allowed flag: %w", err)
	}
	current, err = toInt(values[1])
	if err != nil {
		return false, 0, fmt.Errorf("parse current count: %w", err)
	}
	return allowedInt == 1, current, nil
}

func toInt(value interface{}) (int, error) {
	switch v := value.(type) {
	case int64:
		return int(v), nil
	case int32:
		return int(v), nil
	case int:
		return v, nil
	case float64:
		return int(v), nil
	default:
		return 0, fmt.Errorf("unsupported numeric type %T", value)
	}
}
