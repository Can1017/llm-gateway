package circuitbreaker

import "time"

type failureRecord struct {
	at     time.Time
	reason FailureReason
}

// CircuitState is the in-process state machine for one upstream channel.
type CircuitState struct {
	state               string
	consecutiveFailures int
	failures            []failureRecord
	openedAt            time.Time
}

func newCircuitState() *CircuitState {
	return &CircuitState{state: StateClosed}
}

func (s *CircuitState) currentState(now time.Time, cfg Config) string {
	s.advanceIfCooldownExpired(now, cfg.OpenCooldown)
	return s.state
}

func (s *CircuitState) advanceIfCooldownExpired(now time.Time, cooldown time.Duration) {
	if s.state != StateOpen {
		return
	}
	if cooldown <= 0 {
		s.state = StateHalfOpen
		s.consecutiveFailures = 0
		return
	}
	if !s.openedAt.IsZero() && now.Sub(s.openedAt) >= cooldown {
		s.state = StateHalfOpen
		s.consecutiveFailures = 0
	}
}

func (s *CircuitState) onSuccess(now time.Time, cfg Config) (from, to string) {
	s.advanceIfCooldownExpired(now, cfg.OpenCooldown)
	from = s.state

	switch s.state {
	case StateHalfOpen:
		s.resetClosed()
	case StateClosed:
		s.consecutiveFailures = 0
	}

	return from, s.state
}

func (s *CircuitState) onFailure(now time.Time, reason FailureReason, cfg Config) (from, to string, tripped bool) {
	s.advanceIfCooldownExpired(now, cfg.OpenCooldown)
	from = s.state

	switch s.state {
	case StateHalfOpen:
		s.tripOpen(now)
		return from, s.state, true
	case StateOpen:
		return from, s.state, false
	}

	s.recordFailure(now, reason, cfg)
	if s.shouldTrip(cfg) {
		s.tripOpen(now)
		return from, s.state, true
	}
	return from, s.state, false
}

func (s *CircuitState) recordFailure(now time.Time, reason FailureReason, cfg Config) {
	s.consecutiveFailures++
	s.failures = append(s.failures, failureRecord{at: now, reason: reason})
	s.pruneFailures(now, cfg.FailureWindow)
}

func (s *CircuitState) pruneFailures(now time.Time, window time.Duration) {
	if window <= 0 || len(s.failures) == 0 {
		return
	}
	cutoff := now.Add(-window)
	kept := s.failures[:0]
	for _, failure := range s.failures {
		if failure.at.After(cutoff) {
			kept = append(kept, failure)
		}
	}
	s.failures = kept
}

func (s *CircuitState) shouldTrip(cfg Config) bool {
	if cfg.ConsecutiveFailureThreshold > 0 && s.consecutiveFailures >= cfg.ConsecutiveFailureThreshold {
		return true
	}
	if cfg.FailureCountThreshold > 0 && len(s.failures) >= cfg.FailureCountThreshold {
		return true
	}
	if cfg.FirstChunkTimeoutThreshold > 0 && s.firstChunkTimeoutCount() >= cfg.FirstChunkTimeoutThreshold {
		return true
	}
	return false
}

func (s *CircuitState) firstChunkTimeoutCount() int {
	count := 0
	for _, failure := range s.failures {
		if failure.reason == FailureFirstChunkTimeout {
			count++
		}
	}
	return count
}

func (s *CircuitState) tripOpen(now time.Time) {
	s.state = StateOpen
	s.openedAt = now
}

func (s *CircuitState) resetClosed() {
	s.state = StateClosed
	s.consecutiveFailures = 0
	s.failures = s.failures[:0]
	s.openedAt = time.Time{}
}

func (s *CircuitState) setState(state string, now time.Time) {
	s.state = state
	switch state {
	case StateClosed:
		s.consecutiveFailures = 0
		s.failures = s.failures[:0]
		s.openedAt = time.Time{}
	case StateOpen:
		if s.openedAt.IsZero() {
			s.openedAt = now
		}
	case StateHalfOpen:
		s.consecutiveFailures = 0
	}
}
