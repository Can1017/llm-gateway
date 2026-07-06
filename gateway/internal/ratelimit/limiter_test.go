package ratelimit

import (
	"context"
	"errors"
	"testing"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
)

type fakeScriptRunner struct {
	sha             string
	result          interface{}
	reconcileResult interface{}
	err             error
	calls           int
	lastKeys        []string
	lastArgs        []interface{}
}

func (f *fakeScriptRunner) ScriptLoad(_ context.Context, _ string) (string, error) {
	if f.sha == "" {
		return "fake-sha", nil
	}
	return f.sha, nil
}

func (f *fakeScriptRunner) EvalSHA(_ context.Context, _ string, keys []string, args ...interface{}) (interface{}, error) {
	f.calls++
	f.lastKeys = keys
	f.lastArgs = args
	if f.err != nil {
		return nil, f.err
	}
	if len(keys) == 1 && f.reconcileResult != nil {
		return f.reconcileResult, nil
	}
	if len(keys) != 2 {
		return nil, errors.New("unexpected key count")
	}
	return f.result, nil
}

func TestCheckAndDeductAllowed(t *testing.T) {
	limiter := NewLimiter(&fakeScriptRunner{
		result: []interface{}{int64(1), int64(3)},
	})

	result, err := limiter.CheckAndDeduct(context.Background(), auth.ApiKeyContext{
		ApiKeyId: 42,
		RateLimitPolicy: auth.ApiKeyRateLimitPolicy{
			RpmLimit: 60,
			TpmLimit: 100000,
			Status:   1,
		},
	}, 500)
	if err != nil {
		t.Fatalf("CheckAndDeduct returned error: %v", err)
	}
	if !result.Allowed || result.Current != 3 {
		t.Fatalf("result = %+v, want allowed=true current=3", result)
	}
	if result.RandomSuffix == "" {
		t.Fatal("expected random suffix for phase 2 reconcile")
	}
}

func TestCheckAndDeductExceeded(t *testing.T) {
	limiter := NewLimiter(&fakeScriptRunner{
		result: []interface{}{int64(0), int64(60)},
	})

	_, err := limiter.CheckAndDeduct(context.Background(), auth.ApiKeyContext{
		ApiKeyId: 42,
		RateLimitPolicy: auth.ApiKeyRateLimitPolicy{
			RpmLimit: 60,
			TpmLimit: 100000,
			Status:   1,
		},
	}, 500)
	if !errors.Is(err, ErrRateLimitExceeded) {
		t.Fatalf("error = %v, want %v", err, ErrRateLimitExceeded)
	}
}

func TestCheckAndDeductSkipsWhenPolicyDisabled(t *testing.T) {
	limiter := NewLimiter(&fakeScriptRunner{
		err: errors.New("script should not run"),
	})

	result, err := limiter.CheckAndDeduct(context.Background(), auth.ApiKeyContext{
		ApiKeyId: 42,
		RateLimitPolicy: auth.ApiKeyRateLimitPolicy{
			Status: 0,
		},
	}, 500)
	if err != nil {
		t.Fatalf("CheckAndDeduct returned error: %v", err)
	}
	if !result.Allowed {
		t.Fatalf("result = %+v, want allowed=true", result)
	}
}

func TestReconcileTPMInvokesScript(t *testing.T) {
	runner := &fakeScriptRunner{
		reconcileResult: []interface{}{int64(1), int64(640)},
	}
	limiter := NewLimiter(runner)

	err := limiter.ReconcileTPM(context.Background(), 42, "abc123", 640)
	if err != nil {
		t.Fatalf("ReconcileTPM returned error: %v", err)
	}
	if runner.calls != 1 {
		t.Fatalf("calls = %d, want 1", runner.calls)
	}
	if len(runner.lastKeys) != 1 || runner.lastKeys[0] != "rate:apikey:42:tpm" {
		t.Fatalf("keys = %v", runner.lastKeys)
	}
	if len(runner.lastArgs) < 2 || runner.lastArgs[0] != "abc123" || runner.lastArgs[1] != 640 {
		t.Fatalf("args = %v", runner.lastArgs)
	}
}

func TestReservationContext(t *testing.T) {
	ctx := WithReservation(context.Background(), Reservation{
		ApiKeyID:     7,
		RandomSuffix: "deadbeef",
	})
	reservation, ok := ReservationFromContext(ctx)
	if !ok || reservation.ApiKeyID != 7 || reservation.RandomSuffix != "deadbeef" {
		t.Fatalf("reservation = %+v ok=%t", reservation, ok)
	}
}
