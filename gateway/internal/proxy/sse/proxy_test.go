package sse

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

func TestResolveChatCompletionsURL(t *testing.T) {
	url, err := resolveChatCompletionsURL("https://api.deepseek.com")
	if err != nil || url != "https://api.deepseek.com/v1/chat/completions" {
		t.Fatalf("url = %q err = %v", url, err)
	}

	url, err = resolveChatCompletionsURL("https://dashscope.aliyuncs.com/compatible-mode/v1/chat/completions")
	if err != nil || url != "https://dashscope.aliyuncs.com/compatible-mode/v1/chat/completions" {
		t.Fatalf("url = %q err = %v", url, err)
	}
}

func TestBuildUpstreamBodyRewritesModel(t *testing.T) {
	body, err := buildUpstreamBody([]byte(`{"model":"deepseek-flash","messages":[{"role":"user","content":"hi"}],"stream":false}`), "deepseek-v4-flash")
	if err != nil {
		t.Fatalf("buildUpstreamBody: %v", err)
	}
	if !strings.Contains(string(body), `"model":"deepseek-v4-flash"`) {
		t.Fatalf("body = %s", body)
	}
	if !strings.Contains(string(body), `"stream":false`) {
		t.Fatalf("body = %s", body)
	}
}

func TestBuildUpstreamBodyDefaultsStreamToTrue(t *testing.T) {
	body, err := buildUpstreamBody([]byte(`{"model":"deepseek-flash","messages":[{"role":"user","content":"hi"}]}`), "deepseek-v4-flash")
	if err != nil {
		t.Fatalf("buildUpstreamBody: %v", err)
	}
	if !strings.Contains(string(body), `"stream":true`) {
		t.Fatalf("body = %s", body)
	}
}

func TestProxyChatCompletionsForwardsSSE(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer sk-upstream" {
			t.Fatalf("Authorization = %q", got)
		}
		if !strings.Contains(r.URL.Path, "chat/completions") {
			t.Fatalf("path = %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"usage\":{\"prompt_tokens\":1,\"completion_tokens\":2,\"total_tokens\":3}}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	}))
	defer upstream.Close()

	proxy := NewProxy(Options{Logger: observability.NopLogger()})
	recorder := httptest.NewRecorder()

	stats, err := proxy.ProxyChatCompletions(context.Background(), recorder, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil), Input{
		InitialRoute: router.ChannelRoute{
			ChannelID:           2,
			BaseURL:             upstream.URL,
			UpstreamKey:         "sk-upstream",
			UpstreamModelName:   "deepseek-v4-flash",
			FirstChunkTimeoutMs: 3000,
			ConnectTimeoutMs:    3000,
			ReadTimeoutMs:       10000,
		},
		Body: []byte(`{"model":"deepseek-flash","messages":[{"role":"user","content":"hi"}],"stream":true}`),
	})
	if err != nil {
		t.Fatalf("ProxyChatCompletions: %v", err)
	}
	if stats.TotalTokens != 3 {
		t.Fatalf("stats = %+v", stats)
	}
	if !strings.Contains(recorder.Body.String(), "data: [DONE]") {
		t.Fatalf("body = %q", recorder.Body.String())
	}
}

func TestProxyStreamingIgnoresReadTimeoutAfterFirstChunk(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}

		chunks := []string{
			"data: {\"choices\":[{\"delta\":{\"content\":\"1\"}}]}\n\n",
			"data: {\"choices\":[{\"delta\":{\"content\":\"2\"}}]}\n\n",
			"data: {\"choices\":[{\"delta\":{\"content\":\"3\"}}]}\n\n",
			"data: [DONE]\n\n",
		}
		for i, chunk := range chunks {
			if i > 0 {
				time.Sleep(200 * time.Millisecond)
			}
			_, _ = io.WriteString(w, chunk)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
	}))
	defer upstream.Close()

	proxy := NewProxy(Options{Logger: observability.NopLogger()})
	recorder := httptest.NewRecorder()

	stats, err := proxy.ProxyChatCompletions(context.Background(), recorder, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil), Input{
		InitialRoute: router.ChannelRoute{
			ChannelID:           2,
			BaseURL:             upstream.URL,
			UpstreamKey:         "sk-upstream",
			UpstreamModelName:   "deepseek-v4-flash",
			FirstChunkTimeoutMs: 3000,
			ConnectTimeoutMs:    3000,
			ReadTimeoutMs:       300,
		},
		Body: []byte(`{"model":"deepseek-flash","messages":[{"role":"user","content":"hi"}],"stream":true}`),
	})
	if err != nil {
		t.Fatalf("ProxyChatCompletions: %v", err)
	}
	if stats.TotalTokens != 0 && !strings.Contains(recorder.Body.String(), "data: [DONE]") {
		t.Fatalf("body = %q", recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "data: [DONE]") {
		t.Fatalf("stream ended early, body = %q", recorder.Body.String())
	}
}

func TestProxyFailoverOnFirstChunkTimeout(t *testing.T) {
	blocking := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		time.Sleep(2 * time.Second)
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer blocking.Close()

	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer fast.Close()

	mappings := []map[string]any{
		{"id": 1, "channel_id": 1, "upstream_model_name": "deepseek-v4-flash", "weight": 100, "canary_percent": 0, "status": 1},
		{"id": 2, "channel_id": 2, "upstream_model_name": "deepseek-v4-flash", "weight": 90, "canary_percent": 0, "status": 1},
	}
	mappingJSON, _ := json.Marshal(mappings)
	channel1JSON, _ := json.Marshal(map[string]any{
		"id": 1, "base_url": blocking.URL, "status": 1,
		"api_keys": []map[string]any{{"id": 1, "upstream_key": "sk-block", "status": 1}},
	})
	channel2JSON, _ := json.Marshal(map[string]any{
		"id": 2, "base_url": fast.URL, "status": 1,
		"api_keys": []map[string]any{{"id": 2, "upstream_key": "sk-fast", "status": 1}},
	})

	loader := fakeConfigLoader{values: map[string]string{
		"config:model:mappings:deepseek-flash": string(mappingJSON),
		"config:channel:1":                     string(channel1JSON),
		"config:channel:2":                     string(channel2JSON),
	}}
	channelRouter := router.New(loader, nil)

	proxy := NewProxy(Options{
		Router: channelRouter,
		Logger: observability.NopLogger(),
	})

	recorder := httptest.NewRecorder()
	stats, err := proxy.ProxyChatCompletions(context.Background(), recorder, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil), Input{
		RouteRequest: router.Request{GatewayModelName: "deepseek-flash"},
		InitialRoute: router.ChannelRoute{
			ChannelID:           1,
			ModelType:           config.ModelTypeNamed,
			BaseURL:             blocking.URL,
			UpstreamKey:         "sk-block",
			UpstreamModelName:   "deepseek-v4-flash",
			FirstChunkTimeoutMs: 200,
			ConnectTimeoutMs:    1000,
			ReadTimeoutMs:       5000,
		},
		Body: []byte(`{"model":"deepseek-flash","messages":[{"role":"user","content":"hi"}],"stream":true}`),
	})
	if err != nil {
		t.Fatalf("ProxyChatCompletions: %v", err)
	}
	if !stats.Failover || stats.ChannelID != 2 {
		t.Fatalf("stats = %+v", stats)
	}
	if !strings.Contains(recorder.Body.String(), "data: [DONE]") {
		t.Fatalf("body = %q", recorder.Body.String())
	}
}

func TestProxyCapabilityFailoverStepsClockwiseOnRing(t *testing.T) {
	blocking := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		time.Sleep(2 * time.Second)
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer blocking.Close()

	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer fast.Close()

	mappings := []map[string]any{
		{"id": 1, "channel_id": 1, "model_type": "CAPABILITY", "upstream_model_name": "qwen-turbo", "weight": 10, "canary_percent": 0, "status": 1},
		{"id": 2, "channel_id": 2, "model_type": "CAPABILITY", "upstream_model_name": "deepseek-chat", "weight": 10, "canary_percent": 0, "status": 1},
	}
	mappingJSON, _ := json.Marshal(mappings)
	channel1JSON, _ := json.Marshal(map[string]any{
		"id": 1, "base_url": blocking.URL, "status": 1,
		"api_keys": []map[string]any{{"id": 1, "upstream_key": "sk-block", "status": 1}},
	})
	channel2JSON, _ := json.Marshal(map[string]any{
		"id": 2, "base_url": fast.URL, "status": 1,
		"api_keys": []map[string]any{{"id": 2, "upstream_key": "sk-fast", "status": 1}},
	})

	loader := fakeConfigLoader{values: map[string]string{
		"config:model:mappings:text-budget": string(mappingJSON),
		"config:channel:1":                  string(channel1JSON),
		"config:channel:2":                  string(channel2JSON),
	}}
	channelRouter := router.New(loader, nil)
	hashKey := router.ExtractHashKey(nil, []byte(`{"messages":[{"role":"system","content":"fixed prompt"}]}`), 1)
	_, initialRoute, err := channelRouter.Route(context.Background(), router.Request{
		GatewayModelName: "text-budget",
		HashKey:          hashKey,
	})
	if err != nil {
		t.Fatalf("Route returned error: %v", err)
	}
	initialRoute.FirstChunkTimeoutMs = 200
	initialRoute.ConnectTimeoutMs = 1000
	initialRoute.ReadTimeoutMs = 5000

	proxy := NewProxy(Options{
		Router: channelRouter,
		Logger: observability.NopLogger(),
	})

	recorder := httptest.NewRecorder()
	stats, err := proxy.ProxyChatCompletions(context.Background(), recorder, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil), Input{
		RouteRequest: router.Request{
			GatewayModelName: "text-budget",
			HashKey:          hashKey,
		},
		InitialRoute: initialRoute,
		Body:         []byte(`{"model":"text-budget","messages":[{"role":"system","content":"fixed prompt"},{"role":"user","content":"hi"}],"stream":true}`),
	})
	if err != nil {
		t.Fatalf("ProxyChatCompletions: %v", err)
	}
	if !stats.Failover || stats.ChannelID == initialRoute.ChannelID {
		t.Fatalf("stats = %+v, initial channel = %d", stats, initialRoute.ChannelID)
	}
	if !strings.Contains(recorder.Body.String(), "data: [DONE]") {
		t.Fatalf("body = %q", recorder.Body.String())
	}
}

type fakeConfigLoader struct {
	values map[string]string
}

func (f fakeConfigLoader) Get(_ context.Context, key string) (string, error) {
	return f.values[key], nil
}
