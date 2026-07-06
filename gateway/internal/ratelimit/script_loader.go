package ratelimit

import (
	"context"
	_ "embed"
	"fmt"
	"sync"
)

//go:embed lua/check_and_deduct.lua
var checkAndDeductLua string

//go:embed lua/reconcile_tpm.lua
var reconcileTPMLua string

type scriptLoader interface {
	ScriptLoad(ctx context.Context, script string) (string, error)
}

var (
	checkAndDeductOnce sync.Once
	checkAndDeductSHA  string
	checkAndDeductErr  error

	reconcileTPMOnce sync.Once
	reconcileTPMSHA  string
	reconcileTPMErr  error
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

func reconcileTPMScriptSHA(ctx context.Context, loader scriptLoader) (string, error) {
	reconcileTPMOnce.Do(func() {
		reconcileTPMSHA, reconcileTPMErr = loader.ScriptLoad(ctx, reconcileTPMLua)
	})
	if reconcileTPMErr != nil {
		return "", reconcileTPMErr
	}
	if reconcileTPMSHA == "" {
		return "", fmt.Errorf("tpm reconcile lua script sha is empty")
	}
	return reconcileTPMSHA, nil
}
