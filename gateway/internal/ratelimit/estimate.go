package ratelimit

import (
	"encoding/json"
	"unicode/utf8"
)

const DefaultEstimatedOutputTokens = 4096

type tokenEstimateMessage struct {
	Content json.RawMessage `json:"content"`
}

type contentPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// EstimateRequestTokens reserves TPM for prompt + expected completion before upstream call.
// Prompt tokens are estimated from message text; output uses max_tokens (or default 1024).
func EstimateRequestTokens(messages []json.RawMessage, maxTokens *int) int {
	prompt := estimatePromptTokens(messages)
	output := estimateOutputTokens(maxTokens)
	total := prompt + output
	if total < 1 {
		return 1
	}
	return total
}

func estimatePromptTokens(messages []json.RawMessage) int {
	if len(messages) == 0 {
		return 1
	}

	charCount := 0
	for _, raw := range messages {
		var msg tokenEstimateMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			charCount += len(raw)
			continue
		}
		charCount += estimateContentChars(msg.Content)
	}
	return charsToEstimatedTokens(charCount)
}

func estimateContentChars(content json.RawMessage) int {
	if len(content) == 0 {
		return 0
	}

	trimmed := content
	for len(trimmed) > 0 && (trimmed[0] == ' ' || trimmed[0] == '\n' || trimmed[0] == '\t') {
		trimmed = trimmed[1:]
	}
	if len(trimmed) == 0 {
		return 0
	}

	switch trimmed[0] {
	case '"':
		var text string
		if err := json.Unmarshal(trimmed, &text); err == nil {
			return utf8.RuneCountInString(text)
		}
	case '[':
		var parts []json.RawMessage
		if err := json.Unmarshal(trimmed, &parts); err == nil {
			total := 0
			for _, part := range parts {
				total += estimateContentPartChars(part)
			}
			return total
		}
	}
	return len(trimmed)
}

func estimateContentPartChars(part json.RawMessage) int {
	var block contentPart
	if err := json.Unmarshal(part, &block); err == nil && block.Text != "" {
		return utf8.RuneCountInString(block.Text)
	}
	return len(part)
}

func charsToEstimatedTokens(charCount int) int {
	if charCount <= 0 {
		return 1
	}
	// Fast heuristic: ~3 UTF-8 runes per token for mixed CN/EN prompt text.
	return (charCount + 2) / 3
}

func estimateOutputTokens(maxTokens *int) int {
	if maxTokens != nil && *maxTokens > 0 {
		return *maxTokens
	}
	return DefaultEstimatedOutputTokens
}
