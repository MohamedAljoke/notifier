package cache

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

// RedisClient wraps redis.Client and provides quota-specific operations
type RedisClient struct {
	client *redis.Client
}

// NewRedisClient creates a new Redis client wrapper
func NewRedisClient(client *redis.Client) *RedisClient {
	return &RedisClient{client: client}
}

// IncrementUsage atomically increments usage with limit check using Lua script
func (r *RedisClient) IncrementUsage(ctx context.Context, key string, increment int, limit int, ttlSeconds int) (int, error) {
	script := `
		local key = KEYS[1]
		local limit = tonumber(ARGV[1])
		local count = tonumber(ARGV[2])
		local ttl = tonumber(ARGV[3])

		local current = tonumber(redis.call('GET', key) or 0)

		if current + count <= limit then
			local new_value = redis.call('INCRBY', key, count)
			redis.call('EXPIRE', key, ttl)
			return new_value
		else
			return -1
		end
	`

	result, err := r.client.Eval(ctx, script,
		[]string{key},
		limit,
		increment,
		ttlSeconds,
	).Int()

	if err != nil {
		return 0, fmt.Errorf("redis eval failed: %w", err)
	}

	if result == -1 {
		return 0, fmt.Errorf("quota exceeded: limit is %d", limit)
	}

	return result, nil
}

// GetUsage retrieves current usage for a key
func (r *RedisClient) GetUsage(ctx context.Context, key string) (int, error) {
	val, err := r.client.Get(ctx, key).Int()
	if err == redis.Nil {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("failed to get usage: %w", err)
	}
	return val, nil
}

// DecrementUsage atomically decrements usage counter
func (r *RedisClient) DecrementUsage(ctx context.Context, key string, decrement int) error {
	err := r.client.DecrBy(ctx, key, int64(decrement)).Err()
	if err != nil {
		return fmt.Errorf("failed to decrement usage: %w", err)
	}
	return nil
}

// SetWithTTL stores a value with expiration
func (r *RedisClient) SetWithTTL(ctx context.Context, key string, value string, ttlSeconds int) error {
	err := r.client.Set(ctx, key, value, 0).Err()
	if err != nil {
		return fmt.Errorf("failed to set value: %w", err)
	}

	if ttlSeconds > 0 {
		err = r.client.Expire(ctx, key, 0).Err()
		if err != nil {
			return fmt.Errorf("failed to set TTL: %w", err)
		}
	}

	return nil
}

// Get retrieves a value by key
func (r *RedisClient) Get(ctx context.Context, key string) (string, error) {
	val, err := r.client.Get(ctx, key).Result()
	if err == redis.Nil {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("failed to get value: %w", err)
	}
	return val, nil
}

// GetRawClient returns the underlying redis client for advanced operations
func (r *RedisClient) GetRawClient() *redis.Client {
	return r.client
}
