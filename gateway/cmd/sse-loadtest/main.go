// Command sse-loadtest runs concurrent SSE requests against a live Gateway.
//
// Usage:
//
//	go run ./cmd/sse-loadtest -gateway http://localhost:8080 -api-key sk-xxx -concurrency 20
//	go run ./cmd/sse-loadtest -body-file ./my_request.json -concurrency 50 -json-out result.json
//
// Environment:
//
//	GATEWAY_URL, GATEWAY_API_KEY
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/loadtest"
)

func main() {
	gatewayURL := flag.String("gateway", envOr("GATEWAY_URL", "http://localhost:8080"), "Gateway base URL")
	apiKey := flag.String("api-key", envOr("GATEWAY_API_KEY", ""), "Gateway API key (Bearer token)")
	concurrency := flag.Int("concurrency", 10, "Number of concurrent SSE requests")
	timeoutSec := flag.Int("timeout", 180, "Per-request timeout in seconds")
	bodyFile := flag.String("body-file", "", "Path to chat/completions JSON body (default: embedded sample)")
	model := flag.String("model", "", "Override model field in request body")
	agentID := flag.String("agent-id", "sse-loadtest", "X-Agent-Id header value")
	sessionPrefix := flag.String("session-prefix", "sse-loadtest", "Prefix for unique X-Session-Id values")
	jsonOut := flag.String("json-out", "", "Optional path to write JSON report")
	failuresOut := flag.String("failures-out", "", "Optional path to write failed request details (JSON)")
	flag.Parse()

	if strings.TrimSpace(*apiKey) == "" {
		fmt.Fprintln(os.Stderr, "missing API key: set -api-key or GATEWAY_API_KEY")
		os.Exit(2)
	}
	if *concurrency <= 0 {
		fmt.Fprintln(os.Stderr, "-concurrency must be > 0")
		os.Exit(2)
	}

	body, err := loadtest.LoadBody(*bodyFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load body: %v\n", err)
		os.Exit(1)
	}
	body, err = loadtest.OverrideModel(body, *model)
	if err != nil {
		fmt.Fprintf(os.Stderr, "override model: %v\n", err)
		os.Exit(1)
	}

	cfg := loadtest.Config{
		GatewayURL:     strings.TrimSpace(*gatewayURL),
		APIKey:         strings.TrimSpace(*apiKey),
		Concurrency:    *concurrency,
		RequestTimeout: time.Duration(*timeoutSec) * time.Second,
		Body:           body,
		AgentID:        strings.TrimSpace(*agentID),
		SessionPrefix:  strings.TrimSpace(*sessionPrefix),
	}

	fmt.Printf("Starting SSE load test: gateway=%s concurrency=%d timeout=%s\n",
		cfg.GatewayURL, cfg.Concurrency, cfg.RequestTimeout)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	summary := loadtest.Run(ctx, cfg)
	loadtest.PrintReport(os.Stdout, summary)

	if strings.TrimSpace(*jsonOut) != "" {
		file, err := os.Create(*jsonOut)
		if err != nil {
			fmt.Fprintf(os.Stderr, "create json-out: %v\n", err)
			os.Exit(1)
		}
		defer file.Close()
		if err := loadtest.PrintJSONReport(file, summary); err != nil {
			fmt.Fprintf(os.Stderr, "write json-out: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("\nJSON report written to %s\n", *jsonOut)
	}
	if strings.TrimSpace(*failuresOut) != "" && summary.Failed > 0 {
		file, err := os.Create(*failuresOut)
		if err != nil {
			fmt.Fprintf(os.Stderr, "create failures-out: %v\n", err)
			os.Exit(1)
		}
		defer file.Close()
		if err := loadtest.WriteFailuresReport(file, summary); err != nil {
			fmt.Fprintf(os.Stderr, "write failures-out: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Failed request details written to %s\n", *failuresOut)
	}

	if summary.Failed > 0 {
		os.Exit(1)
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
