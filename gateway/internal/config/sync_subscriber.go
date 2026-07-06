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

	for {
		if err := s.runOnce(ctx); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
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

func (s *Subscriber) runOnce(ctx context.Context) error {
	pubsub := s.redis.Subscribe(ctx, RedisGatewayConfigSyncTopic)
	defer func() {
		_ = pubsub.Close()
	}()

	s.logger.Printf("config sync subscriber listening on %s", RedisGatewayConfigSyncTopic)

	ch := pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case msg, ok := <-ch:
			if !ok {
				return redis.ErrClosed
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
