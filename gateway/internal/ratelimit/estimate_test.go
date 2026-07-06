package ratelimit

import (
	"encoding/json"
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

func TestEstimateRequestTokensUserScenario50Plus1024(t *testing.T) {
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
	if got != 1074 {
		t.Fatalf("EstimateRequestTokens = %d, want 1074 (50 prompt + 1024 default output)", got)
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

func TestEstimatePromptTokensFromStringContent(t *testing.T) {
	// 150 runes -> ceil(150/3) = 50 prompt tokens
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
	if got != 50 {
		t.Fatalf("estimatePromptTokens = %d, want 50", got)
	}
}

func TestEstimatePromptTokensFromMultipartContent(t *testing.T) {
	msg := json.RawMessage(`{"role":"user","content":[{"type":"text","text":"hello world"}]}`)
	got := estimatePromptTokens([]json.RawMessage{msg})
	if got < 1 {
		t.Fatalf("estimatePromptTokens = %d, want >= 1", got)
	}
}

func TestEstimateOutputTokensDefault(t *testing.T) {
	if got := estimateOutputTokens(nil); got != DefaultEstimatedOutputTokens {
		t.Fatalf("estimateOutputTokens(nil) = %d, want %d", got, DefaultEstimatedOutputTokens)
	}
}
