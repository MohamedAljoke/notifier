package quota

import (
	"context"
	"time"
)

type QuotaManager interface {
	Reserve(ctx context.Context, req *QuotaReserveRequest) (*QuotaReservationResponse, error)
	GetUsage(ctx context.Context, req *GetUsageRequest) (*GetUsageResponse, error)
	Refund(ctx context.Context, reservationID string) error
}

type PlanProvider interface {
	GetTenantPlan(ctx context.Context, tenantID string) (PlanType, error)
	GetLimit(plan PlanType, notificationType string) (int, error)
}

type QuotaReservationResponse struct {
	ID               string
	TenantID         string
	NotificationType string
	Count            int
	ReservedAt       time.Time
}

type QuotaReserveRequest struct {
	TenantID         string
	NotificationType string
	Count            int
}

type GetUsageRequest struct {
	TenantID         string
	NotificationType string
}

type GetUsageResponse struct {
	CurrentUsage int
	Limit        int
	Remaining    int
	ResetAt      time.Time
}
