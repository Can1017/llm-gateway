package perftest

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/auth"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/billing"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/openai"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/proxy/sse"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
)

// Observe exactly what the gateway hands to the producer, before Kafka.
type eventSink chan billing.Event

func (s eventSink) Produce(_ context.Context, e billing.Event) error { s <- e; return nil }
func (s eventSink) Close() error                                     { return nil }

func TestBillingAfterFailover(t *testing.T) {
	var attempts atomic.Int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer primary.Close()
	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") == "text/event-stream" {
			io.WriteString(w, "data: {\"usage\":{\"prompt_tokens\":4,\"completion_tokens\":3,\"total_tokens\":7}}\n\ndata: [DONE]\n\n")
		} else {
			io.WriteString(w, `{"usage":{"prompt_tokens":4,"completion_tokens":3,"total_tokens":7}}`)
		}
	}))
	defer backup.Close()
	key, err := auth.ParseGatewayKey("Bearer " + testGatewayKey)
	if err != nil {
		t.Fatal(err)
	}
	kv := newMemoryKV(map[string]string{
		key.RedisKey:                         `{"api_key_id":1,"tenant_id":1,"billing_scope":"TENANT","status":1,"model_access_tier":"NAMED_AND_CAPABILITY"}`,
		config.ModelMappingsRedisKey("chat"): `[{"id":1,"channel_id":1,"canary_percent":100,"weight":100,"status":1,"upstream_model_name":"chat"},{"id":2,"channel_id":2,"weight":10,"status":1,"upstream_model_name":"chat"}]`,
	})
	for i, url := range []string{primary.URL, backup.URL} {
		kv.Set(config.ChannelRedisKey(int64(i+1)), fmt.Sprintf(`{"id":%d,"provider":"vendor-%d","base_url":%q,"status":1,"api_keys":[{"id":1,"upstream_key":"local","status":1}]}`, i+1, i+1, url))
	}
	routes := router.New(kv, nil)
	sink := make(eventSink, 2)
	h := openai.NewHandler(nil, kv, nil, nil, routes, sse.NewProxy(sse.Options{Router: routes}), billing.NewEmitterWithProducer(sink, nil, 0))
	for _, stream := range []bool{true, false} {
		t.Run(fmt.Sprintf("stream=%t", stream), func(t *testing.T) {
			before := attempts.Load()
			req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(fmt.Sprintf(`{"model":"chat","messages":[{"role":"user","content":"test"}],"stream":%t}`, stream)))
			req.Header.Set("Authorization", "Bearer "+testGatewayKey)
			out := httptest.NewRecorder()
			h.ChatCompletions(out, req)
			if out.Code != 200 || attempts.Load()-before != 1 {
				t.Fatalf("status=%d body=%s", out.Code, out.Body)
			}
			select {
			case e := <-sink:
				t.Logf("stream=%t channel=%d provider=%s tokens=%d", e.Streaming, e.ChannelID, e.UpstreamProvider, e.TotalTokens)
				if !e.Failover || e.ChannelID != 2 || e.UpstreamProvider != "vendor-2" || e.TotalTokens != 7 || e.Streaming != stream {
					t.Error("event must identify the channel that served the response")
				}
			case <-time.After(time.Second):
				t.Fatal("no billing event")
			}
		})
	}
}
