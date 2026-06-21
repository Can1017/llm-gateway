package balance

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
)

const (
	RedisBalanceTenantPrefix = "balance:tenant:"
	RedisBalanceUserPrefix   = "balance:user:"
)

var (
	ErrInsufficientBalance = errors.New("insufficient balance")
	ErrInvalidBillingScope = errors.New("invalid billing scope")
	ErrMissingBillingUser  = errors.New("user id is required for USER billing scope")
)

type SnapshotReader interface {
	Get(ctx context.Context, key string) (string, error)
}

type Result struct {
	BalanceUnits int64
	RedisKey     string
}

type Precheck struct {
	reader SnapshotReader
}

func NewPrecheck(reader SnapshotReader) *Precheck {
	return &Precheck{reader: reader}
}

func (p *Precheck) Check(ctx context.Context, apiKeyCtx auth.ApiKeyContext) (Result, error) {
	redisKey, err := ResolveBalanceRedisKey(apiKeyCtx)
	if err != nil {
		return Result{}, err
	}

	raw, err := p.reader.Get(ctx, redisKey)
	if err != nil {
		return Result{}, fmt.Errorf("read balance snapshot: %w", err)
	}

	balanceUnits, err := ParseBalanceUnits(raw)
	if err != nil {
		return Result{}, fmt.Errorf("parse balance snapshot: %w", err)
	}
	if balanceUnits <= 0 {
		return Result{BalanceUnits: balanceUnits, RedisKey: redisKey}, ErrInsufficientBalance
	}

	return Result{BalanceUnits: balanceUnits, RedisKey: redisKey}, nil
}

func ResolveBalanceRedisKey(apiKeyCtx auth.ApiKeyContext) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(apiKeyCtx.BillingScope)) {
	case "TENANT":
		return fmt.Sprintf("%s%d", RedisBalanceTenantPrefix, apiKeyCtx.TenantId), nil
	case "USER":
		if apiKeyCtx.UserId == nil || *apiKeyCtx.UserId <= 0 {
			return "", ErrMissingBillingUser
		}
		return fmt.Sprintf("%s%d", RedisBalanceUserPrefix, *apiKeyCtx.UserId), nil
	default:
		return "", ErrInvalidBillingScope
	}
}

func ParseBalanceUnits(raw string) (int64, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}

	balanceUnits, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid balance units %q: %w", raw, err)
	}
	return balanceUnits, nil
}
