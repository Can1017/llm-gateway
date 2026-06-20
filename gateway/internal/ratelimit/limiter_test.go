package ratelimit

import (
	"context"
	"errors"
	"testing"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
)

type fakeScriptRunner struct {
	sha    string
	result interface{}
	err    error
}

func (f fakeScriptRunner) ScriptLoad(_ context.Context, _ string) (string, error) {
	if f.sha == "" {
		return "fake-sha", nil
	}
	return f.sha, nil
}

func (f fakeScriptRunner) EvalSHA(_ context.Context, _ string, keys []string, _ ...interface{}) (interface{}, error) {
	if f.err != nil {
		return nil, f.err
	}
	if len(keys) != 2 {
		return nil, errors.New("unexpected key count")
	}
	return f.result, nil
}

func TestCheckAndDeductAllowed(t *testing.T) {
	limiter := NewLimiter(fakeScriptRunner{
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
}

func TestCheckAndDeductExceeded(t *testing.T) {
	limiter := NewLimiter(fakeScriptRunner{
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
	limiter := NewLimiter(fakeScriptRunner{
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

func TestEstimateRequestTokens(t *testing.T) {
	if got := EstimateRequestTokens(0); got != 100 {
		t.Fatalf("EstimateRequestTokens(0) = %d, want 100", got)
	}
	if got := EstimateRequestTokens(800); got != 200 {
		t.Fatalf("EstimateRequestTokens(800) = %d, want 200", got)
	}
}
