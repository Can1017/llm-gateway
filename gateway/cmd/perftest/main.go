// Command perftest runs Phase 2.6 Gateway performance scenarios with mock upstreams.
//
// Usage:
//
//	go run ./cmd/perftest -scenario=all
//	go run ./cmd/perftest -scenario=sse -sse-max=500
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/perftest"
)

type cliReporter struct {
	failed   bool
	cleanups []func()
}

func (t *cliReporter) Helper() {}

func (t *cliReporter) Logf(format string, args ...any) {
	fmt.Printf(format+"\n", args...)
}

func (t *cliReporter) Fatalf(format string, args ...any) {
	t.failed = true
	fmt.Printf("FAIL: "+format+"\n", args...)
}

func (t *cliReporter) Cleanup(fn func()) {
	t.cleanups = append(t.cleanups, fn)
}

func (t *cliReporter) close() {
	for i := len(t.cleanups) - 1; i >= 0; i-- {
		t.cleanups[i]()
	}
}

func main() {
	scenario := flag.String("scenario", "all", "sse | failover | routing | all")
	sseStart := flag.Int("sse-start", 50, "SSE concurrency probe start")
	sseStep := flag.Int("sse-step", 50, "SSE concurrency probe step")
	sseMax := flag.Int("sse-max", 500, "SSE concurrency probe max")
	sseHoldMs := flag.Int("sse-hold-ms", 3000, "mock upstream stream hold duration")
	flag.Parse()

	_ = os.Setenv("PERF_SSE_START", fmt.Sprintf("%d", *sseStart))
	_ = os.Setenv("PERF_SSE_STEP", fmt.Sprintf("%d", *sseStep))
	_ = os.Setenv("PERF_SSE_MAX", fmt.Sprintf("%d", *sseMax))
	_ = os.Setenv("PERF_SSE_HOLD_MS", fmt.Sprintf("%d", *sseHoldMs))

	run := func(name string, fn func(r *cliReporter)) {
		fmt.Printf("\n==> %s\n", name)
		reporter := &cliReporter{}
		fn(reporter)
		reporter.close()
		if reporter.failed {
			os.Exit(1)
		}
	}

	switch *scenario {
	case "sse":
		run("SSE concurrency", func(r *cliReporter) { perftest.RunSSEConcurrencyCLI(r) })
	case "failover":
		run("Failover", func(r *cliReporter) { perftest.RunFailoverCLI(r) })
	case "routing":
		run("Routing", func(r *cliReporter) { perftest.RunRoutingCLI(r) })
	case "all":
		run("Routing", func(r *cliReporter) { perftest.RunRoutingCLI(r) })
		run("Failover", func(r *cliReporter) { perftest.RunFailoverCLI(r) })
		run("SSE concurrency", func(r *cliReporter) { perftest.RunSSEConcurrencyCLI(r) })
	default:
		fmt.Fprintf(os.Stderr, "unknown scenario %q\n", *scenario)
		os.Exit(2)
	}

	fmt.Println("\nperftest completed")
}
