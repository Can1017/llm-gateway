package sse

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

func TestProxySyncChatCompletionsForwardsJSON(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Fatalf("Accept = %q", got)
		}
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"stream":false`) {
			t.Fatalf("body = %s", body)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"id":"chatcmpl-test","object":"chat.completion","choices":[{"message":{"role":"assistant","content":"hello"}}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15,"prompt_cache_hit_tokens":3,"prompt_cache_miss_tokens":7}}`)
	}))
	defer upstream.Close()

	proxy := NewProxy(Options{Logger: observability.NopLogger()})
	recorder := httptest.NewRecorder()

	stats, err := proxy.ProxySyncChatCompletions(context.Background(), recorder, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil), Input{
		InitialRoute: router.ChannelRoute{
			ChannelID:         2,
			BaseURL:           upstream.URL,
			UpstreamKey:       "sk-upstream",
			UpstreamModelName: "deepseek-v4-flash",
			ConnectTimeoutMs:  3000,
			ReadTimeoutMs:     10000,
		},
		Body: []byte(`{"model":"deepseek-flash","messages":[{"role":"user","content":"hi"}],"stream":false}`),
	})
	if err != nil {
		t.Fatalf("ProxySyncChatCompletions: %v", err)
	}
	if stats.TotalTokens != 15 || stats.PromptCacheHitTokens != 3 || stats.PromptCacheMissTokens != 7 {
		t.Fatalf("stats = %+v", stats)
	}
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"content":"hello"`) {
		t.Fatalf("body = %s", recorder.Body.String())
	}
}

func TestProxySyncChatCompletionsFailoverOnHTTPError(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, `{"error":"upstream down"}`)
	}))
	defer bad.Close()

	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"total_tokens":1}}`)
	}))
	defer good.Close()

	mappings := []map[string]any{
		{"id": 1, "channel_id": 1, "upstream_model_name": "deepseek-v4-flash", "weight": 100, "status": 1},
		{"id": 2, "channel_id": 2, "upstream_model_name": "deepseek-v4-flash", "weight": 90, "status": 1},
	}
	mappingJSON, _ := json.Marshal(mappings)
	channel1JSON, _ := json.Marshal(map[string]any{
		"id": 1, "base_url": bad.URL, "status": 1,
		"api_keys": []map[string]any{{"id": 1, "upstream_key": "sk-bad", "status": 1}},
	})
	channel2JSON, _ := json.Marshal(map[string]any{
		"id": 2, "base_url": good.URL, "status": 1,
		"api_keys": []map[string]any{{"id": 2, "upstream_key": "sk-good", "status": 1}},
	})

	loader := fakeConfigLoader{values: map[string]string{
		"config:model:mappings:deepseek-flash": string(mappingJSON),
		"config:channel:1":                     string(channel1JSON),
		"config:channel:2":                     string(channel2JSON),
	}}
	channelRouter := router.New(loader, nil)
	proxy := NewProxy(Options{Router: channelRouter, Logger: observability.NopLogger()})
	recorder := httptest.NewRecorder()

	stats, err := proxy.ProxySyncChatCompletions(context.Background(), recorder, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil), Input{
		RouteRequest: router.Request{GatewayModelName: "deepseek-flash"},
		InitialRoute: router.ChannelRoute{
			ChannelID:         1,
			BaseURL:           bad.URL,
			UpstreamKey:       "sk-bad",
			UpstreamModelName: "deepseek-v4-flash",
			ConnectTimeoutMs:  1000,
			ReadTimeoutMs:     5000,
		},
		Body: []byte(`{"model":"deepseek-flash","messages":[{"role":"user","content":"hi"}],"stream":false}`),
	})
	if err != nil {
		t.Fatalf("ProxySyncChatCompletions: %v", err)
	}
	if !stats.Failover || stats.ChannelID != 2 {
		t.Fatalf("stats = %+v", stats)
	}
}
