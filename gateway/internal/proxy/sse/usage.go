package sse

import (
	"encoding/json"
	"math"
)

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
	tokenUsageStats
	TTFBMs             int64
	UsageKnown         bool
	SawInvalidUsage    bool
	Committed          bool
	ResponseComplete   bool
	UpstreamAccepted   bool
	UpstreamStatusCode int
	UpstreamRequestID  string
}

// Null usage on an intermediate streaming chunk is not a reading. A later
// non-null report supersedes earlier ones, including when it is malformed.
func (s *attemptStats) captureUsage(payload string) {
	usage, ok := parseUsageFromSSEPayload(payload)
	if !ok {
		var chunk struct {
			Usage *json.RawMessage `json:"usage"`
		}
		if json.Unmarshal([]byte(payload), &chunk) != nil || chunk.Usage != nil {
			s.SawInvalidUsage = true
		}
		return
	}
	s.tokenUsageStats = usage
	s.UsageKnown = true
	s.SawInvalidUsage = false
}

func (s *Stats) applyAttemptStats(attempt *attemptStats) {
	s.Committed = attempt.Committed
	s.ResponseComplete = attempt.ResponseComplete
	s.UsageDetailComplete = attempt.DetailComplete
	s.PromptTokens = attempt.PromptTokens
	s.CompletionTokens = attempt.CompletionTokens
	s.TotalTokens = attempt.TotalTokens
	s.PromptCacheHitTokens = attempt.PromptCacheHitTokens
	s.PromptCacheMissTokens = attempt.PromptCacheMissTokens
	s.PromptCacheWriteTokens = attempt.PromptCacheWriteTokens
}

// A provider may expose the same count under multiple names. An explicit
// zero is a value too, so conflicting aliases cannot be resolved by priority.
func cacheCount(fields ...*int) (int, bool) {
	var count *int
	for _, field := range fields {
		if field == nil {
			continue
		}
		if count != nil && *count != *field {
			return *count, false
		}
		count = field
	}
	if count == nil {
		return 0, true
	}
	return *count, true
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
		if p != nil && *p < 0 {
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

	// The billing consumer stores counts as signed 32-bit integers. Check
	// before adding, including when the provider omits the total.
	if prompt > math.MaxInt32-completion {
		return tokenUsageStats{}, false
	}
	switch {
	case hasTotal:
		total = *u.TotalTokens
		if total > math.MaxInt32 || total < prompt+completion || (hasPrompt && hasCompletion && total != prompt+completion) {
			return tokenUsageStats{}, false
		}
	case hasPrompt && hasCompletion:
		total = prompt + completion
	default:
		return tokenUsageStats{}, false
	}

	hit, hitOK := cacheCount(u.PromptCacheHitTokens, u.CacheReadInputTokens, cachedTokensPtr)
	write, writeOK := cacheCount(u.PromptCacheWriteTokens, u.CacheCreationInputTokens)
	usage := tokenUsageStats{
		PromptTokens:           prompt,
		CompletionTokens:       completion,
		TotalTokens:            total,
		PromptCacheHitTokens:   hit,
		PromptCacheWriteTokens: write,
	}
	if u.PromptCacheMissTokens != nil {
		usage.PromptCacheMissTokens = *u.PromptCacheMissTokens
	}

	// For Chat Completions cache categories are parts of the prompt. A
	// trusted total still reconciles TPM when the price breakdown is unsafe.
	if !hitOK || !writeOK || hit > prompt || write > prompt-hit || usage.PromptCacheMissTokens > prompt-hit-write {
		return usage, true
	}
	usage.DetailComplete = hasPrompt && hasCompletion
	if u.PromptCacheMissTokens == nil && (hit > 0 || write > 0) {
		usage.PromptCacheMissTokens = prompt - hit - write
	}

	return usage, true
}

func captureUsageFromLine(line string, stats *attemptStats) {
	payload, ok := extractSSEDataPayload(line)
	if !ok || !containsUsageField(payload) {
		return
	}

	stats.captureUsage(payload)
}
