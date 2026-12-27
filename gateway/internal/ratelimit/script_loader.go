package ratelimit

import (
	"context"
	_ "embed"
	"fmt"
	"strings"
	"sync"
)

//go:embed lua/check_and_deduct.lua
var checkAndDeductLua string

//go:embed lua/reconcile_tpm.lua
var reconcileTPMLua string

//go:embed lua/release_reservation.lua
var releaseReservationLua string

type scriptCache struct {
	mu   sync.RWMutex
	shas map[string]string
}

func newScriptCache() *scriptCache {
	return &scriptCache{shas: make(map[string]string)}
}

func (c *scriptCache) load(ctx context.Context, runner ScriptRunner, name, script string) (string, error) {
	c.mu.RLock()
	sha := c.shas[name]
	c.mu.RUnlock()
	if sha != "" {
		return sha, nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if sha = c.shas[name]; sha != "" {
		return sha, nil
	}
	loaded, err := runner.ScriptLoad(ctx, script)
	if err != nil {
		return "", err
	}
	if loaded == "" {
		return "", fmt.Errorf("lua script %s sha is empty", name)
	}
	c.shas[name] = loaded
	return loaded, nil
}

func (c *scriptCache) invalidate(name string) {
	c.mu.Lock()
	delete(c.shas, name)
	c.mu.Unlock()
}

func (l *Limiter) evalScript(ctx context.Context, name, script string, keys []string, args ...interface{}) (interface{}, error) {
	sha, err := l.scripts.load(ctx, l.runner, name, script)
	if err != nil {
		return nil, fmt.Errorf("load %s script: %w", name, err)
	}
	res, err := l.runner.EvalSHA(ctx, sha, keys, args...)
	if err != nil && isNoScriptError(err) {
		// Redis restarted or SCRIPT FLUSH ran; reload once and retry.
		l.scripts.invalidate(name)
		sha, loadErr := l.scripts.load(ctx, l.runner, name, script)
		if loadErr != nil {
			return nil, fmt.Errorf("reload %s script: %w", name, loadErr)
		}
		res, err = l.runner.EvalSHA(ctx, sha, keys, args...)
	}
	return res, err
}

func isNoScriptError(err error) bool {
	return strings.Contains(strings.ToUpper(err.Error()), "NOSCRIPT")
}
