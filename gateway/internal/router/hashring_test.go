package router

import (
	"math"
	"testing"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
)

func TestConsistentHashRingGetMatchesGetWithIndexNoSkip(t *testing.T) {
	ring := BuildHashRingFromMappings([]config.ModelMappingSnapshot{
		{ChannelID: 1, Weight: 15, Status: config.StatusEnabled},
		{ChannelID: 2, Weight: 10, Status: config.StatusEnabled},
	})
	skip := func(int64) bool { return false }
	for i := 0; i < 200; i++ {
		hashKey := ExtractHashKey(httpNewRequestForTest(i), []byte(`{"messages":[{"role":"user","content":"hi"}]}`), 1)
		fromGet, ok := ring.Get(hashKey)
		if !ok {
			t.Fatal("Get failed")
		}
		fromIndex, _, ok := ring.GetWithIndex(hashKey, skip)
		if !ok {
			t.Fatal("GetWithIndex failed")
		}
		if fromGet != fromIndex {
			t.Fatalf("hash %s: Get=%d GetWithIndex=%d", hashKey[:8], fromGet, fromIndex)
		}
	}
}

func TestConsistentHashRingSameKeySameChannel(t *testing.T) {
	ring := NewConsistentHashRing()
	ring.Add(1, 10, DefaultVnodeCount)
	ring.Add(2, 10, DefaultVnodeCount)
	ring.Build()

	const hashKey = "agent-alpha:session-1"
	first, ok := ring.Get(hashKey)
	if !ok {
		t.Fatal("Get returned false")
	}
	for i := 0; i < 100; i++ {
		channelID, ok := ring.Get(hashKey)
		if !ok {
			t.Fatalf("Get returned false on iteration %d", i)
		}
		if channelID != first {
			t.Fatalf("hash key drifted: first=%d got=%d", first, channelID)
		}
	}
}

func TestConsistentHashRingDistributionMatchesWeight(t *testing.T) {
	ring := NewConsistentHashRing()
	ring.Add(1, 30, DefaultVnodeCount)
	ring.Add(2, 10, DefaultVnodeCount)
	ring.Build()

	counts := map[int64]int{1: 0, 2: 0}
	const samples = 10_000
	for i := 0; i < samples; i++ {
		channelID, ok := ring.Get("sample-key-" + itoa(i))
		if !ok {
			t.Fatalf("Get returned false for sample %d", i)
		}
		counts[channelID]++
	}

	ratio1 := float64(counts[1]) / float64(samples)
	ratio2 := float64(counts[2]) / float64(samples)
	if math.Abs(ratio1-0.75) > 0.08 {
		t.Fatalf("channel 1 ratio = %.3f, want ~0.75", ratio1)
	}
	if math.Abs(ratio2-0.25) > 0.08 {
		t.Fatalf("channel 2 ratio = %.3f, want ~0.25", ratio2)
	}
}

func TestConsistentHashRingNextHealthyStepsClockwise(t *testing.T) {
	ring := NewConsistentHashRing()
	ring.Add(1, 10, DefaultVnodeCount)
	ring.Add(2, 10, DefaultVnodeCount)
	ring.Build()

	hashKey := "agent-session-1"
	primary, primaryIndex, ok := ring.GetWithIndex(hashKey, nil)
	if !ok {
		t.Fatal("GetWithIndex returned false")
	}

	excluded := map[int64]struct{}{primary: {}}
	fallback, fallbackIndex, err := ring.NextHealthy(primaryIndex, excluded, nil)
	if err != nil {
		t.Fatalf("NextHealthy returned error: %v", err)
	}
	if fallback == primary {
		t.Fatalf("NextHealthy should not return excluded channel %d", primary)
	}
	if fallbackIndex == primaryIndex {
		t.Fatalf("NextHealthy should advance ring index")
	}
}

func TestConsistentHashRingSkipFailedChannelMigratesTraffic(t *testing.T) {
	ring := NewConsistentHashRing()
	ring.Add(1, 10, DefaultVnodeCount)
	ring.Add(2, 10, DefaultVnodeCount)
	ring.Add(3, 10, DefaultVnodeCount)
	ring.Build()

	assigned := map[string]int64{}
	for i := 0; i < 500; i++ {
		hashKey := "affinity-key-" + itoa(i)
		channelID, ok := ring.Get(hashKey)
		if !ok {
			t.Fatalf("Get returned false for %s", hashKey)
		}
		assigned[hashKey] = channelID
	}

	migratedToChannel2 := 0
	migratedFromChannel1 := 0
	excluded := map[int64]struct{}{1: {}}
	for hashKey, primary := range assigned {
		if primary != 1 {
			continue
		}
		migratedFromChannel1++
		_, primaryIndex, ok := ring.GetWithIndex(hashKey, nil)
		if !ok {
			t.Fatalf("GetWithIndex returned false for %s", hashKey)
		}
		fallback, _, err := ring.NextHealthy(primaryIndex, excluded, nil)
		if err != nil {
			t.Fatalf("NextHealthy returned error for %s: %v", hashKey, err)
		}
		if fallback == 1 {
			t.Fatalf("NextHealthy should not return excluded channel")
		}
		if fallback == 2 {
			migratedToChannel2++
		}
	}

	if migratedFromChannel1 == 0 {
		t.Fatal("expected some keys to map to channel 1")
	}
	ratio := float64(migratedToChannel2) / float64(migratedFromChannel1)
	if ratio < 0.5 {
		t.Fatalf("too few keys migrated to adjacent channel 2: %.3f", ratio)
	}
}

func TestBuildHashRingFromMappingsUsesChannelWeight(t *testing.T) {
	ring := BuildHashRingFromMappings([]config.ModelMappingSnapshot{
		{ChannelID: 1, Weight: 20, Status: config.StatusEnabled},
		{ChannelID: 2, Weight: 10, Status: config.StatusEnabled},
	})
	if ring.Len() == 0 {
		t.Fatal("expected virtual nodes on ring")
	}

	counts := map[int64]int{1: 0, 2: 0}
	for i := 0; i < 5000; i++ {
		channelID, ok := ring.Get("key-" + itoa(i))
		if !ok {
			t.Fatalf("Get returned false for sample %d", i)
		}
		counts[channelID]++
	}
	ratio1 := float64(counts[1]) / 5000.0
	if math.Abs(ratio1-2.0/3.0) > 0.08 {
		t.Fatalf("channel 1 ratio = %.3f, want ~0.667", ratio1)
	}
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	buf := make([]byte, 0, 12)
	for value > 0 {
		buf = append(buf, byte('0'+value%10))
		value /= 10
	}
	if negative {
		buf = append(buf, '-')
	}
	for i, j := 0, len(buf)-1; i < j; i, j = i+1, j-1 {
		buf[i], buf[j] = buf[j], buf[i]
	}
	return string(buf)
}
