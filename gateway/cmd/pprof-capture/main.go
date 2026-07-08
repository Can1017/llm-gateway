// Command pprof-capture runs sse-loadtest while collecting Gateway pprof profiles.
//
// Prerequisites:
//
//	Start Gateway with pprof enabled:
//	  set GATEWAY_PPROF_ADDR=:6060
//	  go run ./cmd/gateway
//
// Capture during load test:
//
//	go run ./cmd/pprof-capture -pprof http://127.0.0.1:6060 -api-key sk-xxx -concurrency 100 -cpu-seconds 30 -out ./profiles
//
// Analyze:
//
//	go tool pprof -http=:8081 ./profiles/cpu.prof
//	go tool pprof -http=:8082 ./profiles/heap.prof
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/loadtest"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/profiling"
)

func main() {
	pprofBase := flag.String("pprof", envOr("GATEWAY_PPROF_URL", "http://127.0.0.1:6060"), "Gateway pprof base URL")
	outDir := flag.String("out", "./profiles", "Directory to write profile files")
	cpuSeconds := flag.Int("cpu-seconds", 30, "CPU profile duration (should cover the load test)")

	gatewayURL := flag.String("gateway", envOr("GATEWAY_URL", "http://127.0.0.1:8080"), "Gateway base URL")
	apiKey := flag.String("api-key", envOr("GATEWAY_API_KEY", ""), "Gateway API key")
	concurrency := flag.Int("concurrency", 20, "Concurrent SSE requests")
	timeoutSec := flag.Int("timeout", 180, "Per-request timeout in seconds")
	bodyFile := flag.String("body-file", "", "Path to chat/completions JSON body")
	model := flag.String("model", "", "Override model field in request body")
	agentID := flag.String("agent-id", "sse-loadtest", "X-Agent-Id header")
	sessionPrefix := flag.String("session-prefix", "sse-loadtest", "X-Session-Id prefix")
	jsonOut := flag.String("json-out", "", "Optional load test JSON report path")
	failuresOut := flag.String("failures-out", "", "Optional path to write failed request details (JSON); defaults to {out}/failures.json when failures occur")
	flag.Parse()

	if strings.TrimSpace(*apiKey) == "" {
		fmt.Fprintln(os.Stderr, "missing API key: set -api-key or GATEWAY_API_KEY")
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var summary loadtest.Summary
	captureErr := profiling.CaptureDuring(ctx, profiling.CaptureOptions{
		BaseURL:    strings.TrimSpace(*pprofBase),
		OutputDir:  strings.TrimSpace(*outDir),
		CPUSeconds: *cpuSeconds,
	}, func(runCtx context.Context) error {
		fmt.Printf("Starting SSE load test with pprof capture: gateway=%s concurrency=%d cpu=%ds out=%s\n",
			cfg.GatewayURL, cfg.Concurrency, *cpuSeconds, *outDir)
		summary = loadtest.Run(runCtx, cfg)
		loadtest.PrintReport(os.Stdout, summary)
		if strings.TrimSpace(*jsonOut) != "" {
			file, err := os.Create(*jsonOut)
			if err != nil {
				return err
			}
			defer file.Close()
			if err := loadtest.PrintJSONReport(file, summary); err != nil {
				return err
			}
		}
		if summary.Failed > 0 {
			failuresPath := strings.TrimSpace(*failuresOut)
			if failuresPath == "" {
				failuresPath = filepath.Join(strings.TrimSpace(*outDir), "failures.json")
			}
			file, err := os.Create(failuresPath)
			if err != nil {
				return err
			}
			defer file.Close()
			if err := loadtest.WriteFailuresReport(file, summary); err != nil {
				return err
			}
			fmt.Printf("Failed request details written to %s\n", failuresPath)
		}
		if summary.Failed > 0 {
			return fmt.Errorf("load test had %d failures", summary.Failed)
		}
		return nil
	})
	if captureErr != nil {
		fmt.Fprintf(os.Stderr, "capture failed: %v\n", captureErr)
		os.Exit(1)
	}

	fmt.Printf("\nProfiles saved under %s\n", *outDir)
	fmt.Println("Analyze with:")
	fmt.Printf("  go tool pprof -http=:8081 %s/cpu.prof\n", filepathClean(*outDir))
	fmt.Printf("  go tool pprof -http=:8082 %s/heap.prof\n", filepathClean(*outDir))
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func filepathClean(path string) string {
	return strings.ReplaceAll(path, "\\", "/")
}
