package router

import "context"

type contextKey struct{}

var channelRouteKey = contextKey{}

type ChannelRoute struct {
	ChannelID           int64
	ChannelName         string
	Provider            string
	BaseURL             string
	UpstreamKeyID       int64
	UpstreamKey         string
	UpstreamKeyPrefix   string
	UpstreamModelName   string
	ModelType           string
	HashKey             string
	RingIndex           int
	FirstChunkTimeoutMs int
	ConnectTimeoutMs    int
	ReadTimeoutMs       int
}

func WithChannelRoute(ctx context.Context, route ChannelRoute) context.Context {
	return context.WithValue(ctx, channelRouteKey, route)
}

func ChannelRouteFromContext(ctx context.Context) (ChannelRoute, bool) {
	value, ok := ctx.Value(channelRouteKey).(ChannelRoute)
	return value, ok
}
