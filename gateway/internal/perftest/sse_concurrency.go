package perftest

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// SSEConcurrencyResult summarizes a concurrent SSE load run.
type SSEConcurrencyResult struct {
	TargetConcurrency int
	Success           int
	Failed            int
	MaxUpstreamActive int64
	Elapsed           time.Duration
}

// RunSSEConcurrency launches concurrent streaming requests against the test Gateway.
func RunSSEConcurrency(bed *Bed, concurrency int, hold time.Duration) SSEConcurrencyResult {
	body := defaultStreamBody(testCapabilityName)
	for _, mock := range bed.MockChannels {
		mock.StreamHold = hold
	}

	var success atomic.Int64
	var failed atomic.Int64
	start := time.Now()
	var wg sync.WaitGroup
	wg.Add(concurrency)

	for i := 0; i < concurrency; i++ {
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), hold+30*time.Second)
			defer cancel()

			req, err := http.NewRequestWithContext(ctx, http.MethodPost, bed.GatewayURL+"/v1/chat/completions", bytes.NewReader(body))
			if err != nil {
				failed.Add(1)
				return
			}
			req.Header.Set("Authorization", "Bearer "+bed.GatewayKey)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Agent-Id", "perf-agent")
			req.Header.Set("X-Session-Id", fmt.Sprintf("session-%d", time.Now().UnixNano()))

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				failed.Add(1)
				return
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				failed.Add(1)
				return
			}

			scanner := bufio.NewScanner(resp.Body)
			done := false
			for scanner.Scan() {
				if strings.Contains(scanner.Text(), "[DONE]") {
					done = true
					break
				}
			}
			if done && scanner.Err() == nil {
				success.Add(1)
			} else {
				failed.Add(1)
			}
		}()
	}

	wg.Wait()

	var maxActive int64
	for _, mock := range bed.MockChannels {
		if v := mock.MaxConnections(); v > maxActive {
			maxActive = v
		}
	}

	return SSEConcurrencyResult{
		TargetConcurrency: concurrency,
		Success:           int(success.Load()),
		Failed:            int(failed.Load()),
		MaxUpstreamActive: maxActive,
		Elapsed:           time.Since(start),
	}
}

func probeSSEConcurrency(t reporter, bed *Bed, start, step, max int, hold time.Duration, minSuccessRate float64) SSEConcurrencyResult {
	best := SSEConcurrencyResult{}
	for c := start; c <= max; c += step {
		result := RunSSEConcurrency(bed, c, hold)
		rate := float64(result.Success) / float64(result.TargetConcurrency)
		t.Logf("sse concurrency=%d success=%d failed=%d upstream_max_active=%d elapsed=%s success_rate=%.1f%%",
			result.TargetConcurrency, result.Success, result.Failed, result.MaxUpstreamActive, result.Elapsed, rate*100)

		if rate >= minSuccessRate {
			best = result
			continue
		}
		break
	}
	return best
}
