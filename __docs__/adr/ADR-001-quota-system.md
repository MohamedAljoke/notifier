# ADR 001: Quota Management System with Redis

**Status**: Accepted
**Date**: 2025-10-01
**Deciders**: System Architect

## Context

The notification system needs to enforce quota limits per tenant based on their subscription plan. Requirements:
- Fast quota checks (< 10ms)
- Atomic operations to prevent race conditions
- Support multiple billing models (Free, Pro, Pay-as-you-go)
- Different limits per notification type (email, SMS, WhatsApp)
- Monthly quota resets

## Decision

We will use **Redis as the primary quota counter** with a hybrid approach:
- Redis for real-time counting (hot path)
- PostgreSQL for configuration and audit trail (cold path)
- Lua scripts for atomic check-and-increment operations

### Architecture

```
Manager Service
    ↓
QuotaManager (Interface)
    ↓
RedisQuotaBackend ← PlanProvider (Interface)
    ↓                   ↓
Redis (counter)    StaticPlanProvider / DatabasePlanProvider
```

### Key Design Decisions

**1. Redis Key Structure**
```
quota:monthly:{tenant_id}:{type}:{YYYY-MM}
Example: quota:monthly:tenant-123:email:2025-10
```

**2. Atomic Operations with Lua**
```lua
local current = redis.call('GET', key) or 0
if current + count <= limit then
    redis.call('INCRBY', key, count)
    return new_value
else
    return -1  -- quota exceeded
end
```

**3. Reservation Pattern**
- Reserve quota BEFORE queueing to RabbitMQ
- Refund quota if queueing fails
- Idempotent refund operations

**4. Plan Configuration (Dependency Injection)**
```go
type PlanProvider interface {
    GetTenantPlan(ctx, tenantID) (PlanType, error)
    GetLimit(plan, notifType) (int, error)
}
```

Allows swapping:
- `StaticPlanProvider` (hardcoded limits) → Production
- `DatabasePlanProvider` (PostgreSQL) → Production
- `MockPlanProvider` → Testing

## Consequences

### Positive
✅ Sub-5ms quota checks (Redis in-memory)
✅ Atomic operations prevent double-counting
✅ Auto-reset via Redis TTL (no cron jobs)
✅ Pluggable plan providers (DI pattern)
✅ Easy to test with mocks
✅ Horizontal scaling (Redis cluster)

### Negative
❌ Redis dependency (single point of failure)
❌ Eventual consistency (Redis → PostgreSQL sync needed)
❌ Memory usage scales with tenant count
❌ Complex refund logic for failures

### Mitigations
- Redis persistence with AOF (append-only file)
- Fallback to PostgreSQL if Redis is down
- Background reconciliation job
- Monitor Redis memory usage

## Alternatives Considered

### 1. PostgreSQL Only
**Rejected**: Too slow (50-100ms per check), row-level locking contention

### 2. DynamoDB with Optimistic Locking
**Considered**: Good for AWS deployments, but adds cloud dependency and cost

### 3. In-Memory (No Persistence)
**Rejected**: Data loss on restart, can't scale horizontally

## Examples

### Free Plan (100 emails/month)
```go
planLimits[PlanFree] = {
    "email": 100,
    "sms": 0,      // Not allowed
    "whatsapp": 0, // Not allowed
}
```

### Pro Plan (500 emails/month)
```go
planLimits[PlanPro] = {
    "email": 500,
    "sms": 100,
    "whatsapp": 200,
}
```

### Usage Flow
```go
// 1. Reserve quota
reservation, err := quotaManager.Reserve(ctx, &QuotaReserveRequest{
    TenantID: "tenant-123",
    NotificationType: "email",
    Count: 1,
})

// 2. Publish to RabbitMQ
err = rabbitmq.Publish(ctx, msg)
if err != nil {
    // 3. Refund on failure
    quotaManager.Refund(ctx, reservation.ID)
}
```

## References
- [Redis Atomic Operations](https://redis.io/docs/manual/programmability/)
- [Stripe Quota Management](https://stripe.com/docs/billing/subscriptions/usage-based)
- Code: `services/manager/internal/quota/`
