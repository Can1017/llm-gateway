package loadtest

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Config controls a live Gateway SSE load run.
type Config struct {
	GatewayURL     string
	APIKey         string
	Concurrency    int
	RequestTimeout time.Duration
	Body           []byte
	AgentID        string
	SessionPrefix  string
}

// RequestOutcome captures one streaming request result.
type RequestOutcome struct {
	Index      int
	OK         bool
	StatusCode int
	Error      string
	TraceID    string
	SessionID  string
	StartedAt  time.Time
	TTFB       time.Duration
	Duration   time.Duration
	Bytes      int64
	Chunks     int
}

// Summary aggregates outcomes for reporting.
type Summary struct {
	Config          Config
	StartedAt       time.Time
	FinishedAt      time.Time
	Outcomes        []RequestOutcome
	Success         int
	Failed          int
	StatusHistogram map[int]int
	ErrorSamples    map[string]int
}

// Run launches concurrent SSE requests against a live Gateway.
func Run(ctx context.Context, cfg Config) Summary {
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 1
	}
	if len(cfg.Body) == 0 {
		cfg.Body = append([]byte(nil), defaultBodyJSON...)
	}
	if cfg.AgentID == "" {
		cfg.AgentID = "sse-loadtest"
	}
	if cfg.SessionPrefix == "" {
		cfg.SessionPrefix = "sse-loadtest"
	}
	if cfg.RequestTimeout <= 0 {
		cfg.RequestTimeout = 3 * time.Minute
	}

	client := &http.Client{
		Timeout: cfg.RequestTimeout,
		Transport: &http.Transport{
			MaxConnsPerHost:     cfg.Concurrency,
			MaxIdleConns:        cfg.Concurrency,
			MaxIdleConnsPerHost: cfg.Concurrency,
			DisableCompression:  true,
			ForceAttemptHTTP2:   false,
		},
	}

	startedAt := time.Now()
	outcomes := make([]RequestOutcome, cfg.Concurrency)
	var wg sync.WaitGroup
	wg.Add(cfg.Concurrency)

	for i := 0; i < cfg.Concurrency; i++ {
		idx := i
		go func() {
			defer wg.Done()
			outcomes[idx] = runOne(ctx, client, cfg, idx)
		}()
	}

	wg.Wait()

	summary := Summary{
		Config:          cfg,
		StartedAt:       startedAt,
		FinishedAt:      time.Now(),
		Outcomes:        outcomes,
		StatusHistogram: make(map[int]int),
		ErrorSamples:    make(map[string]int),
	}
	for _, outcome := range outcomes {
		if outcome.OK {
			summary.Success++
			continue
		}
		summary.Failed++
		summary.StatusHistogram[outcome.StatusCode]++
		key := outcome.Error
		if key == "" {
			key = fmt.Sprintf("http_%d", outcome.StatusCode)
		}
		summary.ErrorSamples[key]++
	}
	return summary
}

func runOne(ctx context.Context, client *http.Client, cfg Config, index int) RequestOutcome {
	startedAt := time.Now()
	outcome := RequestOutcome{
		Index:     index,
		StartedAt: startedAt,
		SessionID: fmt.Sprintf("%s-%d-%d", cfg.SessionPrefix, index, startedAt.UnixNano()),
	}
	body := append([]byte(nil), cfg.Body...)

	reqCtx, cancel := context.WithTimeout(ctx, cfg.RequestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(
		reqCtx,
		http.MethodPost,
		strings.TrimRight(cfg.GatewayURL, "/")+"/v1/chat/completions",
		bytes.NewReader(body),
	)
	if err != nil {
		outcome.Error = err.Error()
		return outcome
	}
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("X-Agent-Id", cfg.AgentID)
	req.Header.Set("X-Session-Id", outcome.SessionID)

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		outcome.Error = err.Error()
		outcome.Duration = time.Since(start)
		return outcome
	}
	defer resp.Body.Close()

	outcome.TraceID = strings.TrimSpace(resp.Header.Get("X-Trace-Id"))
	outcome.StatusCode = resp.StatusCode
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		outcome.Error = strings.TrimSpace(string(msg))
		outcome.Duration = time.Since(start)
		return outcome
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	firstChunk := true
	done := false

	for scanner.Scan() {
		line := scanner.Text()
		if firstChunk {
			outcome.TTFB = time.Since(start)
			firstChunk = false
		}
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "data:") {
			outcome.Chunks++
			payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			outcome.Bytes += int64(len(line) + 1)
			if payload == "[DONE]" {
				done = true
				break
			}
		}
	}

	outcome.Duration = time.Since(start)
	if err := scanner.Err(); err != nil {
		outcome.Error = err.Error()
		return outcome
	}
	if !done {
		outcome.Error = "stream ended without [DONE]"
		return outcome
	}

	outcome.OK = true
	return outcome
}

// LoadBody reads request JSON from a file or returns the embedded default.
func LoadBody(path string) ([]byte, error) {
	if strings.TrimSpace(path) == "" {
		return append([]byte(nil), defaultBodyJSON...), nil
	}
	return osReadFile(path)
}

// OverrideModel replaces the "model" field in a JSON object body.
func OverrideModel(body []byte, model string) ([]byte, error) {
	model = strings.TrimSpace(model)
	if model == "" {
		return body, nil
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("parse body json: %w", err)
	}
	payload["model"] = model
	return json.Marshal(payload)
}

func osReadFile(path string) ([]byte, error) {
	return readFile(path)
}
