package quota

import (
	"context"
	"fmt"
	"time"
)

var _ QuotaManager = (*quotaManager)(nil)

type quotaManager struct {
	storage      QuotaStorage
	planProvider PlanProvider
	reservations map[string]*QuotaReservationResponse
}

// NewQuotaManager creates a new quota manager with injected storage
func NewQuotaManager(storage QuotaStorage, planProvider PlanProvider) QuotaManager {
	return &quotaManager{
		storage:      storage,
		planProvider: planProvider,
		reservations: make(map[string]*QuotaReservationResponse),
	}
}

func (q *quotaManager) Reserve(ctx context.Context, req *QuotaReserveRequest) (*QuotaReservationResponse, error) {
	limit, err := q.getLimit(ctx, req.TenantID, req.NotificationType)
	if err != nil {
		return nil, err
	}

	if limit == 0 {
		return nil, fmt.Errorf("notification type '%s' not allowed for this plan", req.NotificationType)
	}

	key := buildQuotaKey(req.TenantID, req.NotificationType)

	// Use storage interface instead of direct Redis calls
	_, err = q.storage.IncrementUsage(ctx, key, req.Count, limit, 30*24*60*60)
	if err != nil {
		return nil, fmt.Errorf("failed to reserve quota: %w", err)
	}

	reservation := &QuotaReservationResponse{
		ID:               generateReservationID(),
		TenantID:         req.TenantID,
		NotificationType: req.NotificationType,
		Count:            req.Count,
		ReservedAt:       time.Now(),
	}

	q.reservations[reservation.ID] = reservation

	return reservation, nil
}

func (q *quotaManager) GetUsage(ctx context.Context, req *GetUsageRequest) (*GetUsageResponse, error) {
	limit, err := q.getLimit(ctx, req.TenantID, req.NotificationType)
	if err != nil {
		return nil, err
	}

	key := buildQuotaKey(req.TenantID, req.NotificationType)
	usage, err := q.storage.GetUsage(ctx, key)
	if err != nil {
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

func (q *quotaManager) Refund(ctx context.Context, reservationID string) error {
	reservation, exists := q.reservations[reservationID]
	if !exists {
		// Idempotent: already refunded or never existed
		return nil
	}

	// Decrement usage via storage interface
	key := buildQuotaKey(reservation.TenantID, reservation.NotificationType)
	err := q.storage.DecrementUsage(ctx, key, reservation.Count)
	if err != nil {
		return fmt.Errorf("failed to refund quota: %w", err)
	}

	// Remove reservation
	delete(q.reservations, reservationID)

	return nil
}

// getLimit retrieves quota limit for tenant's plan + notification type
func (q *quotaManager) getLimit(ctx context.Context, tenantID, notificationType string) (int, error) {
	// Try to get plan from cache
	cacheKey := fmt.Sprintf("tenant:plan:%s", tenantID)
	cachedPlan, err := q.storage.Get(ctx, cacheKey)

	var plan PlanType
	if err != nil || cachedPlan == "" {
		// Cache miss - get from plan provider (DI injected)
		plan, err = q.planProvider.GetTenantPlan(ctx, tenantID)
		if err != nil {
			return 0, fmt.Errorf("failed to get tenant plan: %w", err)
		}

		// Cache for 5 minutes
		q.storage.SetWithTTL(ctx, cacheKey, string(plan), 5*60)
	} else {
		plan = PlanType(cachedPlan)
	}

	// Get limit from plan provider
	return q.planProvider.GetLimit(plan, notificationType)
}

// buildQuotaKey builds Redis key for quota counter
func buildQuotaKey(tenantID, notificationType string) string {
	month := time.Now().Format("2006-01") // e.g., "2025-09"
	return fmt.Sprintf("quota:monthly:%s:%s:%s", tenantID, notificationType, month)
}

// generateReservationID generates unique reservation ID
func generateReservationID() string {
	return fmt.Sprintf("rsv_%d", time.Now().UnixNano())
}

// getStartOfNextMonth returns when quota resets
func getStartOfNextMonth() time.Time {
	now := time.Now()
	year, month, _ := now.Date()
	return time.Date(year, month+1, 1, 0, 0, 0, 0, now.Location())
}
