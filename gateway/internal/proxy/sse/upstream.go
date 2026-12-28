package sse

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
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
	// Decode only routing fields. Re-marshalling nested maps sorts tool schemas
	// and converts numeric constraints to float64, changing provider prompts.
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode client request body: %w", err)
	}
	if payload == nil {
		return nil, fmt.Errorf("expected request object")
	}
	model, err := json.Marshal(upstreamModel)
	if err != nil {
		return nil, err
	}
	payload["model"] = model
	if _, ok := payload["stream"]; !ok {
		payload["stream"] = json.RawMessage(strconv.FormatBool(streaming))
	}
	return json.Marshal(payload)
}

// prepareStreamBody optionally injects stream_options.include_usage=true when the client
// did not request usage, returning injected=true so synthetic usage-only frames can be filtered.
func prepareStreamBody(body []byte, injectUsage bool) ([]byte, bool) {
	if !injectUsage || len(body) == 0 {
		return body, false
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		return body, false
	}
	if payload == nil {
		return body, false
	}
	var opts map[string]json.RawMessage
	if err := json.Unmarshal(payload["stream_options"], &opts); err != nil || opts == nil {
		opts = make(map[string]json.RawMessage, 1)
	}
	if string(opts["include_usage"]) == "true" {
		return body, false
	}
	opts["include_usage"] = json.RawMessage("true")
	options, err := json.Marshal(opts)
	if err != nil {
		return body, false
	}
	payload["stream_options"] = options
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

type connectTimeoutKey struct{}

func withConnectTimeout(ctx context.Context, timeoutMs int) context.Context {
	if timeoutMs <= 0 {
		return ctx
	}
	return context.WithValue(ctx, connectTimeoutKey{}, time.Duration(timeoutMs)*time.Millisecond)
}

func connectTimeoutFromContext(ctx context.Context) (time.Duration, bool) {
	d, ok := ctx.Value(connectTimeoutKey{}).(time.Duration)
	return d, ok && d > 0
}

func newUpstreamClient() *http.Client {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		MaxIdleConns:          1024,
		MaxIdleConnsPerHost:   256,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		DisableCompression:    true,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if timeout, ok := connectTimeoutFromContext(ctx); ok {
				dialCtx, cancel := context.WithTimeout(ctx, timeout)
				defer cancel()
				return dialer.DialContext(dialCtx, network, addr)
			}
			return dialer.DialContext(ctx, network, addr)
		},
	}
	return &http.Client{
		Transport: transport,
		// Never follow redirects automatically: 307/308 would issue a second POST outside attempt tracking.
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

const upstreamRequestIDMaxLen = 128

func extractUpstreamRequestID(h http.Header) string {
	for _, k := range []string{"X-Request-Id", "Request-Id", "X-Amzn-Requestid"} {
		v := strings.TrimSpace(h.Get(k))
		if v == "" || len(v) > upstreamRequestIDMaxLen || strings.ContainsAny(v, "\r\n") {
			continue
		}
		return v
	}
	return ""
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
	if connectTimeoutMs > 0 {
		req = req.Clone(withConnectTimeout(req.Context(), connectTimeoutMs))
	}
	return client.Do(req)
}

func readUpstreamErrorBody(body io.Reader) string {
	raw, err := io.ReadAll(io.LimitReader(body, 4096))
	if err != nil || len(raw) == 0 {
		return ""
	}
	return strings.TrimSpace(string(raw))
}
