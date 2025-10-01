package quota

import "context"

type QuotaStorage interface {
	IncrementUsage(ctx context.Context, key string, increment int, limit int, ttlSeconds int) (int, error)
	GetUsage(ctx context.Context, key string) (int, error)
	DecrementUsage(ctx context.Context, key string, decrement int) error
	SetWithTTL(ctx context.Context, key string, value string, ttlSeconds int) error
	Get(ctx context.Context, key string) (string, error)
}
