package ratelimit

import (
	"encoding/json"
	"math"
	"testing"
)

func TestEstimateRequestTokensPromptPlusDefaultOutput(t *testing.T) {
	messages := []json.RawMessage{
		json.RawMessage(`{"role":"user","content":"hello"}`),
	}
	got := EstimateRequestTokens(messages, nil)
	want := estimatePromptTokens(messages) + DefaultEstimatedOutputTokens
	if got != want {
		t.Fatalf("EstimateRequestTokens = %d, want %d", got, want)
	}
}

func TestEstimateRequestTokensLongEnglishPrompt(t *testing.T) {
	text := make([]rune, 150)
	for i := range text {
		text[i] = 'a'
	}
	content, err := json.Marshal(string(text))
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	msg, err := json.Marshal(map[string]any{
		"role":    "user",
		"content": json.RawMessage(content),
	})
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	got := EstimateRequestTokens([]json.RawMessage{msg}, nil)
	want := estimatePromptTokens([]json.RawMessage{msg}) + DefaultEstimatedOutputTokens
	if got != want {
		t.Fatalf("EstimateRequestTokens = %d, want %d", got, want)
	}
}

func TestEstimateRequestTokensUsesMaxTokens(t *testing.T) {
	messages := []json.RawMessage{
		json.RawMessage(`{"role":"user","content":"hello"}`),
	}
	maxTokens := 256
	got := EstimateRequestTokens(messages, &maxTokens)
	want := estimatePromptTokens(messages) + 256
	if got != want {
		t.Fatalf("EstimateRequestTokens = %d, want %d", got, want)
	}
}

func TestEstimatePromptTokensEnglishLetters(t *testing.T) {
	// 150 ASCII letters × 0.3 = 45 tokens
	text := make([]rune, 150)
	for i := range text {
		text[i] = 'a'
	}
	content, err := json.Marshal(string(text))
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	msg, err := json.Marshal(map[string]any{
		"role":    "user",
		"content": json.RawMessage(content),
	})
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	got := estimatePromptTokens([]json.RawMessage{msg})
	if got != 45 {
		t.Fatalf("estimatePromptTokens = %d, want 45", got)
	}
}

func TestEstimatePromptTokensChineseCharacters(t *testing.T) {
	got := estimatePromptTokens([]json.RawMessage{
		json.RawMessage(`{"role":"user","content":"你好世界"}`),
	})
	// 4 Han chars × 0.6 = 2.4 → ceil 3
	if got != 3 {
		t.Fatalf("estimatePromptTokens = %d, want 3", got)
	}
}

func TestEstimatePromptTokensMixedChineseEnglish(t *testing.T) {
	got := estimatePromptTokens([]json.RawMessage{
		json.RawMessage(`{"role":"user","content":"hello你好"}`),
	})
	// 5×0.3 + 2×0.6 = 2.7 → ceil 3
	if got != 3 {
		t.Fatalf("estimatePromptTokens = %d, want 3", got)
	}
}

func TestEstimateTextTokenWeightEnglish(t *testing.T) {
	if got := estimateTextTokenWeight("hello"); math.Abs(got-1.5) > 1e-9 {
		t.Fatalf("estimateTextTokenWeight(hello) = %v, want 1.5", got)
	}
}

func TestEstimateTextTokenWeightChinese(t *testing.T) {
	if got := estimateTextTokenWeight("你好"); math.Abs(got-1.2) > 1e-9 {
		t.Fatalf("estimateTextTokenWeight(你好) = %v, want 1.2", got)
	}
}

func TestEstimatePromptTokensFromMultipartContent(t *testing.T) {
	msg := json.RawMessage(`{"role":"user","content":[{"type":"text","text":"hello world"}]}`)
	got := estimatePromptTokens([]json.RawMessage{msg})
	// 10 letters + 1 space: 10×0.3 + 1×1.0 = 4.0 → ceil 4
	if got != 4 {
		t.Fatalf("estimatePromptTokens = %d, want 4", got)
	}
}

func TestEstimateOutputTokensDefault(t *testing.T) {
	if got := estimateOutputTokens(nil); got != DefaultEstimatedOutputTokens {
		t.Fatalf("estimateOutputTokens(nil) = %d, want %d", got, DefaultEstimatedOutputTokens)
	}
}

func TestCeilTokenEstimateMinimum(t *testing.T) {
	if got := ceilTokenEstimate(0); got != 1 {
		t.Fatalf("ceilTokenEstimate(0) = %d, want 1", got)
	}
}
