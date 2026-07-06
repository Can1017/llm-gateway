// Package circuitbreaker maintains per-channel CLOSED / OPEN / HALF_OPEN state machines.
//
// Phase 1 stores state in process memory (map[channelId]*CircuitState). Router skips
// OPEN channels; HALF_OPEN allows probe traffic after cooldown. Optional RemoteStore
// hooks publish state snapshots for future Redis sync (circuit:channel:{id}).
package circuitbreaker
