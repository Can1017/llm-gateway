package loadtest

import (
	"testing"
	"time"
)

func TestOverrideModel(t *testing.T) {
	body, err := OverrideModel(defaultBodyJSON, "text-budget")
	if err != nil {
		t.Fatal(err)
	}
	if !contains(string(body), `"model":"text-budget"`) && !contains(string(body), `"model": "text-budget"`) {
		t.Fatalf("expected model override in body: %s", body)
	}
}

func TestPercentile(t *testing.T) {
	values := []time.Duration{
		100 * time.Millisecond,
		200 * time.Millisecond,
		300 * time.Millisecond,
		400 * time.Millisecond,
	}
	if got := percentile(values, 0.50); got != 200*time.Millisecond {
		t.Fatalf("p50=%s", got)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
