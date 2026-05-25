package cache

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

const opTimeout = 50 * time.Millisecond

type Cache interface {
	Get(ctx context.Context, key string) ([]byte, bool)
	Set(ctx context.Context, key string, val []byte, ttl time.Duration)
	Del(ctx context.Context, keys ...string)
	AddToSet(ctx context.Context, setKey, member string, ttl time.Duration)
	PopSet(ctx context.Context, setKey string) []string
}

type RedisCache struct {
	client *redis.Client
}

func NewRedis(addr string) (*RedisCache, error) {
	client := redis.NewClient(&redis.Options{Addr: addr})
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, err
	}
	return &RedisCache{client: client}, nil
}

func (c *RedisCache) Get(ctx context.Context, key string) ([]byte, bool) {
	ctx, cancel := context.WithTimeout(ctx, opTimeout)
	defer cancel()
	val, err := c.client.Get(ctx, key).Bytes()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			slog.Warn("cache get failed", "key", key, "err", err)
		}
		return nil, false
	}
	return val, true
}

func (c *RedisCache) Set(ctx context.Context, key string, val []byte, ttl time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, opTimeout)
	defer cancel()
	if err := c.client.Set(ctx, key, val, ttl).Err(); err != nil {
		slog.Warn("cache set failed", "key", key, "err", err)
	}
}

func (c *RedisCache) Del(ctx context.Context, keys ...string) {
	if len(keys) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, opTimeout)
	defer cancel()
	if err := c.client.Del(ctx, keys...).Err(); err != nil {
		slog.Warn("cache del failed", "keys", keys, "err", err)
	}
}

func (c *RedisCache) AddToSet(ctx context.Context, setKey, member string, ttl time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, opTimeout)
	defer cancel()
	pipe := c.client.TxPipeline()
	pipe.SAdd(ctx, setKey, member)
	pipe.Expire(ctx, setKey, ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		slog.Warn("cache sadd failed", "set", setKey, "err", err)
	}
}

func (c *RedisCache) PopSet(ctx context.Context, setKey string) []string {
	ctx, cancel := context.WithTimeout(ctx, opTimeout)
	defer cancel()
	pipe := c.client.TxPipeline()
	membersCmd := pipe.SMembers(ctx, setKey)
	pipe.Del(ctx, setKey)
	if _, err := pipe.Exec(ctx); err != nil {
		slog.Warn("cache popset failed", "set", setKey, "err", err)
		return nil
	}
	return membersCmd.Val()
}

func (c *RedisCache) Close() error {
	return c.client.Close()
}

type Noop struct{}

func (Noop) Get(context.Context, string) ([]byte, bool)              { return nil, false }
func (Noop) Set(context.Context, string, []byte, time.Duration)      {}
func (Noop) Del(context.Context, ...string)                          {}
func (Noop) AddToSet(context.Context, string, string, time.Duration) {}
func (Noop) PopSet(context.Context, string) []string                 { return nil }
