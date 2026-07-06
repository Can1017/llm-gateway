package circuitbreaker

// Observer receives upstream outcome signals for per-channel state machines.
type Observer interface {
	OnUpstreamSuccess(channelID int64)
	OnUpstreamFailure(channelID int64, reason FailureReason)
}

type FailureReason string

const (
	FailureFirstChunkTimeout FailureReason = "first_chunk_timeout"
	FailureUpstreamHTTP      FailureReason = "upstream_http_error"
	FailureUpstreamStream    FailureReason = "upstream_stream_error"
)
