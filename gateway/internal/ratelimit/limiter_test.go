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
	releaseResult   interface{}
	loadErrs        []error
	evalErrs        []error
	err             error
	loadCalls       int
	calls           int
	lastKeys        []string
	lastArgs        []interface{}
}

func (f *fakeScriptRunner) ScriptLoad(_ context.Context, _ string) (string, error) {
	f.loadCalls++
	if len(f.loadErrs) > 0 {
		err := f.loadErrs[0]
		f.loadErrs = f.loadErrs[1:]
		if err != nil {
			return "", err
		}
	}
	if f.sha == "" {
		return "fake-sha", nil
	}
	return f.sha, nil
}

func (f *fakeScriptRunner) EvalSHA(_ context.Context, _ string, keys []string, args ...interface{}) (interface{}, error) {
	f.calls++
	f.lastKeys = keys
	f.lastArgs = args
	if len(f.evalErrs) > 0 {
		err := f.evalErrs[0]
		f.evalErrs = f.evalErrs[1:]
		if err != nil {
			return nil, err
		}
	}
	if f.err != nil {
		return nil, f.err
	}
	if len(keys) == 2 && len(args) == 4 && f.releaseResult != nil {
		return f.releaseResult, nil
	}
	if len(keys) == 3 && len(args) == 6 && f.reconcileResult != nil {
		return f.reconcileResult, nil
	}
	if len(keys) != 2 && !(len(keys) == 3 && len(args) == 6) {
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

	status, err := limiter.ReconcileTPMWithStatus(context.Background(), 42, "abc123", 640)
	if err != nil {
		t.Fatalf("ReconcileTPMWithStatus returned error: %v", err)
	}
	if status != ReconcileUpdated {
		t.Fatalf("status = %d, want %d", status, ReconcileUpdated)
	}
	if runner.calls != 1 {
		t.Fatalf("calls = %d, want 1", runner.calls)
	}
	if len(runner.lastKeys) != 3 || runner.lastKeys[2] != "rate:apikey:42:tpm:done:expiry" || runner.lastKeys[0] != "rate:apikey:42:tpm" || runner.lastKeys[1] != "rate:apikey:42:tpm:done" {
		t.Fatalf("keys = %v", runner.lastKeys)
	}
	if len(runner.lastArgs) != 6 || runner.lastArgs[0] != "abc123" || runner.lastArgs[1] != 640 {
		t.Fatalf("args = %v", runner.lastArgs)
	}
}

func TestReleaseReservationInvokesScript(t *testing.T) {
	runner := &fakeScriptRunner{
		releaseResult: []interface{}{int64(1), int64(1)},
	}
	limiter := NewLimiter(runner)

	if err := limiter.ReleaseReservation(context.Background(), 42, "abc123", true); err != nil {
		t.Fatalf("ReleaseReservation returned error: %v", err)
	}
	if runner.calls != 1 {
		t.Fatalf("calls = %d, want 1", runner.calls)
	}
	if len(runner.lastKeys) != 2 || runner.lastKeys[0] != "rate:apikey:42:rpm" || runner.lastKeys[1] != "rate:apikey:42:tpm" {
		t.Fatalf("keys = %v", runner.lastKeys)
	}
	if len(runner.lastArgs) != 4 || runner.lastArgs[0] != "abc123" || runner.lastArgs[1] != 1 {
		t.Fatalf("args = %v", runner.lastArgs)
	}
}

func TestScriptLoadRetryAfterTransientFailure(t *testing.T) {
	runner := &fakeScriptRunner{
		loadErrs: []error{errors.New("redis temporary down"), nil},
		result:   []interface{}{int64(1), int64(1)},
	}
	limiter := NewLimiter(runner)
	key := auth.ApiKeyContext{
		ApiKeyId:        42,
		RateLimitPolicy: auth.ApiKeyRateLimitPolicy{RpmLimit: 10, TpmLimit: 1000, Status: 1},
	}

	if _, err := limiter.CheckAndDeduct(context.Background(), key, 100); err == nil {
		t.Fatal("expected first call to fail")
	}
	res, err := limiter.CheckAndDeduct(context.Background(), key, 100)
	if err != nil || !res.Allowed {
		t.Fatalf("expected second call to recover, res=%+v err=%v", res, err)
	}
	if runner.loadCalls != 2 {
		t.Fatalf("loadCalls = %d, want 2", runner.loadCalls)
	}
}

func TestScriptReloadOnNoScript(t *testing.T) {
	runner := &fakeScriptRunner{
		evalErrs: []error{errors.New("NOSCRIPT No matching script. Please use EVAL."), nil},
		result:   []interface{}{int64(1), int64(1)},
	}
	limiter := NewLimiter(runner)
	key := auth.ApiKeyContext{
		ApiKeyId:        42,
		RateLimitPolicy: auth.ApiKeyRateLimitPolicy{RpmLimit: 10, TpmLimit: 1000, Status: 1},
	}

	res, err := limiter.CheckAndDeduct(context.Background(), key, 100)
	if err != nil || !res.Allowed {
		t.Fatalf("expected automatic NOSCRIPT reload, res=%+v err=%v", res, err)
	}
	if runner.loadCalls != 2 || runner.calls != 2 {
		t.Fatalf("loadCalls=%d evalCalls=%d, want 2/2", runner.loadCalls, runner.calls)
	}
}

func TestReservationContext(t *testing.T) {
	ctx := WithReservation(context.Background(), Reservation{
		ApiKeyID:        7,
		RandomSuffix:    "deadbeef",
		EstimatedTokens: 43,
	})
	reservation, ok := ReservationFromContext(ctx)
	if !ok || reservation.ApiKeyID != 7 || reservation.RandomSuffix != "deadbeef" || reservation.EstimatedTokens != 43 {
		t.Fatalf("reservation = %+v ok=%t", reservation, ok)
	}
}
