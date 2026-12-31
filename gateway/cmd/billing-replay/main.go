// Command billing-replay validates a closed gateway log and optionally resends
// failed, billable events to Kafka. Retrying a partial replay preserves event IDs.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"strings"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/billing"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
)

func main() {
	path := flag.String("file", "", "closed gateway JSON log")
	send := flag.Bool("send", false, "publish validated events to the configured billing topic")
	timeout := flag.Duration("timeout", 15*time.Second, "per-event Kafka timeout")
	flag.Parse()
	if *path == "" || *timeout <= 0 || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*path, *send, *timeout); err != nil {
		log.Fatal(err)
	}
}

func run(path string, send bool, timeout time.Duration) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return err
	}
	if !stat.Mode().IsRegular() {
		return errors.New("expected a regular file")
	}
	// Validate the whole input before sending. Never include subsequently appended lines.
	section := func() io.Reader { return io.NewSectionReader(f, 0, stat.Size()) }
	ctx := context.Background()
	n, err := replay(ctx, section(), nil, timeout)
	if err != nil {
		return err
	}
	fmt.Printf("eligible=%d\n", n)
	if !send || n == 0 {
		return nil
	}
	cfg := billing.LoadConfigFromEnv()
	if !cfg.Enabled {
		return errors.New("Kafka billing is disabled")
	}
	sink, err := billing.NewKafkaProducer(cfg)
	if err != nil {
		return err
	}
	sent, err := replay(ctx, section(), sink, timeout)
	fmt.Printf("published=%d topic=%s\n", sent, cfg.Topic)
	return errors.Join(err, sink.Close())
}

type logRow struct {
	Stage     string `json:"stage"`
	Message   string `json:"msg"`
	State     string `json:"billing_state"`
	EventID   string `json:"event_id"`
	RequestID string `json:"request_id"`
	Payload   string `json:"payload"`
}

func replay(ctx context.Context, src io.Reader, target billing.Producer, timeout time.Duration) (int, error) {
	scan := bufio.NewScanner(src)
	scan.Buffer(nil, 4<<20)
	count := 0
	for line := 1; scan.Scan(); line++ {
		raw := bytes.TrimSpace(scan.Bytes())
		// Skip plain-text startup messages.
		if len(raw) == 0 || raw[0] != '{' {
			continue
		}
		var row logRow
		if err := json.Unmarshal(raw, &row); err != nil {
			return count, fmt.Errorf("line %d: %w", line, err)
		}
		if row.Stage != observability.StageBilling || (row.Message != billing.ReplayDropped && row.Message != billing.ReplayFailed) || row.State == billing.BillingStatePendingReconcile {
			continue
		}
		// Null/missing integer fields leave existing Go values untouched.
		// Start below zero so only explicit counts (including zero) pass.
		e := billing.Event{
			PromptTokens: -1, CompletionTokens: -1, TotalTokens: -1,
			PromptCacheHitTokens: -1, PromptCacheMissTokens: -1, PromptCacheWriteTokens: -1,
		}
		if err := json.Unmarshal([]byte(row.Payload), &e); err != nil {
			return count, fmt.Errorf("line %d: %w", line, err)
		}
		if e.EventID != row.EventID || e.RequestID != row.RequestID || e.BillingState != row.State || !eligible(e) {
			return count, fmt.Errorf("line %d: incomplete or inconsistent billing record", line)
		}
		if target != nil {
			call, cancel := context.WithTimeout(ctx, timeout)
			err := target.Produce(call, e)
			cancel()
			if err != nil {
				return count, fmt.Errorf("line %d: %w", line, err)
			}
		}
		count++
	}
	return count, scan.Err()
}

func eligible(e billing.Event) bool {
	if e.BillingState != billing.BillingStateReadyForBilling || e.UsageStatus != "known" || !e.ResponseComplete || !e.UsageDetailComplete {
		return false
	}
	if e.EventID == "" || e.RequestID == "" || e.TraceID == "" || e.ModelName == "" || e.TenantID <= 0 || e.APIKeyID <= 0 || e.ChannelID <= 0 || e.Timestamp <= 0 {
		return false
	}
	switch strings.ToUpper(e.BillingScope) {
	case "TENANT":
	case "USER":
		if e.UserID <= 0 {
			return false
		}
	default:
		return false
	}
	if e.PromptTokens < 0 || e.CompletionTokens < 0 || e.PromptTokens > math.MaxInt32-e.CompletionTokens || e.PromptTokens+e.CompletionTokens != e.TotalTokens {
		return false
	}
	left := e.PromptTokens
	for _, v := range []int{e.PromptCacheHitTokens, e.PromptCacheMissTokens, e.PromptCacheWriteTokens} {
		if v < 0 || v > left {
			return false
		}
		left -= v
	}
	return true
}
