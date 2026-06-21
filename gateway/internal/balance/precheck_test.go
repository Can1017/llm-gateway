package balance

import (
	"context"
	"errors"
	"testing"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
)

type fakeSnapshotReader struct {
	values map[string]string
	err    error
}

func (f fakeSnapshotReader) Get(_ context.Context, key string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.values[key], nil
}

func TestResolveBalanceRedisKeyTenant(t *testing.T) {
	key, err := ResolveBalanceRedisKey(auth.ApiKeyContext{
		TenantId:     10,
		BillingScope: "TENANT",
	})
	if err != nil {
		t.Fatalf("ResolveBalanceRedisKey returned error: %v", err)
	}
	if key != "balance:tenant:10" {
		t.Fatalf("key = %q", key)
	}
}

func TestResolveBalanceRedisKeyUser(t *testing.T) {
	userID := int64(7)
	key, err := ResolveBalanceRedisKey(auth.ApiKeyContext{
		BillingScope: "USER",
		UserId:       &userID,
	})
	if err != nil {
		t.Fatalf("ResolveBalanceRedisKey returned error: %v", err)
	}
	if key != "balance:user:7" {
		t.Fatalf("key = %q", key)
	}
}

func TestResolveBalanceRedisKeyMissingUser(t *testing.T) {
	_, err := ResolveBalanceRedisKey(auth.ApiKeyContext{BillingScope: "USER"})
	if !errors.Is(err, ErrMissingBillingUser) {
		t.Fatalf("error = %v, want %v", err, ErrMissingBillingUser)
	}
}

func TestPrecheckAllowsPositiveBalance(t *testing.T) {
	checker := NewPrecheck(fakeSnapshotReader{
		values: map[string]string{
			"balance:tenant:10": "100",
		},
	})

	result, err := checker.Check(context.Background(), auth.ApiKeyContext{
		TenantId:     10,
		BillingScope: "TENANT",
	})
	if err != nil {
		t.Fatalf("Check returned error: %v", err)
	}
	if result.BalanceUnits != 100 || result.RedisKey != "balance:tenant:10" {
		t.Fatalf("result = %+v", result)
	}
}

func TestPrecheckRejectsZeroBalance(t *testing.T) {
	checker := NewPrecheck(fakeSnapshotReader{
		values: map[string]string{
			"balance:tenant:10": "0",
		},
	})

	_, err := checker.Check(context.Background(), auth.ApiKeyContext{
		TenantId:     10,
		BillingScope: "TENANT",
	})
	if !errors.Is(err, ErrInsufficientBalance) {
		t.Fatalf("error = %v, want %v", err, ErrInsufficientBalance)
	}
}

func TestPrecheckRejectsMissingSnapshot(t *testing.T) {
	checker := NewPrecheck(fakeSnapshotReader{values: map[string]string{}})

	_, err := checker.Check(context.Background(), auth.ApiKeyContext{
		TenantId:     10,
		BillingScope: "TENANT",
	})
	if !errors.Is(err, ErrInsufficientBalance) {
		t.Fatalf("error = %v, want %v", err, ErrInsufficientBalance)
	}
}

func TestParseBalanceUnits(t *testing.T) {
	if units, err := ParseBalanceUnits(""); err != nil || units != 0 {
		t.Fatalf("ParseBalanceUnits(\"\") = (%d, %v)", units, err)
	}
	if units, err := ParseBalanceUnits("42"); err != nil || units != 42 {
		t.Fatalf("ParseBalanceUnits(\"42\") = (%d, %v)", units, err)
	}
	if _, err := ParseBalanceUnits("abc"); err == nil {
		t.Fatal("ParseBalanceUnits(\"abc\") expected error")
	}
}
