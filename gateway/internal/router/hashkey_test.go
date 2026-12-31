package router

import (
	"fmt"
	"net/http/httptest"
	"testing"
)

const openAIChatBodyTemplate = `{
  "model": "text-budget",
  "messages": [
    {
      "role": "system",
      "content": "You are Agent Alpha. Always follow the enterprise coding standard v3.2.1 with immutable tool schema below."
    },
    {
      "role": "user",
      "content": "%s"
    }
  ],
  "tools": [
    {
      "type": "function",
      "function": {
        "name": "search_docs",
        "description": "Search internal knowledge base",
        "parameters": {
          "type": "object",
          "properties": {
            "query": {"type": "string"}
          }
        }
      }
    }
  ]
}`

const anthropicStyleBodyTemplate = `{
  "model": "text-budget",
  "system": "You are Agent Beta with a fixed enterprise prompt block.",
  "messages": [
    {"role": "user", "content": "%s"}
  ],
  "tools": [
    {"name": "lookup_ticket", "description": "Lookup support ticket"}
  ]
}`

func TestExtractHashKeyStrategyASameAgentDifferentMessages(t *testing.T) {
	bodyA := []byte(`{"messages":[{"role":"user","content":"first turn"}]}`)
	bodyB := []byte(`{"messages":[{"role":"user","content":"second turn with different text"}]}`)

	reqA := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	reqA.Header.Set("X-Agent-Id", "planner-42")
	reqA.Header.Set("X-Session-Id", "session-abc")

	reqB := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	reqB.Header.Set("X-Agent-Id", "planner-42")
	reqB.Header.Set("X-Session-Id", "session-abc")

	keyA := ExtractHashKey(reqA, bodyA, 1)
	keyB := ExtractHashKey(reqB, bodyB, 1)
	if keyA == "" || keyB == "" {
		t.Fatalf("hash keys must not be empty: %q %q", keyA, keyB)
	}
	if keyA != keyB {
		t.Fatalf("same agent/session should produce same hash key: %q vs %q", keyA, keyB)
	}
}

func TestExtractHashKeyStrategyADifferentAgents(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"hello"}]}`)

	reqA := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	reqA.Header.Set("X-Agent-Id", "planner-42")
	reqA.Header.Set("X-Session-Id", "session-abc")

	reqB := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	reqB.Header.Set("X-Agent-Id", "planner-99")
	reqB.Header.Set("X-Session-Id", "session-abc")

	keyA := ExtractHashKey(reqA, body, 1)
	keyB := ExtractHashKey(reqB, body, 1)
	if keyA == keyB {
		t.Fatalf("different agent ids should produce different hash keys")
	}
}

func TestExtractHashKeyStrategyBSameSystemAndToolsDifferentUserMessages(t *testing.T) {
	bodyA := []byte(formatChatBody(openAIChatBodyTemplate, "Summarize this ticket"))
	bodyB := []byte(formatChatBody(openAIChatBodyTemplate, "Rewrite the same ticket in bullet points"))

	keyA := ExtractHashKey(nil, bodyA, 1)
	keyB := ExtractHashKey(nil, bodyB, 1)
	if keyA == "" || keyB == "" {
		t.Fatalf("hash keys must not be empty")
	}
	if keyA != keyB {
		t.Fatalf("same system/tools with different user content should share hash key: %q vs %q", keyA, keyB)
	}
}

func TestExtractSystemPromptContentDirectly(t *testing.T) {
	body := []byte(`{
  "messages": [
    {"role": "system", "content": "System prompt version A"},
    {"role": "user", "content": "hello"}
  ]
}`)
	got := ExtractHashKey(nil, body, 1)
	if got != sha256Hex(`"System prompt version A":`) {
		t.Fatalf("extractSystemPromptContent = %q", got)
	}
}

func TestExtractHashKeyStrategyBDifferentSystemPrompt(t *testing.T) {
	bodyA := []byte(`{
  "messages": [
    {"role": "system", "content": "System prompt version A"},
    {"role": "user", "content": "hello"}
  ],
  "tools": [{"type": "function", "function": {"name": "search_docs"}}]
}`)
	bodyB := []byte(`{
  "messages": [
    {"role": "system", "content": "System prompt version B"},
    {"role": "user", "content": "hello"}
  ],
  "tools": [{"type": "function", "function": {"name": "search_docs"}}]
}`)

	keyA := ExtractHashKey(nil, bodyA, 1)
	keyB := ExtractHashKey(nil, bodyB, 1)
	if keyA == keyB {
		t.Fatalf("different system prompts should produce different hash keys")
	}
}

func TestExtractHashKeyStrategyBExtractsToolsJSON(t *testing.T) {
	bodyA := []byte(`{
  "messages": [
    {"role": "system", "content": "Fixed prompt"},
    {"role": "user", "content": "hello"}
  ],
  "tools": [{"type": "function", "function": {"name": "tool_a"}}]
}`)
	bodyB := []byte(`{
  "messages": [
    {"role": "system", "content": "Fixed prompt"},
    {"role": "user", "content": "hello"}
  ],
  "tools": [{"type": "function", "function": {"name": "tool_b"}}]
}`)

	keyA := ExtractHashKey(nil, bodyA, 1)
	keyB := ExtractHashKey(nil, bodyB, 1)
	if keyA == keyB {
		t.Fatalf("different tools schema should produce different hash keys")
	}
}

func TestExtractHashKeyStrategyAPreferredOverBody(t *testing.T) {
	body := []byte(`{
  "messages": [
    {"role": "system", "content": "Body system prompt"},
    {"role": "user", "content": "hello"}
  ]
}`)

	req := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	req.Header.Set("X-Agent-Id", "agent-1")
	req.Header.Set("X-Session-Id", "session-1")

	withHeaders := ExtractHashKey(req, body, 7)
	withoutHeaders := ExtractHashKey(nil, body, 7)
	if withHeaders == withoutHeaders {
		t.Fatalf("header strategy should override body strategy")
	}
}

func TestExtractHashKeyDeterministicSHA256Hex(t *testing.T) {
	req := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	req.Header.Set("X-Agent-Id", "agent-1")
	req.Header.Set("X-Session-Id", "session-1")

	key := ExtractHashKey(req, nil, 42)
	if len(key) != 64 {
		t.Fatalf("sha256 hex length = %d, want 64", len(key))
	}
	if key != ExtractHashKey(req, nil, 42) {
		t.Fatalf("hash key should be deterministic")
	}
}

func TestExtractHashKeyAnthropicStyleBodyUsesToolsFallback(t *testing.T) {
	bodyA := []byte(formatChatBody(anthropicStyleBodyTemplate, "first message"))
	bodyB := []byte(formatChatBody(anthropicStyleBodyTemplate, "second message"))

	keyA := ExtractHashKey(nil, bodyA, 1)
	keyB := ExtractHashKey(nil, bodyB, 1)
	if keyA != keyB {
		t.Fatalf("anthropic-style body with same tools should share hash key")
	}
}

func formatChatBody(template string, userMessage string) string {
	return fmt.Sprintf(template, userMessage)
}

func TestFallbackAffinityIgnoresUserContentAndNestedTools(t *testing.T) {
	a := []byte(`{"messages":[{"content":"sys","role":"system"},{"role":"user","content":"a","metadata":{"tools":["a"]}}],"tools":[{"type":"function"}]}`)
	b := []byte(`{"messages":[{"role" : "system","content":"sys"},{"role":"user","content":"b"}],"tools":[{"type":"function"}]}`)
	if ExtractHashKey(nil, a, 1) != ExtractHashKey(nil, b, 1) {
		t.Fatal("same system prompt and top-level tools lost affinity")
	}
}

func TestNoPrefixDoesNotPinAllRequestsToOneChannel(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"hi"}]}`)
	if ExtractHashKey(nil, body, 1) != "" {
		t.Fatal("no affinity material should signal the router to spread traffic")
	}
}
