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
	DoneTTLSeconds      = 300
)

type ReconcileStatus int

const (
	ReconcileExpiredZero ReconcileStatus = 0
	ReconcileUpdated     ReconcileStatus = 1
	ReconcileLatePenalty ReconcileStatus = 2
	ReconcileDuplicate   ReconcileStatus = 3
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
	runner  ScriptRunner
	scripts *scriptCache
	now     func() time.Time
}

func NewLimiter(runner ScriptRunner) *Limiter {
	return &Limiter{
		runner:  runner,
		scripts: newScriptCache(),
		now:     time.Now,
	}
}

func (l *Limiter) CheckAndDeduct(ctx context.Context, apiKeyCtx auth.ApiKeyContext, estimatedTokens int) (Result, error) {
	if apiKeyCtx.RateLimitPolicy.Status != 1 {
		return Result{Allowed: true}, nil
	}
	if estimatedTokens <= 0 {
		estimatedTokens = 1
	}

	randomSuffix, err := randomSuffixHex(8)
	if err != nil {
		return Result{}, fmt.Errorf("generate rate limit member suffix: %w", err)
	}

	nowMillis := l.now().UnixMilli()
	raw, err := l.evalScript(ctx, "check_and_deduct", checkAndDeductLua, []string{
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
	_, err := l.ReconcileTPMWithStatus(ctx, apiKeyID, randomSuffix, actualTokens)
	return err
}

func (l *Limiter) ReconcileTPMWithStatus(ctx context.Context, apiKeyID int64, randomSuffix string, actualTokens int) (ReconcileStatus, error) {
	if apiKeyID <= 0 || randomSuffix == "" {
		return ReconcileExpiredZero, nil
	}
	if actualTokens < 0 {
		actualTokens = 0
	}

	nowMillis := l.now().UnixMilli()
	raw, err := l.evalScript(ctx, "reconcile_tpm", reconcileTPMLua, []string{
		tpmRedisKey(apiKeyID),
		tpmDoneRedisKey(apiKeyID),
		tpmDoneRedisKey(apiKeyID) + ":expiry",
	}, randomSuffix,
		actualTokens,
		nowMillis,
		SlidingWindowMillis,
		KeyTTLSeconds,
		DoneTTLSeconds*1000,
	)
	if err != nil {
		return ReconcileExpiredZero, fmt.Errorf("execute tpm reconcile script: %w", err)
	}
	status, _, err := parsePairInts(raw)
	if err != nil {
		return ReconcileExpiredZero, err
	}
	return ReconcileStatus(status), nil
}

func (l *Limiter) ReleaseReservation(ctx context.Context, apiKeyID int64, randomSuffix string, releaseRPM bool) error {
	if apiKeyID <= 0 || randomSuffix == "" {
		return nil
	}
	rpmFlag := 0
	if releaseRPM {
		rpmFlag = 1
	}
	nowMillis := l.now().UnixMilli()
	_, err := l.evalScript(ctx, "release_reservation", releaseReservationLua, []string{
		rpmRedisKey(apiKeyID),
		tpmRedisKey(apiKeyID),
	}, randomSuffix,
		rpmFlag,
		nowMillis,
		SlidingWindowMillis,
	)
	if err != nil {
		return fmt.Errorf("execute release reservation script: %w", err)
	}
	return nil
}

func rpmRedisKey(apiKeyID int64) string {
	return fmt.Sprintf("%s%d:rpm", RedisRatePrefix, apiKeyID)
}

func tpmRedisKey(apiKeyID int64) string {
	return fmt.Sprintf("%s%d:tpm", RedisRatePrefix, apiKeyID)
}

func tpmDoneRedisKey(apiKeyID int64) string {
	return fmt.Sprintf("%s%d:tpm:done", RedisRatePrefix, apiKeyID)
}

func randomSuffixHex(byteLength int) (string, error) {
	buf := make([]byte, byteLength)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func parseScriptResult(raw interface{}) (allowed bool, current int, err error) {
	allowedInt, current, err := parsePairInts(raw)
	if err != nil {
		return false, 0, err
	}
	return allowedInt == 1, current, nil
}

func parsePairInts(raw interface{}) (first int, second int, err error) {
	values, ok := raw.([]interface{})
	if !ok || len(values) != 2 {
		return 0, 0, fmt.Errorf("unexpected rate limit script result: %#v", raw)
	}

	first, err = toInt(values[0])
	if err != nil {
		return 0, 0, fmt.Errorf("parse first script value: %w", err)
	}
	second, err = toInt(values[1])
	if err != nil {
		return 0, 0, fmt.Errorf("parse second script value: %w", err)
	}
	return first, second, nil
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
