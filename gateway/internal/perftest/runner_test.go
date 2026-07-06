package perftest_test

import (
	"testing"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/perftest"
)

func TestRunnerEntrypoints(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping perf scenarios in -short mode")
	}
	perftest.RunRoutingCLI(t)
	perftest.RunFailoverCLI(t)
}

func TestSSEConcurrentConnections(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping SSE concurrency load test in -short mode")
	}
	perftest.RunSSEConcurrencyCLI(t)
}
