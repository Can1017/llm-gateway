package sse

import "encoding/json"

type tokenUsageStats struct {
	PromptTokens           int
	CompletionTokens       int
	TotalTokens            int
	PromptCacheHitTokens   int
	PromptCacheMissTokens  int
	PromptCacheWriteTokens int
}

type attemptStats struct {
	TTFBMs                 int64
	PromptTokens           int
	CompletionTokens       int
	TotalTokens            int
	PromptCacheHitTokens   int
	PromptCacheMissTokens  int
	PromptCacheWriteTokens int
	UpstreamStatusCode     int
}

func (s *attemptStats) applyUsage(usage tokenUsageStats) {
	if !usage.hasAnyTokenData() {
		return
	}
	s.PromptTokens = usage.PromptTokens
	s.CompletionTokens = usage.CompletionTokens
	s.TotalTokens = usage.TotalTokens
	s.PromptCacheHitTokens = usage.PromptCacheHitTokens
	s.PromptCacheMissTokens = usage.PromptCacheMissTokens
	s.PromptCacheWriteTokens = usage.PromptCacheWriteTokens
}

func (s *Stats) applyAttemptStats(attempt *attemptStats) {
	s.PromptTokens = attempt.PromptTokens
	s.CompletionTokens = attempt.CompletionTokens
	s.TotalTokens = attempt.TotalTokens
	s.PromptCacheHitTokens = attempt.PromptCacheHitTokens
	s.PromptCacheMissTokens = attempt.PromptCacheMissTokens
	s.PromptCacheWriteTokens = attempt.PromptCacheWriteTokens
}

func (u tokenUsageStats) hasAnyTokenData() bool {
	return u.PromptTokens > 0 ||
		u.CompletionTokens > 0 ||
		u.TotalTokens > 0 ||
		u.PromptCacheHitTokens > 0 ||
		u.PromptCacheMissTokens > 0 ||
		u.PromptCacheWriteTokens > 0
}

func parseUsageFromSSEPayload(payload string) (tokenUsageStats, bool) {
	var chunk struct {
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`

			PromptCacheHitTokens   int `json:"prompt_cache_hit_tokens"`
			PromptCacheMissTokens  int `json:"prompt_cache_miss_tokens"`
			PromptCacheWriteTokens int `json:"prompt_cache_write_tokens"`

			CacheReadInputTokens     int `json:"cache_read_input_tokens"`
			CacheCreationInputTokens int `json:"cache_creation_input_tokens"`

			PromptTokensDetails struct {
				CachedTokens int `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
		} `json:"usage"`
	}
	if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
		return tokenUsageStats{}, false
	}

	usage := tokenUsageStats{
		PromptTokens:           chunk.Usage.PromptTokens,
		CompletionTokens:       chunk.Usage.CompletionTokens,
		TotalTokens:            chunk.Usage.TotalTokens,
		PromptCacheHitTokens:   chunk.Usage.PromptCacheHitTokens,
		PromptCacheMissTokens:  chunk.Usage.PromptCacheMissTokens,
		PromptCacheWriteTokens: chunk.Usage.PromptCacheWriteTokens,
	}

	if usage.PromptCacheHitTokens == 0 {
		switch {
		case chunk.Usage.CacheReadInputTokens > 0:
			usage.PromptCacheHitTokens = chunk.Usage.CacheReadInputTokens
		case chunk.Usage.PromptTokensDetails.CachedTokens > 0:
			usage.PromptCacheHitTokens = chunk.Usage.PromptTokensDetails.CachedTokens
		}
	}
	if usage.PromptCacheWriteTokens == 0 && chunk.Usage.CacheCreationInputTokens > 0 {
		usage.PromptCacheWriteTokens = chunk.Usage.CacheCreationInputTokens
	}
	if usage.PromptCacheMissTokens == 0 &&
		usage.PromptTokens > 0 &&
		(usage.PromptCacheHitTokens > 0 || usage.PromptCacheWriteTokens > 0) &&
		usage.PromptCacheHitTokens+usage.PromptCacheWriteTokens < usage.PromptTokens {
		usage.PromptCacheMissTokens = usage.PromptTokens - usage.PromptCacheHitTokens - usage.PromptCacheWriteTokens
	}

	return usage, usage.hasAnyTokenData()
}

func captureUsageFromLine(line string, stats *attemptStats) {
	payload, ok := extractSSEDataPayload(line)
	if !ok || !containsUsageField(payload) {
		return
	}

	usage, ok := parseUsageFromSSEPayload(payload)
	if !ok {
		return
	}
	stats.applyUsage(usage)
}
