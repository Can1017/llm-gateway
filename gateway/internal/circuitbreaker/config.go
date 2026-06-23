package circuitbreaker

import "time"

// Config controls per-channel failure windows and trip thresholds.
type Config struct {
	// FailureWindow is the sliding window for error-rate and timeout counts.
	FailureWindow time.Duration
	// FailureCountThreshold opens the circuit when failures in the window reach this count.
	FailureCountThreshold int
	// ConsecutiveFailureThreshold opens the circuit after this many back-to-back failures.
	ConsecutiveFailureThreshold int
	// FirstChunkTimeoutThreshold opens the circuit when first-chunk timeouts in the window reach this count.
	FirstChunkTimeoutThreshold int
	// OpenCooldown is how long an OPEN circuit waits before entering HALF_OPEN.
	OpenCooldown time.Duration
}

func DefaultConfig() Config {
	return Config{
		FailureWindow:               60 * time.Second,
		FailureCountThreshold:       5,
		ConsecutiveFailureThreshold: 3,
		FirstChunkTimeoutThreshold:  3,
		OpenCooldown:                30 * time.Second,
	}
}
