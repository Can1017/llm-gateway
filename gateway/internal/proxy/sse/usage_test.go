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

	if stats.PromptCacheHitTokens != 7 || stats.PromptCacheMissTokens != 5 || stats.TotalTokens != 15 {
		t.Fatalf("stats = %+v", stats)
	}
}
