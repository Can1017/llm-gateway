package sse

import (
	"encoding/json"
	"testing"
)

// Tool templates can iterate properties in insertion order. A semantic JSON
// comparison alone misses changes in the rendered prompt.
func TestPreserveNestedPayload(t *testing.T) {
	const tools = `[{"type":"function","function":{"name":"run","parameters":{"properties":{"z":{"type":"integer","maximum":9007199254740993},"a":{"type":"string"}}}}}]`
	const messages = `[{"role":"user","content":"hi"}]`
	for _, stream := range []bool{false, true} {
		body := []byte(`{"model":"alias","tools":` + tools + `,"messages":` + messages + `,"stream_options":{"extra":9007199254740993}}`)
		prepared, injected := prepareStreamBody(body, stream)
		if injected != stream {
			t.Fatalf("injected %v for stream=%v", injected, stream)
		}
		got, err := buildUpstreamBodyForMode(prepared, "provider/model", stream)
		if err != nil {
			t.Fatal(err)
		}
		var p map[string]json.RawMessage
		if err := json.Unmarshal(got, &p); err != nil {
			t.Fatal(err)
		}
		if string(p["tools"]) != tools || string(p["messages"]) != messages {
			t.Errorf("stream=%v: changed tools or messages: %s", stream, got)
		}
		if string(p["model"]) != `"provider/model"` || string(p["stream"]) != map[bool]string{true: "true", false: "false"}[stream] {
			t.Errorf("incorrect routing fields: %s", got)
		}
		var opts map[string]json.RawMessage
		if err := json.Unmarshal(p["stream_options"], &opts); err != nil {
			t.Fatal(err)
		}
		if string(opts["extra"]) != "9007199254740993" || (string(opts["include_usage"]) == "true") != stream {
			t.Errorf("incorrect options: %s", got)
		}
	}
}
