package quota

import (
	"context"
	"fmt"
)

// PlanType represents different subscription tiers
type PlanType string

const (
	PlanFree       PlanType = "free"
	PlanPro        PlanType = "pro"
	PlanEnterprise PlanType = "enterprise"
)

// Compile-time check: ensure StaticPlanProvider implements PlanProvider
var _ PlanProvider = (*StaticPlanProvider)(nil)

// StaticPlanProvider provides plan limits from static configuration
// In production, replace with DatabasePlanProvider that queries PostgreSQL
type StaticPlanProvider struct {
	limits      map[PlanType]map[string]int
	defaultPlan PlanType
}

// NewStaticPlanProvider creates a plan provider with hardcoded limits
func NewStaticPlanProvider() *StaticPlanProvider {
	return &StaticPlanProvider{
		limits:      defaultPlanLimits,
		defaultPlan: PlanPro, // Default plan for all tenants
	}
}

// Default plan limits configuration
var defaultPlanLimits = map[PlanType]map[string]int{
	PlanFree: {
		"email":    100,
		"sms":      0, // Free plan cannot send SMS
		"whatsapp": 0, // Free plan cannot send WhatsApp
		"telegram": 50,
	},
	PlanPro: {
		"email":    500,
		"sms":      100,
		"whatsapp": 200,
		"telegram": 300,
	},
	PlanEnterprise: {
		"email":    10000,
		"sms":      5000,
		"whatsapp": 5000,
		"telegram": 5000,
	},
}

func (p *StaticPlanProvider) GetTenantPlan(ctx context.Context, tenantID string) (PlanType, error) {
	// TODO: In production, query database:
	// SELECT plan_type FROM tenants WHERE id = $1

	// For now, return default plan
	return p.defaultPlan, nil
}

func (p *StaticPlanProvider) GetLimit(plan PlanType, notificationType string) (int, error) {
	planConfig, ok := p.limits[plan]
	if !ok {
		return 0, fmt.Errorf("invalid plan type: %s", plan)
	}

	limit, ok := planConfig[notificationType]
	if !ok {
		return 0, fmt.Errorf("invalid notification type: %s", notificationType)
	}

	return limit, nil
}

func (p *StaticPlanProvider) SetDefaultPlan(plan PlanType) {
	p.defaultPlan = plan
}

func IsNotificationTypeAllowed(provider PlanProvider, plan PlanType, notificationType string) bool {
	limit, err := provider.GetLimit(plan, notificationType)
	if err != nil {
		return false
	}
	return limit > 0
}
