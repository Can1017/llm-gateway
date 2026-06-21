package circuitbreaker

// Observer receives upstream outcome signals for per-channel state machines (Step 6).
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

func (r *Registry) OnUpstreamSuccess(channelID int64) {
	_ = channelID
}

func (r *Registry) OnUpstreamFailure(channelID int64, reason FailureReason) {
	_ = channelID
	_ = reason
}
