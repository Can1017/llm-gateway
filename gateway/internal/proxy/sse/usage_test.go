package sse

import "testing"

func TestParseUsageFromSSEPayloadDeepSeek(t *testing.T) {
	payload := `{"usage":{"prompt_tokens":120,"completion_tokens":30,"total_tokens":150,"prompt_cache_hit_tokens":80,"prompt_cache_miss_tokens":40,"prompt_cache_write_tokens":0}}`

	usage, ok := parseUsageFromSSEPayload(payload)
	if !ok {
		t.Fatal("parseUsageFromSSEPayload returned false")
	}
	if usage.PromptCacheHitTokens != 80 || usage.PromptCacheMissTokens != 40 || usage.PromptCacheWriteTokens != 0 {
		t.Fatalf("usage = %+v", usage)
	}
}

func TestParseUsageFromSSEPayloadOpenAI(t *testing.T) {
	payload := `{"usage":{"prompt_tokens":100,"completion_tokens":20,"total_tokens":120,"prompt_tokens_details":{"cached_tokens":60}}}`

	usage, ok := parseUsageFromSSEPayload(payload)
	if !ok {
		t.Fatal("parseUsageFromSSEPayload returned false")
	}
	if usage.PromptCacheHitTokens != 60 {
		t.Fatalf("PromptCacheHitTokens = %d, want 60", usage.PromptCacheHitTokens)
	}
	if usage.PromptCacheMissTokens != 40 {
		t.Fatalf("PromptCacheMissTokens = %d, want 40", usage.PromptCacheMissTokens)
	}
}

func TestParseUsageFromSSEPayloadAnthropic(t *testing.T) {
	payload := `{"usage":{"prompt_tokens":90,"completion_tokens":10,"total_tokens":100,"cache_read_input_tokens":50,"cache_creation_input_tokens":20}}`

	usage, ok := parseUsageFromSSEPayload(payload)
	if !ok {
		t.Fatal("parseUsageFromSSEPayload returned false")
	}
	if usage.PromptCacheHitTokens != 50 || usage.PromptCacheWriteTokens != 20 || usage.PromptCacheMissTokens != 20 {
		t.Fatalf("usage = %+v", usage)
	}
}

func TestParseUsageFromSSEPayloadMissingCacheFields(t *testing.T) {
	payload := `{"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`

	usage, ok := parseUsageFromSSEPayload(payload)
	if !ok {
		t.Fatal("parseUsageFromSSEPayload returned false")
	}
	if usage.PromptCacheHitTokens != 0 || usage.PromptCacheMissTokens != 0 || usage.PromptCacheWriteTokens != 0 {
		t.Fatalf("usage = %+v", usage)
	}
}

func TestCaptureUsageFromLineUpdatesAttemptStats(t *testing.T) {
	stats := &attemptStats{}
	captureUsageFromLine(`data: {"usage":{"prompt_tokens":12,"completion_tokens":3,"total_tokens":15,"prompt_cache_hit_tokens":7,"prompt_cache_miss_tokens":5}}`, stats)

	if !stats.UsageKnown || stats.PromptCacheHitTokens != 7 || stats.PromptCacheMissTokens != 5 || stats.TotalTokens != 15 {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestParseUsageExplicitZeroVsMissing(t *testing.T) {
	zero, ok := parseUsageFromSSEPayload(`{"usage":{"prompt_tokens":0,"completion_tokens":0,"total_tokens":0}}`)
	if !ok || zero.TotalTokens != 0 || !zero.DetailComplete {
		t.Fatalf("explicit zero usage should be known & detail-complete, got ok=%t usage=%+v", ok, zero)
	}
	for _, invalid := range []string{
		`{"choices":[]}`,
		`{"usage":null}`,
		`{"usage":{}}`,
		`{"usage":{"total_tokens":null}}`,
		`{"usage":{"total_tokens":-5}}`,
		`{"usage":{"prompt_tokens":20}}`,
		`{"usage":{"prompt_tokens":20,"completion_tokens":10,"total_tokens":15}}`,
	} {
		if got, ok := parseUsageFromSSEPayload(invalid); ok {
			t.Fatalf("invalid payload %s must return false, got %+v", invalid, got)
		}
	}
	summed, ok := parseUsageFromSSEPayload(`{"usage":{"prompt_tokens":12,"completion_tokens":5}}`)
	if !ok || summed.TotalTokens != 17 || !summed.DetailComplete {
		t.Fatalf("expected prompt+completion sum=17, got ok=%t usage=%+v", ok, summed)
	}
	totalOnly, ok := parseUsageFromSSEPayload(`{"usage":{"total_tokens":25}}`)
	if !ok || totalOnly.TotalTokens != 25 || totalOnly.DetailComplete {
		t.Fatalf("expected total-only known with DetailComplete=false, got ok=%t usage=%+v", ok, totalOnly)
	}

	// Invalid usage frame must never overwrite an earlier valid reading.
	stats := &attemptStats{}
	captureUsageFromLine(`data: {"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`, stats)
	captureUsageFromLine(`data: {"usage":{"total_tokens":-5}}`, stats)
	if !stats.UsageKnown || stats.TotalTokens != 15 || !stats.SawInvalidUsage {
		t.Fatalf("valid usage overwritten by invalid frame: %+v", stats)
	}
}

func TestUsageRejectsContradictoryTotals(t *testing.T) {
	for _, payload := range []string{
		`{"usage":{"prompt_tokens":20,"completion_tokens":5,"total_tokens":30}}`,
		`{"usage":{"prompt_tokens":20,"total_tokens":19}}`,
		`{"usage":{"completion_tokens":5,"total_tokens":4}}`,
		`{"usage":{"prompt_tokens":9223372036854775807,"completion_tokens":1}}`,
	} {
		if u, ok := parseUsageFromSSEPayload(payload); ok {
			t.Errorf("contradictory total accepted: %s -> %+v", payload, u)
		}
	}
}

func TestCacheBreakdownCannotInflateBillableInput(t *testing.T) {
	for _, tc := range []struct {
		fields   string
		complete bool
	}{
		{`"prompt_tokens_details":{"cached_tokens":21}`, false},
		{`"prompt_cache_hit_tokens":16,"prompt_cache_miss_tokens":12`, false},
		{`"cache_read_input_tokens":12,"cache_creation_input_tokens":9`, false},
		{`"prompt_cache_miss_tokens":9223372036854775807,"prompt_cache_hit_tokens":1`, false},
		{`"prompt_cache_hit_tokens":1,"prompt_tokens_details":{"cached_tokens":21}`, false},
		{`"prompt_cache_hit_tokens":0,"cache_read_input_tokens":3`, false},
		{`"prompt_cache_write_tokens":2,"cache_creation_input_tokens":3`, false},
		{`"prompt_cache_hit_tokens":16,"prompt_cache_miss_tokens":3,"prompt_cache_write_tokens":1`, true},
		{`"prompt_cache_hit_tokens":20,"prompt_tokens_details":{"cached_tokens":20}`, true},
		{`"prompt_cache_hit_tokens":5,"prompt_cache_miss_tokens":2`, true},
	} {
		u, ok := parseUsageFromSSEPayload(`{"usage":{"prompt_tokens":20,"completion_tokens":5,"total_tokens":25,` + tc.fields + `}}`)
		if !ok || u.TotalTokens != 25 || u.DetailComplete != tc.complete {
			t.Errorf("cache fields %s: ok=%t usage=%+v", tc.fields, ok, u)
		}
	}
}
