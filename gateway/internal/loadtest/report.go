package loadtest

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

// PrintReport writes a human-readable summary.
func PrintReport(w io.Writer, summary Summary) {
	elapsed := summary.FinishedAt.Sub(summary.StartedAt)
	total := summary.Success + summary.Failed
	successRate := 0.0
	if total > 0 {
		successRate = float64(summary.Success) / float64(total) * 100
	}

	fmt.Fprintf(w, "\n=== Gateway SSE Load Test ===\n")
	fmt.Fprintf(w, "Gateway URL     : %s\n", summary.Config.GatewayURL)
	fmt.Fprintf(w, "Concurrency     : %d\n", summary.Config.Concurrency)
	fmt.Fprintf(w, "Request timeout : %s\n", summary.Config.RequestTimeout)
	fmt.Fprintf(w, "Wall elapsed    : %s\n", elapsed)
	fmt.Fprintf(w, "Success         : %d\n", summary.Success)
	fmt.Fprintf(w, "Failed          : %d\n", summary.Failed)
	fmt.Fprintf(w, "Success rate    : %.2f%%\n", successRate)
	if elapsed > 0 {
		fmt.Fprintf(w, "Throughput      : %.2f req/s\n", float64(total)/elapsed.Seconds())
	}

	if summary.Failed > 0 {
		fmt.Fprintf(w, "\nStatus codes (failed):\n")
		for code, count := range summary.StatusHistogram {
			fmt.Fprintf(w, "  %d -> %d\n", code, count)
		}
		if len(summary.ErrorSamples) > 0 {
			fmt.Fprintf(w, "\nError samples:\n")
			for msg, count := range summary.ErrorSamples {
				fmt.Fprintf(w, "  [%d] %s\n", count, truncate(msg, 160))
			}
		}
		printFailedRequests(w, summary)
	}

	okOutcomes := make([]RequestOutcome, 0, summary.Success)
	for _, outcome := range summary.Outcomes {
		if outcome.OK {
			okOutcomes = append(okOutcomes, outcome)
		}
	}
	if len(okOutcomes) == 0 {
		fmt.Fprintln(w, "\nNo successful requests; latency stats skipped.")
		return
	}

	ttfb := durations(okOutcomes, func(o RequestOutcome) time.Duration { return o.TTFB })
	totalDur := durations(okOutcomes, func(o RequestOutcome) time.Duration { return o.Duration })
	bytesRead := int64s(okOutcomes, func(o RequestOutcome) int64 { return o.Bytes })
	chunks := int64s(okOutcomes, func(o RequestOutcome) int64 { return int64(o.Chunks) })

	fmt.Fprintf(w, "\nLatency (successful requests):\n")
	printLatencyStats(w, "TTFB", ttfb)
	printLatencyStats(w, "Total stream", totalDur)
	fmt.Fprintf(w, "\nPayload:\n")
	printInt64Stats(w, "Bytes received", bytesRead)
	printInt64Stats(w, "SSE data chunks", chunks)
}

// PrintJSONReport writes machine-readable results.
func PrintJSONReport(w io.Writer, summary Summary) error {
	type jsonReport struct {
		GatewayURL      string                `json:"gatewayUrl"`
		Concurrency     int                   `json:"concurrency"`
		RequestTimeout  string                `json:"requestTimeout"`
		WallElapsed     string                `json:"wallElapsed"`
		Success         int                   `json:"success"`
		Failed          int                   `json:"failed"`
		SuccessRatePct  float64               `json:"successRatePct"`
		ThroughputRPS   float64               `json:"throughputRps"`
		StatusHistogram map[int]int           `json:"statusHistogram,omitempty"`
		ErrorSamples    map[string]int        `json:"errorSamples,omitempty"`
		FailedRequests  []failedRequestRecord `json:"failedRequests,omitempty"`
		TTFB            latencyStats          `json:"ttfb,omitempty"`
		StreamDuration  latencyStats          `json:"streamDuration,omitempty"`
	}

	elapsed := summary.FinishedAt.Sub(summary.StartedAt)
	total := summary.Success + summary.Failed
	successRate := 0.0
	throughput := 0.0
	if total > 0 {
		successRate = float64(summary.Success) / float64(total) * 100
	}
	if elapsed > 0 {
		throughput = float64(total) / elapsed.Seconds()
	}

	okOutcomes := make([]RequestOutcome, 0, summary.Success)
	for _, outcome := range summary.Outcomes {
		if outcome.OK {
			okOutcomes = append(okOutcomes, outcome)
		}
	}

	out := jsonReport{
		GatewayURL:      summary.Config.GatewayURL,
		Concurrency:     summary.Config.Concurrency,
		RequestTimeout:  summary.Config.RequestTimeout.String(),
		WallElapsed:     elapsed.String(),
		Success:         summary.Success,
		Failed:          summary.Failed,
		SuccessRatePct:  successRate,
		ThroughputRPS:   throughput,
		StatusHistogram: summary.StatusHistogram,
		ErrorSamples:    summary.ErrorSamples,
		FailedRequests:  toFailedRequests(summary),
	}
	if len(okOutcomes) > 0 {
		out.TTFB = toLatencyStats(durations(okOutcomes, func(o RequestOutcome) time.Duration { return o.TTFB }))
		out.StreamDuration = toLatencyStats(durations(okOutcomes, func(o RequestOutcome) time.Duration { return o.Duration }))
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// WriteFailuresReport writes only failed requests for post-run correlation.
func WriteFailuresReport(w io.Writer, summary Summary) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(toFailedRequests(summary))
}

func printFailedRequests(w io.Writer, summary Summary) {
	failures := collectFailedOutcomes(summary)
	if len(failures) == 0 {
		return
	}
	sort.Slice(failures, func(i, j int) bool { return failures[i].Index < failures[j].Index })

	fmt.Fprintf(w, "\nFailed requests (use traceId in Gateway logs / Admin request-logs):\n")
	for _, outcome := range failures {
		trace := outcome.TraceID
		if trace == "" {
			trace = "-"
		}
		fmt.Fprintf(w,
			"  [worker=%d] HTTP %d traceId=%s sessionId=%s duration=%s\n    %s\n",
			outcome.Index,
			outcome.StatusCode,
			trace,
			outcome.SessionID,
			outcome.Duration.Round(time.Millisecond),
			truncate(outcome.Error, 240),
		)
	}
}

func collectFailedOutcomes(summary Summary) []RequestOutcome {
	out := make([]RequestOutcome, 0, summary.Failed)
	for _, outcome := range summary.Outcomes {
		if !outcome.OK {
			out = append(out, outcome)
		}
	}
	return out
}

func toFailedRequests(summary Summary) []failedRequestRecord {
	failures := collectFailedOutcomes(summary)
	sort.Slice(failures, func(i, j int) bool { return failures[i].Index < failures[j].Index })

	out := make([]failedRequestRecord, len(failures))
	for i, outcome := range failures {
		out[i].Index = outcome.Index
		out[i].StatusCode = outcome.StatusCode
		out[i].TraceID = outcome.TraceID
		out[i].SessionID = outcome.SessionID
		if !outcome.StartedAt.IsZero() {
			out[i].StartedAt = outcome.StartedAt.UTC().Format(time.RFC3339Nano)
		}
		if outcome.Duration > 0 {
			out[i].Duration = outcome.Duration.String()
		}
		out[i].Error = outcome.Error
	}
	return out
}

type latencyStats struct {
	Min time.Duration `json:"min"`
	P50 time.Duration `json:"p50"`
	P95 time.Duration `json:"p95"`
	P99 time.Duration `json:"p99"`
	Max time.Duration `json:"max"`
	Avg time.Duration `json:"avg"`
}

type failedRequestRecord struct {
	Index      int    `json:"index"`
	StatusCode int    `json:"statusCode"`
	TraceID    string `json:"traceId,omitempty"`
	SessionID  string `json:"sessionId,omitempty"`
	StartedAt  string `json:"startedAt,omitempty"`
	Duration   string `json:"duration,omitempty"`
	Error      string `json:"error,omitempty"`
}

func toLatencyStats(values []time.Duration) latencyStats {
	if len(values) == 0 {
		return latencyStats{}
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	sum := time.Duration(0)
	for _, v := range values {
		sum += v
	}
	return latencyStats{
		Min: values[0],
		P50: percentile(values, 0.50),
		P95: percentile(values, 0.95),
		P99: percentile(values, 0.99),
		Max: values[len(values)-1],
		Avg: sum / time.Duration(len(values)),
	}
}

func durations(items []RequestOutcome, pick func(RequestOutcome) time.Duration) []time.Duration {
	out := make([]time.Duration, len(items))
	for i, item := range items {
		out[i] = pick(item)
	}
	return out
}

func int64s(items []RequestOutcome, pick func(RequestOutcome) int64) []int64 {
	out := make([]int64, len(items))
	for i, item := range items {
		out[i] = pick(item)
	}
	return out
}

func printLatencyStats(w io.Writer, label string, values []time.Duration) {
	if len(values) == 0 {
		return
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	sum := time.Duration(0)
	for _, v := range values {
		sum += v
	}
	avg := sum / time.Duration(len(values))
	fmt.Fprintf(w, "  %-14s min=%s p50=%s p95=%s p99=%s max=%s avg=%s\n",
		label+":",
		values[0],
		percentile(values, 0.50),
		percentile(values, 0.95),
		percentile(values, 0.99),
		values[len(values)-1],
		avg,
	)
}

func printInt64Stats(w io.Writer, label string, values []int64) {
	if len(values) == 0 {
		return
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	sum := int64(0)
	for _, v := range values {
		sum += v
	}
	avg := float64(sum) / float64(len(values))
	fmt.Fprintf(w, "  %-14s min=%d p50=%d p95=%d p99=%d max=%d avg=%.1f\n",
		label+":",
		values[0],
		percentileInt64(values, 0.50),
		percentileInt64(values, 0.95),
		percentileInt64(values, 0.99),
		values[len(values)-1],
		avg,
	)
}

func percentile(values []time.Duration, p float64) time.Duration {
	if len(values) == 0 {
		return 0
	}
	idx := int(float64(len(values)-1) * p)
	if idx < 0 {
		idx = 0
	}
	if idx >= len(values) {
		idx = len(values) - 1
	}
	return values[idx]
}

func percentileInt64(values []int64, p float64) int64 {
	if len(values) == 0 {
		return 0
	}
	idx := int(float64(len(values)-1) * p)
	if idx < 0 {
		idx = 0
	}
	if idx >= len(values) {
		idx = len(values) - 1
	}
	return values[idx]
}

func truncate(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
