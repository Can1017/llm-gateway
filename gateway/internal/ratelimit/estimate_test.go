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

func TestEstimateRequestTokensWithToolsEmptyMatchesBaseline(t *testing.T) {
	messages := []json.RawMessage{
		json.RawMessage(`{"role":"user","content":"Reply OK."}`),
	}
	maxTok := 1
	want := EstimateRequestTokens(messages, &maxTok)
	for _, tc := range []struct {
		name  string
		tools json.RawMessage
	}{
		{"nil", nil},
		{"empty_bytes", json.RawMessage{}},
		{"whitespace", json.RawMessage("  \n\t ")},
		{"null", json.RawMessage("null")},
		{"empty_array", json.RawMessage("[]")},
		{"empty_array_spaces", json.RawMessage("[ \n ]")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bd := EstimateRequestTokensBreakdown(TokenEstimateInput{
				Messages:  messages,
				Tools:     tc.tools,
				MaxTokens: &maxTok,
			})
			if bd.ToolTokens != 0 {
				t.Fatalf("ToolTokens = %d, want 0", bd.ToolTokens)
			}
			if bd.TotalTokens != want {
				t.Fatalf("TotalTokens = %d, want %d", bd.TotalTokens, want)
			}
			if got := EstimateRequestTokensWithTools(messages, tc.tools, &maxTok); got != want {
				t.Fatalf("EstimateRequestTokensWithTools = %d, want %d", got, want)
			}
		})
	}
}

func TestEstimateToolsTokensFormattingAndKeyOrderInvariant(t *testing.T) {
	compact := json.RawMessage(`[{"type":"function","function":{"name":"search_docs","description":"查询文档并返回摘要。","parameters":{"type":"object","properties":{"query":{"type":"string","description":"关键词"},"limit":{"type":"integer"}},"required":["query"]}}}]`)
	prettyReordered := json.RawMessage(`[
    {
        "function": {
            "parameters": {
                "required": [
                    "query"
                ],
                "properties": {
                    "limit": {
                        "type": "integer"
                    },
                    "query": {
                        "description": "关键词",
                        "type": "string"
                    }
                },
                "type": "object"
            },
            "description": "查询文档并返回摘要。",
            "name": "search_docs"
        },
        "type": "function"
    }
]`)
	escapedUnicode := json.RawMessage(`[{"type":"function","function":{"name":"search_docs","description":"\u67e5\u8be2\u6587\u6863\u5e76\u8fd4\u56de\u6458\u8981\u3002","parameters":{"type":"object","properties":{"query":{"type":"string","description":"\u5173\u952e\u8bcd"},"limit":{"type":"integer"}},"required":["query"]}}}]`)

	base := estimateToolsTokens(compact)
	if base <= 0 {
		t.Fatalf("expected positive tool tokens, got %d", base)
	}
	if got := estimateToolsTokens(prettyReordered); got != base {
		t.Fatalf("pretty/reordered tool tokens = %d, want %d", got, base)
	}
	if got := estimateToolsTokens(escapedUnicode); got != base {
		t.Fatalf("unicode-escaped tool tokens = %d, want %d", got, base)
	}

	// Valid surrogate pair vs unpaired high surrogate followed by Han escape.
	pairEnc := json.RawMessage(`[{"type":"function","function":{"name":"f","description":"\ud83d\ude00\ud83d\ude00"}}]`)
	pairLit := json.RawMessage(`[{"type":"function","function":{"name":"f","description":"😀😀"}}]`)
	if got, want := estimateToolsTokens(pairEnc), estimateToolsTokens(pairLit); got != want {
		t.Fatalf("surrogate pair mismatch: got=%d want=%d", got, want)
	}
	unpairedEnc := json.RawMessage(`[{"type":"function","function":{"name":"f","description":"\ud800\u4e2d\ud800\u4e2d"}}]`)
	unpairedLit := json.RawMessage("[{\"type\":\"function\",\"function\":{\"name\":\"f\",\"description\":\"\uFFFD中\uFFFD中\"}}]")
	if got, want := estimateToolsTokens(unpairedEnc), estimateToolsTokens(unpairedLit); got != want {
		t.Fatalf("unpaired surrogate before Han mismatch: got=%d want=%d", got, want)
	}
}

func TestEstimateToolsTokensHandlesMalformedAndOverflow(t *testing.T) {
	// Malformed or non-array JSON must not panic or underflow.
	for _, raw := range []json.RawMessage{
		json.RawMessage(`{"unexpected":`),
		json.RawMessage(`123`),
		json.RawMessage(`"hello"`),
		json.RawMessage(`[{"type":"function","function":{"name":"unterminated`),
	} {
		_ = estimateToolsTokens(raw)
	}

	// Huge max_tokens must not wrap negative and collapse to 1.
	huge := math.MaxInt
	bd := EstimateRequestTokensBreakdown(TokenEstimateInput{
		Messages:  []json.RawMessage{json.RawMessage(`{"role":"user","content":"hi"}`)},
		Tools:     json.RawMessage(`[{"type":"function","function":{"name":"ping","description":"ping host"}}]`),
		MaxTokens: &huge,
	})
	if bd.TotalTokens <= bd.PromptTokens+bd.ToolTokens {
		t.Fatalf("overflow collapsed estimate: %+v", bd)
	}
	if bd.TotalTokens != maxSafeEstimatedTokens {
		t.Fatalf("expected clamp to %d, got %d", maxSafeEstimatedTokens, bd.TotalTokens)
	}
}

func TestEstimateRequestTokensBreakdownRealSizedToolPayload(t *testing.T) {
	messages := []json.RawMessage{
		json.RawMessage(`{"role":"user","content":"Reply OK."}`),
	}
	maxTok := 1
	desc := make([]byte, 0, 12000)
	for i := 0; i < 300; i++ {
		desc = append(desc, "Search repository files carefully before editing. "...)
	}
	toolBytes, err := json.Marshal([]map[string]any{
		{
			"type": "function",
			"function": map[string]any{
				"name":        "grep_files",
				"description": string(desc),
				"parameters": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"pattern": map[string]any{"type": "string", "description": "RE2 regex"},
					},
					"required": []string{"pattern"},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	noTools := EstimateRequestTokens(messages, &maxTok)
	bd := EstimateRequestTokensBreakdown(TokenEstimateInput{
		Messages:  messages,
		Tools:     toolBytes,
		MaxTokens: &maxTok,
	})
	if bd.ToolTokens < 1000 {
		t.Fatalf("expected substantial tool token reservation, got %+v", bd)
	}
	if bd.TotalTokens != noTools+bd.ToolTokens {
		t.Fatalf("TotalTokens=%d != noTools(%d)+ToolTokens(%d)", bd.TotalTokens, noTools, bd.ToolTokens)
	}
}

func BenchmarkEstimateRequestTokensWithTools(b *testing.B) {
	messages := []json.RawMessage{
		json.RawMessage(`{"role":"user","content":"Reply OK."}`),
	}
	maxTok := 1
	makeTools := func(n, repeat int) json.RawMessage {
		if n == 0 {
			return nil
		}
		list := make([]map[string]any, 0, n)
		desc := ""
		for i := 0; i < repeat; i++ {
			desc += "Execute a structured repository inspection step with validation and deterministic output. "
		}
		for i := 0; i < n; i++ {
			list = append(list, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        "tool_action",
					"description": desc,
					"parameters": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"target": map[string]any{"type": "string", "description": "Target path or identifier."},
							"limit":  map[string]any{"type": "integer", "description": "Maximum entries."},
						},
						"required": []string{"target"},
					},
				},
			})
		}
		raw, _ := json.Marshal(list)
		return raw
	}

	cases := []struct {
		name  string
		tools json.RawMessage
	}{
		{"no_tools", makeTools(0, 0)},
		{"1_tool_small", makeTools(1, 1)},
		{"5_tools_medium", makeTools(5, 3)},
		{"native_like_10kb", makeTools(4, 24)},
		{"adaptive_like_18kb", makeTools(13, 12)},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = EstimateRequestTokensWithTools(messages, tc.tools, &maxTok)
			}
		})
	}
}
