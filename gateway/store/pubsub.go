package store

import (
	"context"

	"github.com/redis/go-redis/v9"
)

func (s *RedisStore) Subscribe(ctx context.Context, channels ...string) *redis.PubSub {
	return s.client.Subscribe(ctx, channels...)
}
