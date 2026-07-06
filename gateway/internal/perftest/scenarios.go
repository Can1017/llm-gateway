package perftest

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

// FailoverResult captures end-to-end failover behavior through the Gateway HTTP stack.
type FailoverResult struct {
	StatusCode     int
	BodyContainsOK bool
}

// RunFailover sends one streaming request when upstream mocks are configured for failure.
func RunFailover(bed *Bed, capabilityName string) FailoverResult {
	body := defaultStreamBody(capabilityName)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, bed.GatewayURL+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return FailoverResult{StatusCode: -1}
	}
	req.Header.Set("Authorization", "Bearer "+bed.GatewayKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Agent-Id", "failover-agent")
	req.Header.Set("X-Session-Id", "failover-session")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return FailoverResult{StatusCode: -1}
	}
	defer resp.Body.Close()

	result := FailoverResult{StatusCode: resp.StatusCode}
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.Contains(line, `"content":"ok"`) || strings.Contains(line, `"content":"."`) {
			result.BodyContainsOK = true
		}
	}
	return result
}

// RoutingAffinityResult measures sticky routing for a fixed agent/session.
type RoutingAffinityResult struct {
	TotalRequests int
	ChannelHits   map[int64]int
	DominantShare float64
}

func runSequentialRouting(bed *Bed, capabilityName, agentID, sessionID string, total int) map[int64]int {
	body := defaultStreamBody(capabilityName)
	hits := make(map[int64]int)

	for i := 0; i < total; i++ {
		before := snapshotCounts(bed.MockChannels)
		req, _ := http.NewRequest(http.MethodPost, bed.GatewayURL+"/v1/chat/completions", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+bed.GatewayKey)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Agent-Id", agentID)
		req.Header.Set("X-Session-Id", sessionID)

		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			if resp != nil {
				resp.Body.Close()
			}
			continue
		}
		_ = readUntilDone(resp.Body)
		resp.Body.Close()

		after := snapshotCounts(bed.MockChannels)
		for idx, mock := range bed.MockChannels {
			if after[idx] > before[idx] {
				hits[mock.ChannelID()]++
			}
		}
	}
	return hits
}

func readUntilDone(r io.Reader) error {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		if strings.Contains(scanner.Text(), "[DONE]") {
			return nil
		}
	}
	return scanner.Err()
}

func snapshotCounts(mocks []*MockUpstream) []int64 {
	out := make([]int64, len(mocks))
	for i, mock := range mocks {
		out[i] = mock.RequestCount()
	}
	return out
}

func affinityFromHits(hits map[int64]int, total int) RoutingAffinityResult {
	maxHits := 0
	for _, count := range hits {
		if count > maxHits {
			maxHits = count
		}
	}
	share := 0.0
	if total > 0 {
		share = float64(maxHits) / float64(total)
	}
	return RoutingAffinityResult{
		TotalRequests: total,
		ChannelHits:   hits,
		DominantShare: share,
	}
}

// DistributionResult compares observed vs expected channel share for varied sessions.
type DistributionResult struct {
	Total        int
	Observed     map[int64]int
	ExpectedPct  map[int64]float64
	MaxDeviation float64
}

// RunRouterWeightedDistribution measures channel share via ChannelRouter.Route (no HTTP stack).
func RunRouterWeightedDistribution(bed *Bed, capabilityName string, total int, weights []int) DistributionResult {
	sum := 0
	for _, w := range weights {
		sum += w
	}
	expected := make(map[int64]float64, len(weights))
	for i, w := range weights {
		expected[int64(i+1)] = float64(w) / float64(sum) * 100
	}

	body := defaultStreamBody(capabilityName)
	hits := make(map[int64]int)
	for i := 0; i < total; i++ {
		req, _ := httpNewRequest(body)
		req.Header.Set("X-Agent-Id", "dist-agent")
		req.Header.Set("X-Session-Id", fmt.Sprintf("session-%d", i))
		hashKey := extractHashKey(req, body)
		_, route, err := bed.ChannelRouter.Route(contextBackground(), router.Request{
			GatewayModelName: capabilityName,
			HashKey:          hashKey,
		})
		if err != nil {
			continue
		}
		hits[route.ChannelID]++
	}

	maxDev := 0.0
	for channelID, expPct := range expected {
		obsPct := float64(hits[channelID]) / float64(total) * 100
		dev := math.Abs(obsPct - expPct)
		if dev > maxDev {
			maxDev = dev
		}
	}

	return DistributionResult{
		Total:        total,
		Observed:     hits,
		ExpectedPct:  expected,
		MaxDeviation: maxDev,
	}
}

func RunWeightedDistribution(bed *Bed, capabilityName string, total int, weights []int) DistributionResult {
	sum := 0
	for _, w := range weights {
		sum += w
	}
	expected := make(map[int64]float64, len(weights))
	for i, w := range weights {
		expected[int64(i+1)] = float64(w) / float64(sum) * 100
	}

	hits := make(map[int64]int)
	for i := 0; i < total; i++ {
		sessionID := fmt.Sprintf("session-%d", i)
		before := snapshotCounts(bed.MockChannels)
		body := defaultStreamBody(capabilityName)
		req, _ := http.NewRequest(http.MethodPost, bed.GatewayURL+"/v1/chat/completions", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+bed.GatewayKey)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Agent-Id", "dist-agent")
		req.Header.Set("X-Session-Id", sessionID)

		resp, err := http.DefaultClient.Do(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			if resp != nil {
				resp.Body.Close()
			}
			continue
		}
		_ = readUntilDone(resp.Body)
		resp.Body.Close()

		after := snapshotCounts(bed.MockChannels)
		for idx, mock := range bed.MockChannels {
			if after[idx] > before[idx] {
				hits[mock.ChannelID()]++
			}
		}
	}

	maxDev := 0.0
	for channelID, expPct := range expected {
		obsPct := float64(hits[channelID]) / float64(total) * 100
		dev := math.Abs(obsPct - expPct)
		if dev > maxDev {
			maxDev = dev
		}
	}

	return DistributionResult{
		Total:        total,
		Observed:     hits,
		ExpectedPct:  expected,
		MaxDeviation: maxDev,
	}
}

func extractHashKey(req *http.Request, body []byte) string {
	return router.ExtractHashKey(req, body, 1)
}

func httpNewRequest(body []byte) (*http.Request, error) {
	return http.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
}

func contextBackground() context.Context {
	return context.Background()
}

func routeRequest(hashKey string) router.Request {
	return router.Request{
		GatewayModelName: testCapabilityName,
		HashKey:          hashKey,
	}
}
