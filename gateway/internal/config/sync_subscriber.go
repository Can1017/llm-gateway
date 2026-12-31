package config

import (
	"context"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

type pubSubClient interface {
	Subscribe(ctx context.Context, channels ...string) *redis.PubSub
}

type Subscriber struct {
	redis   pubSubClient
	handler *SyncHandler
	logger  logger
}

func NewSubscriber(redis pubSubClient, handler *SyncHandler, lg *log.Logger) *Subscriber {
	if lg == nil {
		lg = log.Default()
	}
	return &Subscriber{
		redis:   redis,
		handler: handler,
		logger:  lg,
	}
}

func (s *Subscriber) Run(ctx context.Context) error {
	if s == nil || s.redis == nil || s.handler == nil {
		return nil
	}

	reconnecting := false
	for {
		if err := s.runOnce(ctx, reconnecting); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			reconnecting = true
			s.logger.Printf("config sync subscriber disconnected: %v", err)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
			}
			continue
		}
		return nil
	}
}

func (s *Subscriber) runOnce(ctx context.Context, reconnecting bool) error {
	pubsub := s.redis.Subscribe(ctx, RedisGatewayConfigSyncTopic)
	defer func() {
		_ = pubsub.Close()
	}()

	if _, err := pubsub.Receive(ctx); err != nil {
		return err
	}
	if reconnecting {
		s.handler.OnReconnect()
	}

	s.logger.Printf("config sync subscriber listening on %s", RedisGatewayConfigSyncTopic)

	// go-redis automatically reconnects without closing the message channel.
	// Receive above consumed the initial acknowledgement. Subsequent
	// subscribe acknowledgements mark a gap in this best-effort feed.
	ch := pubsub.ChannelWithSubscriptions()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case item, ok := <-ch:
			if !ok {
				return redis.ErrClosed
			}
			if ack, ok := item.(*redis.Subscription); ok && ack.Kind == "subscribe" {
				s.handler.OnReconnect()
				continue
			}
			msg, ok := item.(*redis.Message)
			if !ok {
				continue
			}
			event, err := ParseChangeEvent(msg.Payload)
			if err != nil {
				s.logger.Printf("config sync: invalid payload: %v payload=%q", err, msg.Payload)
				continue
			}
			s.handler.Handle(event)
		}
	}
}
