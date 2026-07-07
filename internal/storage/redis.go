package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisStorage struct {
	client *redis.Client
}

func NewRedisStorage(host, port, password string) (*RedisStorage, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%s", host, port),
		Password: password,
		DB:       0,
	})

	ctx := context.Background()
	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("failed to connect to Redis: %w", err)
	}

	return &RedisStorage{client: client}, nil
}

// IsBlocked checks whether the key is in the block list.
func (r *RedisStorage) IsBlocked(key string) (bool, error) {
	ctx := context.Background()
	exists, err := r.client.Exists(ctx, blockKey(key)).Result()
	if err != nil {
		return false, err
	}
	return exists > 0, nil
}

// Increment atomically increments the request counter for the key within the
// given expiry window. The expiry is only set on the first increment so the
// window is fixed, not sliding.
func (r *RedisStorage) Increment(key string, expiry time.Duration) (int64, error) {
	ctx := context.Background()

	// Lua script ensures atomicity: set TTL only when the key is first created.
	script := redis.NewScript(`
		local current = redis.call('INCR', KEYS[1])
		if current == 1 then
			redis.call('EXPIRE', KEYS[1], ARGV[1])
		end
		return current
	`)

	result, err := script.Run(ctx, r.client, []string{rateKey(key)}, int(expiry.Seconds())).Int64()
	if err != nil {
		return 0, fmt.Errorf("increment script: %w", err)
	}

	return result, nil
}

// Block marks a key as blocked for the given duration.
func (r *RedisStorage) Block(key string, duration time.Duration) error {
	ctx := context.Background()
	return r.client.Set(ctx, blockKey(key), 1, duration).Err()
}

func rateKey(key string) string  { return "rate:" + key }
func blockKey(key string) string { return "block:" + key }
