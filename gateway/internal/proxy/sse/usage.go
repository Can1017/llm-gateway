package sse

import "encoding/json"

const (
	UsageStatusKnown      = "known"
	UsageStatusUnknown    = "unknown"
	UsageStatusNotStarted = "not_started"

	UsageReasonProviderReported   = "provider_reported"
	UsageReasonMissingUsage       = "missing_usage"
	UsageReasonInvalidUsage       = "invalid_usage"
	UsageReasonStreamInterrupted  = "stream_interrupted"
	UsageReasonClientDisconnected = "client_disconnected"
	UsageReasonUpstreamTimeout    = "upstream_timeout"
	UsageReasonEmptyStream        = "empty_stream"
	UsageReasonUpstreamFailed     = "upstream_failed"
)

type tokenUsageStats struct {
	PromptTokens           int
	CompletionTokens       int
	TotalTokens            int
	PromptCacheHitTokens   int
	PromptCacheMissTokens  int
	PromptCacheWriteTokens int
	DetailComplete         bool
}

type attemptStats struct {
	TTFBMs                 int64
	UsageKnown             bool
	UsageDetailComplete    bool
	SawInvalidUsage        bool
	Committed              bool
	ResponseComplete       bool
	UpstreamAccepted       bool
	PromptTokens           int
	CompletionTokens       int
	TotalTokens            int
	PromptCacheHitTokens   int
	PromptCacheMissTokens  int
	PromptCacheWriteTokens int
	UpstreamStatusCode     int
	UpstreamRequestID      string
}

func (s *attemptStats) applyUsage(usage tokenUsageStats) {
	s.UsageKnown = true
	s.UsageDetailComplete = usage.DetailComplete
	s.PromptTokens = usage.PromptTokens
	s.CompletionTokens = usage.CompletionTokens
	s.TotalTokens = usage.TotalTokens
	s.PromptCacheHitTokens = usage.PromptCacheHitTokens
	s.PromptCacheMissTokens = usage.PromptCacheMissTokens
	s.PromptCacheWriteTokens = usage.PromptCacheWriteTokens
}

func (s *Stats) applyAttemptStats(attempt *attemptStats) {
	s.Committed = attempt.Committed
	s.ResponseComplete = attempt.ResponseComplete
	s.UsageDetailComplete = attempt.UsageDetailComplete
	s.PromptTokens = attempt.PromptTokens
	s.CompletionTokens = attempt.CompletionTokens
	s.TotalTokens = attempt.TotalTokens
	s.PromptCacheHitTokens = attempt.PromptCacheHitTokens
	s.PromptCacheMissTokens = attempt.PromptCacheMissTokens
	s.PromptCacheWriteTokens = attempt.PromptCacheWriteTokens
}

func isNegativeIntPtr(v *int) bool {
	return v != nil && *v < 0
}

func parseUsageFromSSEPayload(payload string) (tokenUsageStats, bool) {
	var chunk struct {
		Usage *struct {
			PromptTokens     *int `json:"prompt_tokens"`
			CompletionTokens *int `json:"completion_tokens"`
			TotalTokens      *int `json:"total_tokens"`

			PromptCacheHitTokens   *int `json:"prompt_cache_hit_tokens"`
			PromptCacheMissTokens  *int `json:"prompt_cache_miss_tokens"`
			PromptCacheWriteTokens *int `json:"prompt_cache_write_tokens"`

			CacheReadInputTokens     *int `json:"cache_read_input_tokens"`
			CacheCreationInputTokens *int `json:"cache_creation_input_tokens"`

			PromptTokensDetails *struct {
				CachedTokens *int `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
		} `json:"usage"`
	}
	if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
		return tokenUsageStats{}, false
	}
	if chunk.Usage == nil {
		return tokenUsageStats{}, false
	}

	u := chunk.Usage
	var cachedTokensPtr *int
	if u.PromptTokensDetails != nil {
		cachedTokensPtr = u.PromptTokensDetails.CachedTokens
	}
	for _, p := range []*int{
		u.PromptTokens,
		u.CompletionTokens,
		u.TotalTokens,
		u.PromptCacheHitTokens,
		u.PromptCacheMissTokens,
		u.PromptCacheWriteTokens,
		u.CacheReadInputTokens,
		u.CacheCreationInputTokens,
		cachedTokensPtr,
	} {
		if isNegativeIntPtr(p) {
			return tokenUsageStats{}, false
		}
	}

	hasPrompt := u.PromptTokens != nil
	hasCompletion := u.CompletionTokens != nil
	hasTotal := u.TotalTokens != nil

	var prompt, completion, total int
	if hasPrompt {
		prompt = *u.PromptTokens
	}
	if hasCompletion {
		completion = *u.CompletionTokens
	}

	switch {
	case hasTotal:
		total = *u.TotalTokens
		if hasPrompt && hasCompletion && total < prompt+completion {
			return tokenUsageStats{}, false
		}
	case hasPrompt && hasCompletion:
		total = prompt + completion
	default:
		// Reject empty {}, {"total_tokens": null}, or partial {"prompt_tokens": 20}.
		return tokenUsageStats{}, false
	}

	usage := tokenUsageStats{
		PromptTokens:     prompt,
		CompletionTokens: completion,
		TotalTokens:      total,
		DetailComplete:   hasPrompt && hasCompletion,
	}
	if u.PromptCacheHitTokens != nil {
		usage.PromptCacheHitTokens = *u.PromptCacheHitTokens
	}
	if u.PromptCacheMissTokens != nil {
		usage.PromptCacheMissTokens = *u.PromptCacheMissTokens
	}
	if u.PromptCacheWriteTokens != nil {
		usage.PromptCacheWriteTokens = *u.PromptCacheWriteTokens
	}

	if usage.PromptCacheHitTokens == 0 {
		switch {
		case u.CacheReadInputTokens != nil && *u.CacheReadInputTokens > 0:
			usage.PromptCacheHitTokens = *u.CacheReadInputTokens
		case cachedTokensPtr != nil && *cachedTokensPtr > 0:
			usage.PromptCacheHitTokens = *cachedTokensPtr
		}
	}
	if usage.PromptCacheWriteTokens == 0 && u.CacheCreationInputTokens != nil && *u.CacheCreationInputTokens > 0 {
		usage.PromptCacheWriteTokens = *u.CacheCreationInputTokens
	}
	if usage.PromptCacheMissTokens == 0 &&
		usage.PromptTokens > 0 &&
		(usage.PromptCacheHitTokens > 0 || usage.PromptCacheWriteTokens > 0) &&
		usage.PromptCacheHitTokens+usage.PromptCacheWriteTokens < usage.PromptTokens {
		usage.PromptCacheMissTokens = usage.PromptTokens - usage.PromptCacheHitTokens - usage.PromptCacheWriteTokens
	}

	return usage, true
}

func captureUsageFromLine(line string, stats *attemptStats) {
	payload, ok := extractSSEDataPayload(line)
	if !ok || !containsUsageField(payload) {
		return
	}

	usage, ok := parseUsageFromSSEPayload(payload)
	if !ok {
		stats.SawInvalidUsage = true
		return
	}
	stats.applyUsage(usage)
}
