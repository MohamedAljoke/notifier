package quota

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

var _ QuotaManager = (*RedisQuotaManager)(nil)

type RedisQuotaManager struct {
	client       *redis.Client
	planProvider PlanProvider
	reservations map[string]*QuotaReservationResponse
}

func NewRedisQuotaManager(client *redis.Client, planProvider PlanProvider) QuotaManager {
	return &RedisQuotaManager{
		client:       client,
		planProvider: planProvider,
		reservations: make(map[string]*QuotaReservationResponse),
	}
}

func (r *RedisQuotaManager) Reserve(ctx context.Context, req *QuotaReserveRequest) (*QuotaReservationResponse, error) {
	limit, err := r.getLimit(ctx, req.TenantID, req.NotificationType)
	if err != nil {
		return nil, err
	}

	if limit == 0 {
		return nil, fmt.Errorf("notification type '%s' not allowed for this plan", req.NotificationType)
	}

	key := r.buildQuotaKey(req.TenantID, req.NotificationType)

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
		req.Count,
		30*24*60*60,
	).Int()

	if err != nil {
		return nil, fmt.Errorf("redis eval failed: %w", err)
	}

	if result == -1 {
		return nil, fmt.Errorf("quota exceeded: limit is %d for %s", limit, req.NotificationType)
	}

	reservation := &QuotaReservationResponse{
		ID:               r.generateReservationID(),
		TenantID:         req.TenantID,
		NotificationType: req.NotificationType,
		Count:            req.Count,
		ReservedAt:       time.Now(),
	}

	r.reservations[reservation.ID] = reservation

	return reservation, nil
}

func (r *RedisQuotaManager) GetUsage(ctx context.Context, req *GetUsageRequest) (*GetUsageResponse, error) {
	limit, err := r.getLimit(ctx, req.TenantID, req.NotificationType)
	if err != nil {
		return nil, err
	}

	key := r.buildQuotaKey(req.TenantID, req.NotificationType)
	usage, err := r.client.Get(ctx, key).Int()
	if err == redis.Nil {
		usage = 0
	} else if err != nil {
		return nil, fmt.Errorf("failed to get usage: %w", err)
	}

	remaining := limit - usage
	if remaining < 0 {
		remaining = 0
	}

	return &GetUsageResponse{
		CurrentUsage: usage,
		Limit:        limit,
		Remaining:    remaining,
		ResetAt:      getStartOfNextMonth(),
	}, nil
}

func (r *RedisQuotaManager) Refund(ctx context.Context, reservationID string) error {
	reservation, exists := r.reservations[reservationID]
	if !exists {
		// Idempotent: already refunded or never existed
		return nil
	}

	// Step 2: Decrement Redis counter
	key := r.buildQuotaKey(reservation.TenantID, reservation.NotificationType)
	err := r.client.DecrBy(ctx, key, int64(reservation.Count)).Err()
	if err != nil {
		return fmt.Errorf("failed to refund quota: %w", err)
	}

	// Step 3: Remove reservation
	delete(r.reservations, reservationID)

	return nil
}

// getLimit retrieves quota limit for tenant's plan + notification type
func (r *RedisQuotaManager) getLimit(ctx context.Context, tenantID, notificationType string) (int, error) {
	// Step 1: Try to get plan from Redis cache
	cacheKey := fmt.Sprintf("tenant:plan:%s", tenantID)
	cachedPlan, err := r.client.Get(ctx, cacheKey).Result()

	var plan PlanType
	if err == redis.Nil {
		// Cache miss - get from plan provider (DI injected)
		plan, err = r.planProvider.GetTenantPlan(ctx, tenantID)
		if err != nil {
			return 0, fmt.Errorf("failed to get tenant plan: %w", err)
		}

		// Cache for 5 minutes
		r.client.Set(ctx, cacheKey, string(plan), 5*time.Minute)
	} else if err != nil {
		return 0, fmt.Errorf("failed to get cached plan: %w", err)
	} else {
		plan = PlanType(cachedPlan)
	}

	// Step 2: Get limit from plan provider (DI injected)
	return r.planProvider.GetLimit(plan, notificationType)
}

// buildQuotaKey builds Redis key for quota counter
func (r *RedisQuotaManager) buildQuotaKey(tenantID, notificationType string) string {
	month := time.Now().Format("2006-01") // e.g., "2025-09"
	return fmt.Sprintf("quota:monthly:%s:%s:%s", tenantID, notificationType, month)
}

// generateReservationID generates unique reservation ID
func (r *RedisQuotaManager) generateReservationID() string {
	return fmt.Sprintf("rsv_%d", time.Now().UnixNano())
}

// getStartOfNextMonth returns when quota resets
func getStartOfNextMonth() time.Time {
	now := time.Now()
	year, month, _ := now.Date()
	return time.Date(year, month+1, 1, 0, 0, 0, 0, now.Location())
}
