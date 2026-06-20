package ratelimit

import (
	"context"
	_ "embed"
	"fmt"
	"sync"
)

//go:embed lua/check_and_deduct.lua
var checkAndDeductLua string

type scriptLoader interface {
	ScriptLoad(ctx context.Context, script string) (string, error)
}

var (
	checkAndDeductOnce sync.Once
	checkAndDeductSHA  string
	checkAndDeductErr  error
)

func checkAndDeductScriptSHA(ctx context.Context, loader scriptLoader) (string, error) {
	checkAndDeductOnce.Do(func() {
		checkAndDeductSHA, checkAndDeductErr = loader.ScriptLoad(ctx, checkAndDeductLua)
	})
	if checkAndDeductErr != nil {
		return "", checkAndDeductErr
	}
	if checkAndDeductSHA == "" {
		return "", fmt.Errorf("rate limit lua script sha is empty")
	}
	return checkAndDeductSHA, nil
}
