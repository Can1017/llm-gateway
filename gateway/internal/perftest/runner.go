package perftest

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type reporter interface {
	bedReporter
	Logf(format string, args ...any)
}

// RunSSEConcurrencyCLI executes the SSE concurrency probe (for cmd/perftest).
func RunSSEConcurrencyCLI(t reporter) {
	runSSEConcurrencyProbe(t)
}

// RunFailoverCLI executes failover scenarios.
func RunFailoverCLI(t reporter) {
	runFailoverSlowFirstChunk(t)
	runFailoverHTTP503(t)
}

// RunRoutingCLI executes routing affinity, distribution, and micro-benchmarks.
func RunRoutingCLI(t reporter) {
	runRoutingAffinity(t)
	runWeightedDistribution(t)
	runHashKeyExtractPerformance(t)
	runHashRingLookupPerformance(t)
}

func runSSEConcurrencyProbe(t reporter) {
	start := envInt("PERF_SSE_START", 50)
	step := envInt("PERF_SSE_STEP", 50)
	max := envInt("PERF_SSE_MAX", 500)
	holdMs := envInt("PERF_SSE_HOLD_MS", 3000)

	mocks := []*MockUpstream{
		NewMockUpstream(MockBehaviorOK),
		NewMockUpstream(MockBehaviorOK),
	}
	bed := NewBedForReporter(t, mocks, WithFirstChunkTimeoutMs(3000))

	best := probeSSEConcurrency(t, bed, start, step, max, time.Duration(holdMs)*time.Millisecond, 0.99)
	if best.TargetConcurrency == 0 {
		t.Fatalf("no successful concurrency level found")
	}
	fmt.Printf("RESULT sse_max_concurrency=%d success=%d failed=%d upstream_peak=%d elapsed=%s\n",
		best.TargetConcurrency, best.Success, best.Failed, best.MaxUpstreamActive, best.Elapsed)
}

func shortenMockStreams(mocks []*MockUpstream) {
	for _, mock := range mocks {
		mock.StreamHold = 200 * time.Millisecond
		mock.ChunkInterval = 50 * time.Millisecond
	}
}

func runFailoverSlowFirstChunk(t reporter) {
	primary := NewMockUpstream(MockBehaviorSlowFirstChunk)
	fallback := NewMockUpstream(MockBehaviorOK)
	shortenMockStreams([]*MockUpstream{fallback})
	bed := NewBedForReporter(t, []*MockUpstream{primary, fallback}, WithFirstChunkTimeoutMs(500))
	assertFailover(t, primary, fallback, RunFailover(bed, testCapabilityName), "slow first chunk")
}

func runFailoverHTTP503(t reporter) {
	primary := NewMockUpstream(MockBehaviorHTTP503)
	fallback := NewMockUpstream(MockBehaviorOK)
	shortenMockStreams([]*MockUpstream{fallback})
	bed := NewBedForReporter(t, []*MockUpstream{primary, fallback}, WithFirstChunkTimeoutMs(3000))
	assertFailover(t, primary, fallback, RunFailover(bed, testCapabilityName), "http 503")
}

func assertFailover(t reporter, primary, fallback *MockUpstream, result FailoverResult, label string) {
	if result.StatusCode != 200 {
		t.Fatalf("%s: status = %d, want 200", label, result.StatusCode)
	}
	if !result.BodyContainsOK {
		t.Fatalf("%s: response body missing streamed content", label)
	}
	if fallback.RequestCount() == 0 {
		t.Fatalf("%s: expected successful failover to secondary channel", label)
	}
	t.Logf("%s failover: ch%d=%d attempts, ch%d=%d attempts",
		label, primary.ChannelID(), primary.RequestCount(), fallback.ChannelID(), fallback.RequestCount())
}

func runRoutingAffinity(t reporter) {
	mocks := []*MockUpstream{NewMockUpstream(MockBehaviorOK), NewMockUpstream(MockBehaviorOK)}
	shortenMockStreams(mocks)
	bed := NewBedForReporter(t, mocks, WithChannelWeights(15, 10))
	hits := runSequentialRouting(bed, testCapabilityName, "agent-affinity", "session-fixed", 30)
	result := affinityFromHits(hits, 30)
	t.Logf("affinity hits: %+v dominant_share=%.1f%%", result.ChannelHits, result.DominantShare*100)
	if result.DominantShare < 0.99 {
		t.Fatalf("dominant share = %.2f%%, want >= 99%%", result.DominantShare*100)
	}
}

func runWeightedDistribution(t reporter) {
	weights := []int{15, 10}
	mocks := []*MockUpstream{NewMockUpstream(MockBehaviorOK), NewMockUpstream(MockBehaviorOK)}
	bed := NewBedForReporter(t, mocks, WithChannelWeights(weights...))
	result := RunRouterWeightedDistribution(bed, testCapabilityName, 200, weights)
	t.Logf("distribution observed=%v expected=%v max_deviation=%.1f%%",
		result.Observed, result.ExpectedPct, result.MaxDeviation)
	if result.MaxDeviation > 10 {
		t.Fatalf("max deviation %.1f%% exceeds 10%% tolerance", result.MaxDeviation)
	}
}

func runHashKeyExtractPerformance(t reporter) {
	body := defaultStreamBody(testCapabilityName)
	req, _ := httpNewRequest(body)
	req.Header.Set("X-Agent-Id", "perf-agent")
	req.Header.Set("X-Session-Id", "session-perf")

	start := time.Now()
	const iterations = 10_000
	for i := 0; i < iterations; i++ {
		_ = extractHashKey(req, body)
	}
	avg := time.Since(start) / iterations
	t.Logf("hash key extract avg=%s (%dns)", avg, avg.Nanoseconds())
	if avg > 50*time.Microsecond {
		t.Fatalf("hash key extract avg %s exceeds 50µs budget", avg)
	}
}

func runHashRingLookupPerformance(t reporter) {
	mocks := []*MockUpstream{NewMockUpstream(MockBehaviorOK), NewMockUpstream(MockBehaviorOK)}
	bed := NewBedForReporter(t, mocks, WithChannelWeights(15, 10))
	hashKey := extractHashKey(nil, defaultStreamBody(testCapabilityName))

	start := time.Now()
	const iterations = 10_000
	for i := 0; i < iterations; i++ {
		_, _, err := bed.ChannelRouter.Route(contextBackground(), routeRequest(hashKey))
		if err != nil {
			t.Fatalf("Route: %v", err)
		}
	}
	avg := time.Since(start) / iterations
	t.Logf("capability route avg=%s (%dns)", avg, avg.Nanoseconds())
	if avg > 50*time.Microsecond {
		t.Fatalf("capability route avg %s exceeds 50µs budget", avg)
	}
}

func envInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}
