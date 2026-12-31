package router

import (
	"errors"
	"fmt"
	"hash/fnv"
	"sort"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
)

const (
	DefaultVnodeCount  = 150
	HashRingIndexUnset = -1
)

var ErrHashRingExhausted = errors.New("no healthy channel on hash ring")

type ringNode struct {
	hash      uint64
	channelID int64
}

// ConsistentHashRing maps affinity keys to physical channels using sorted virtual nodes.
type ConsistentHashRing struct {
	nodes []ringNode
}

func NewConsistentHashRing() *ConsistentHashRing {
	return &ConsistentHashRing{}
}

// Add places weighted virtual nodes for channelID on the ring.
func (ring *ConsistentHashRing) Add(channelID int64, weight int, vnodeCount int) {
	if channelID <= 0 {
		return
	}
	if weight <= 0 {
		weight = 1
	}
	if vnodeCount <= 0 {
		vnodeCount = DefaultVnodeCount
	}

	count := scaledVnodeCount(weight, vnodeCount)
	for i := 0; i < count; i++ {
		hash := hashVnode(channelID, i)
		ring.nodes = append(ring.nodes, ringNode{
			hash:      hash,
			channelID: channelID,
		})
	}
}

func (ring *ConsistentHashRing) Build() {
	sort.Slice(ring.nodes, func(i, j int) bool {
		if ring.nodes[i].hash == ring.nodes[j].hash {
			return ring.nodes[i].channelID < ring.nodes[j].channelID
		}
		return ring.nodes[i].hash < ring.nodes[j].hash
	})
}

func (ring *ConsistentHashRing) Len() int {
	return len(ring.nodes)
}

// Get returns the channel selected by clockwise lookup on the ring.
func (ring *ConsistentHashRing) Get(hashKey string) (int64, bool) {
	channelID, _, ok := ring.GetWithIndex(hashKey, nil)
	return channelID, ok
}

// GetWithIndex returns the selected channel and its ring index.
func (ring *ConsistentHashRing) GetWithIndex(hashKey string, skip func(int64) bool) (int64, int, bool) {
	if len(ring.nodes) == 0 {
		return 0, HashRingIndexUnset, false
	}
	return ring.selectFromIndex(ring.indexFor(hashKey), skip)
}

// GetSkipping walks clockwise from hashKey until skip(channelID) is false.
func (ring *ConsistentHashRing) GetSkipping(hashKey string, skip func(int64) bool) (int64, bool) {
	channelID, _, ok := ring.GetWithIndex(hashKey, skip)
	return channelID, ok
}

// NextHealthy steps clockwise from startRingIndex to the next node that passes health checks.
func (ring *ConsistentHashRing) NextHealthy(
	startRingIndex int,
	excluded map[int64]struct{},
	isHealthy func(int64) bool,
) (int64, int, error) {
	if len(ring.nodes) == 0 {
		return 0, HashRingIndexUnset, ErrHashRingExhausted
	}
	if startRingIndex < 0 || startRingIndex >= len(ring.nodes) {
		return 0, HashRingIndexUnset, ErrHashRingExhausted
	}

	skip := func(channelID int64) bool {
		if excluded != nil {
			if _, ok := excluded[channelID]; ok {
				return true
			}
		}
		if isHealthy != nil && !isHealthy(channelID) {
			return true
		}
		return false
	}

	start := (startRingIndex + 1) % len(ring.nodes)
	failedChannelID := ring.nodes[startRingIndex].channelID
	// 物理去重-快速推进指针，避免重复尝试不可用渠道
	for ring.nodes[start].channelID == failedChannelID {
		next := (start + 1) % len(ring.nodes)
		if next == startRingIndex {
			break
		}
		start = next
	}

	channelID, ringIndex, ok := ring.selectFromIndex(start, skip)
	if !ok {
		return 0, startRingIndex, ErrHashRingExhausted
	}
	return channelID, ringIndex, nil
}

func (ring *ConsistentHashRing) indexFor(hashKey string) int {
	point := fnv1a64(hashKey)
	idx := sort.Search(len(ring.nodes), func(i int) bool {
		return ring.nodes[i].hash >= point
	})
	if idx >= len(ring.nodes) {
		return 0
	}
	return idx
}

func (ring *ConsistentHashRing) selectFromIndex(startIndex int, skip func(int64) bool) (int64, int, bool) {
	if len(ring.nodes) == 0 {
		return 0, HashRingIndexUnset, false
	}

	for i := 0; i < len(ring.nodes); i++ {
		idx := (startIndex + i) % len(ring.nodes)
		channelID := ring.nodes[idx].channelID
		if skip != nil && skip(channelID) {
			continue
		}
		return channelID, idx, true
	}
	return 0, startIndex, false
}

func BuildHashRingFromMappings(mappings []config.ModelMappingSnapshot) *ConsistentHashRing {
	ring := NewConsistentHashRing()
	seen := make(map[int64]int, len(mappings))
	for _, mapping := range mappings {
		weight := normalizedWeight(mapping.Weight)
		if existing, ok := seen[mapping.ChannelID]; ok {
			if weight > existing {
				seen[mapping.ChannelID] = weight
			}
			continue
		}
		seen[mapping.ChannelID] = weight
	}
	for channelID, weight := range seen {
		ring.Add(channelID, weight, DefaultVnodeCount)
	}
	ring.Build()
	return ring
}

func scaledVnodeCount(weight int, baseVnodeCount int) int {
	count := baseVnodeCount * weight / 10
	if count < 1 {
		return 1
	}
	return count
}

func hashVnode(channelID int64, replica int) uint64 {
	return fnv1a64(fmt.Sprintf("%d:%d", channelID, replica))
}

func fnv1a64(value string) uint64 {
	hasher := fnv.New64a()
	_, _ = hasher.Write([]byte(value))
	// Sequential decimal replica IDs share long prefixes. Mix the high
	// bits too, or a few adjacent replicas own most of the circle.
	x := hasher.Sum64()
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}
