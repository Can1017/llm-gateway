package ratelimit

import (
	"encoding/json"
	"math"
	"unicode"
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
// Prompt tokens use DeepSeek-style character weights; output uses max_tokens (or default).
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

	var total float64
	for _, raw := range messages {
		var msg tokenEstimateMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			total += estimateTextTokenWeight(string(raw))
			continue
		}
		total += estimateContentTokenWeight(msg.Content)
	}
	return ceilTokenEstimate(total)
}

func estimateContentTokenWeight(content json.RawMessage) float64 {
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
			return estimateTextTokenWeight(text)
		}
	case '[':
		var parts []json.RawMessage
		if err := json.Unmarshal(trimmed, &parts); err == nil {
			var total float64
			for _, part := range parts {
				total += estimateContentPartTokenWeight(part)
			}
			return total
		}
	}
	return estimateTextTokenWeight(string(trimmed))
}

func estimateContentPartTokenWeight(part json.RawMessage) float64 {
	var block contentPart
	if err := json.Unmarshal(part, &block); err == nil && block.Text != "" {
		return estimateTextTokenWeight(block.Text)
	}
	return estimateTextTokenWeight(string(part))
}

// estimateTextTokenWeight applies DeepSeek public guidance for TPM pre-reservation:
//   - ~0.3 token per English letter
//   - ~0.6 token per Chinese character
//   - digits/symbols/whitespace: 1 token each (conservative pre-deduct)
func estimateTextTokenWeight(text string) float64 {
	if text == "" {
		return 0
	}
	var total float64
	for _, r := range text {
		total += runeTokenWeight(r)
	}
	return total
}

func runeTokenWeight(r rune) float64 {
	if isChineseCharacter(r) {
		return 0.6
	}
	if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
		return 0.3
	}
	return 1.0
}

func isChineseCharacter(r rune) bool {
	return unicode.Is(unicode.Han, r)
}

func ceilTokenEstimate(weight float64) int {
	if weight <= 0 {
		return 1
	}
	return int(math.Ceil(weight))
}

func estimateOutputTokens(maxTokens *int) int {
	if maxTokens != nil && *maxTokens > 0 {
		return *maxTokens
	}
	return DefaultEstimatedOutputTokens
}
