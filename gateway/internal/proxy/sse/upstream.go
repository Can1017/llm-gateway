package sse

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

func resolveChatCompletionsURL(baseURL string) (string, error) {
	trimmed := strings.TrimSpace(baseURL)
	if trimmed == "" {
		return "", fmt.Errorf("upstream base url is empty")
	}
	trimmed = strings.TrimRight(trimmed, "/")
	if strings.HasSuffix(trimmed, "/chat/completions") {
		return trimmed, nil
	}
	return trimmed + "/v1/chat/completions", nil
}

func buildUpstreamBody(body []byte, upstreamModel string) ([]byte, error) {
	return buildUpstreamBodyForMode(body, upstreamModel, true)
}

func buildUpstreamBodyForMode(body []byte, upstreamModel string, streaming bool) ([]byte, error) {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode client request body: %w", err)
	}
	payload["model"] = upstreamModel
	if _, ok := payload["stream"]; !ok {
		payload["stream"] = streaming
	}
	return json.Marshal(payload)
}

// prepareStreamBody optionally injects stream_options.include_usage=true when the client
// did not request usage, returning injected=true so synthetic usage-only frames can be filtered.
func prepareStreamBody(body []byte, injectUsage bool) ([]byte, bool) {
	if !injectUsage || len(body) == 0 {
		return body, false
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return body, false
	}
	var opts map[string]any
	if existing, ok := payload["stream_options"].(map[string]any); ok {
		opts = existing
		if v, exists := opts["include_usage"].(bool); exists && v {
			return body, false
		}
	} else {
		opts = make(map[string]any, 1)
	}
	opts["include_usage"] = true
	payload["stream_options"] = opts
	encoded, err := json.Marshal(payload)
	if err != nil {
		return body, false
	}
	return encoded, true
}

func isSyntheticUsageOnlyEvent(data string) bool {
	if !containsUsageField(data) {
		return false
	}
	var chunk struct {
		Choices []json.RawMessage `json:"choices"`
		Usage   json.RawMessage   `json:"usage"`
	}
	if err := json.Unmarshal([]byte(data), &chunk); err != nil {
		return false
	}
	trimmedUsage := bytes.TrimSpace(chunk.Usage)
	return len(chunk.Choices) == 0 && len(trimmedUsage) > 0 && !bytes.Equal(trimmedUsage, []byte("null"))
}

func buildUpstreamRequest(
	ctx context.Context,
	body []byte,
	route router.ChannelRoute,
	streaming bool,
) (*http.Request, error) {
	upstreamBody, err := buildUpstreamBodyForMode(body, route.UpstreamModelName, streaming)
	if err != nil {
		return nil, err
	}

	url, err := resolveChatCompletionsURL(route.BaseURL)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(upstreamBody))
	if err != nil {
		return nil, fmt.Errorf("create upstream request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+route.UpstreamKey)
	req.Header.Set("Content-Type", "application/json")
	if streaming {
		req.Header.Set("Accept", "text/event-stream")
	} else {
		req.Header.Set("Accept", "application/json")
	}
	return req, nil
}

func newUpstreamClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			DisableCompression: true,
		},
	}
}

func connectContext(parent context.Context, timeoutMs int) (context.Context, context.CancelFunc) {
	if timeoutMs <= 0 {
		return parent, func() {}
	}
	return context.WithTimeout(parent, time.Duration(timeoutMs)*time.Millisecond)
}

func readContext(parent context.Context, timeoutMs int) (context.Context, context.CancelFunc) {
	if timeoutMs <= 0 {
		return parent, func() {}
	}
	return context.WithTimeout(parent, time.Duration(timeoutMs)*time.Millisecond)
}

func doUpstreamWithConnectTimeout(client *http.Client, req *http.Request, connectTimeoutMs int) (*http.Response, error) {
	if connectTimeoutMs <= 0 {
		return client.Do(req)
	}

	dialer := &net.Dialer{Timeout: time.Duration(connectTimeoutMs) * time.Millisecond}
	upstreamClient := &http.Client{
		Transport: &http.Transport{
			DisableCompression: true,
			DialContext:        dialer.DialContext,
		},
	}
	if client != nil {
		upstreamClient.CheckRedirect = client.CheckRedirect
	}
	return upstreamClient.Do(req)
}

func readUpstreamErrorBody(body io.Reader) string {
	raw, err := io.ReadAll(io.LimitReader(body, 4096))
	if err != nil || len(raw) == 0 {
		return ""
	}
	return strings.TrimSpace(string(raw))
}
