package ratelimit

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	DefaultEstimatedOutputTokens = 4096

	// maxSafeEstimatedTokens prevents extreme max_tokens or huge inputs from overflowing
	// signed int arithmetic and collapsing the reservation to 1.
	maxSafeEstimatedTokens = math.MaxInt32

	// Single-pass JSON scanner weights (in milli-tokens per character) for top-level `tools`
	// definitions. These replace naive 1.0-per-symbol weights on compacted JSON, which
	// over-estimate tool schemas by ~1.85x due to braces, quotes, commas, and spaces.
	// toolBaseOverheadTokens is a small empirical project constant (not an official OpenAI
	// Cookbook universal constant; Cookbook Section 7 uses per-model per-function overheads
	// plus a +12 block wrapper and property/enum rules).
	toolBaseOverheadTokens = 9
	toolWeightSyntaxMilli  = 250 // JSON structural chars: { } [ ] : , " and literals outside strings
	toolWeightAlphaMilli   = 250 // ASCII letters (~4 chars/token)
	toolWeightHanMilli     = 650 // CJK Han characters (between DeepSeek 0.6 and Qwen ~0.7–1.0)
	toolWeightDigitMilli   = 700 // Digits often split into short BPE tokens
	toolWeightSpaceMilli   = 150 // Whitespace inside strings merges into neighboring words in BPE
	toolWeightPunctMilli   = 700 // Punctuation/regex/URL symbols inside strings
	toolWeightOtherMilli   = 800 // Other non-ASCII Unicode characters
)

// TokenEstimateInput holds request fields used for pre-call TPM reservation.
type TokenEstimateInput struct {
	Messages  []json.RawMessage
	Tools     json.RawMessage
	MaxTokens *int
}

// TokenEstimateBreakdown exposes each component of the pre-call TPM reservation for observability.
type TokenEstimateBreakdown struct {
	PromptTokens int
	ToolTokens   int
	OutputTokens int
	TotalTokens  int
}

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
	return EstimateRequestTokensBreakdown(TokenEstimateInput{
		Messages:  messages,
		MaxTokens: maxTokens,
	}).TotalTokens
}

// EstimateRequestTokensWithTools reserves TPM for messages, top-level tool definitions,
// and expected completion tokens.
func EstimateRequestTokensWithTools(messages []json.RawMessage, tools json.RawMessage, maxTokens *int) int {
	return EstimateRequestTokensBreakdown(TokenEstimateInput{
		Messages:  messages,
		Tools:     tools,
		MaxTokens: maxTokens,
	}).TotalTokens
}

// EstimateRequestTokensBreakdown returns the prompt, tool, output, and total reservation estimates.
// Empty/null/[] tools contribute 0 tokens so no-tool requests remain identical to EstimateRequestTokens.
func EstimateRequestTokensBreakdown(input TokenEstimateInput) TokenEstimateBreakdown {
	prompt := estimatePromptTokens(input.Messages)
	toolTok := estimateToolsTokens(input.Tools)
	output := estimateOutputTokens(input.MaxTokens)
	total := safeAddTokens(safeAddTokens(prompt, toolTok), output)
	if total < 1 {
		total = 1
	}
	return TokenEstimateBreakdown{
		PromptTokens: prompt,
		ToolTokens:   toolTok,
		OutputTokens: output,
		TotalTokens:  total,
	}
}

func safeAddTokens(a, b int) int {
	if a < 0 {
		a = 0
	}
	if b < 0 {
		b = 0
	}
	if a > maxSafeEstimatedTokens-b {
		return maxSafeEstimatedTokens
	}
	return a + b
}

// estimateToolsTokens estimates token overhead for top-level OpenAI `tools` JSON in a single
// allocation-free pass. Unquoted JSON whitespace is skipped (pretty-print invariant), and
// character weights accumulate commutatively as integers (object key-order invariant).
func estimateToolsTokens(tools json.RawMessage) int {
	trimmed := bytes.TrimSpace(tools)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return 0
	}
	if isEmptyJSONArray(trimmed) {
		return 0
	}

	var milli int64
	const maxMilli = int64(maxSafeEstimatedTokens) * 1000
	addMilli := func(w int64) {
		if milli >= maxMilli-w {
			milli = maxMilli
			return
		}
		milli += w
	}

	n := len(trimmed)
	for i := 0; i < n; {
		c := trimmed[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			i++
			continue
		}
		if c == '"' {
			addMilli(toolWeightSyntaxMilli)
			i++
			for i < n {
				b := trimmed[i]
				if b == '"' {
					addMilli(toolWeightSyntaxMilli)
					i++
					break
				}
				if b == '\\' && i+1 < n {
					r, advance := decodeJSONEscape(trimmed, i)
					addMilli(toolStringRuneWeightMilli(r))
					i += advance
					continue
				}
				if b < utf8.RuneSelf {
					addMilli(toolStringRuneWeightMilli(rune(b)))
					i++
					continue
				}
				r, size := utf8.DecodeRune(trimmed[i:])
				addMilli(toolStringRuneWeightMilli(r))
				i += size
			}
			continue
		}
		if c < utf8.RuneSelf {
			addMilli(toolWeightSyntaxMilli)
			i++
			continue
		}
		_, size := utf8.DecodeRune(trimmed[i:])
		addMilli(toolWeightSyntaxMilli)
		i += size
	}

	if milli <= 0 {
		return 0
	}
	bodyTokens := int((milli + 999) / 1000)
	return safeAddTokens(toolBaseOverheadTokens, bodyTokens)
}

func isEmptyJSONArray(trimmed []byte) bool {
	if len(trimmed) < 2 || trimmed[0] != '[' {
		return false
	}
	for i := 1; i < len(trimmed); i++ {
		c := trimmed[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			continue
		}
		return c == ']' && i == len(trimmed)-1
	}
	return false
}

func decodeJSONEscape(src []byte, pos int) (rune, int) {
	if pos+1 >= len(src) {
		return rune(src[pos]), 1
	}
	switch src[pos+1] {
	case 'n':
		return '\n', 2
	case 'r':
		return '\r', 2
	case 't':
		return '\t', 2
	case '"':
		return '"', 2
	case '\\':
		return '\\', 2
	case '/':
		return '/', 2
	case 'b':
		return '\b', 2
	case 'f':
		return '\f', 2
	case 'u':
		if pos+6 <= len(src) {
			if code, err := strconv.ParseUint(string(src[pos+2:pos+6]), 16, 16); err == nil {
				r1 := rune(code)
				if r1 >= 0xD800 && r1 <= 0xDBFF {
					if pos+12 <= len(src) && src[pos+6] == '\\' && src[pos+7] == 'u' {
						if code2, err := strconv.ParseUint(string(src[pos+8:pos+12]), 16, 16); err == nil {
							r2 := rune(code2)
							if r2 >= 0xDC00 && r2 <= 0xDFFF {
								return utf16.DecodeRune(r1, r2), 12
							}
						}
					}
					return unicode.ReplacementChar, 6
				}
				if r1 >= 0xDC00 && r1 <= 0xDFFF {
					return unicode.ReplacementChar, 6
				}
				return r1, 6
			}
		}
		return 'u', 2
	default:
		return rune(src[pos+1]), 2
	}
}

func toolStringRuneWeightMilli(r rune) int64 {
	if isChineseCharacter(r) {
		return toolWeightHanMilli
	}
	if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
		return toolWeightAlphaMilli
	}
	if r >= '0' && r <= '9' {
		return toolWeightDigitMilli
	}
	if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
		return toolWeightSpaceMilli
	}
	if r < utf8.RuneSelf {
		return toolWeightPunctMilli
	}
	return toolWeightOtherMilli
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
