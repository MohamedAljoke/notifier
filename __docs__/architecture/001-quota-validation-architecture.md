# ADR 001: Quota & Validation Architecture

**Status**: Accepted
**Date**: 2025-09-30
**Decision Makers**: System Architect

## Context

The notification system needs a robust, flexible quota management system that:
- Supports multiple billing models (Free, Pro, Pay-as-you-go, Enterprise)
- Handles different notification types (email, SMS, WhatsApp, Telegram) with independent limits
- Prevents quota exhaustion but allows quota checking for UX (disable send button)
- Handles failures gracefully (refund quota on send failure)
- Scales to handle high throughput
- Easy to extend with new billing models

## Decision

### Validation Pipeline (4-Layer Architecture)

```mermaid
flowchart TD
    Client[Client Request]

    subgraph Gateway["API Gateway (Layer 1 & 2)"]
        Auth[1. JWT Validation<br/>- Signature check<br/>- Expiry check<br/>- Extract tenant_id]
        RateLimit[2. Rate Limiting<br/>- Redis-based<br/>- Per-tenant/IP<br/>- Prevents abuse]
    end

    subgraph Orchestrator["Orchestrator (Layer 3 & 4)"]
        AuthZ[3. Authorization<br/>- Can send this type?<br/>- Feature flags]
        Quota[4. Quota Validation<br/>- Strategy pattern<br/>- Reserve quota<br/>- Transaction]
    end

    Queue[RabbitMQ]
    Worker[Workers]

    Client --> Auth
    Auth -->|Valid| RateLimit
    Auth -->|Invalid| Reject1[401 Unauthorized]

    RateLimit -->|OK| AuthZ
    RateLimit -->|Exceeded| Reject2[429 Too Many Requests]

    AuthZ -->|Allowed| Quota
    AuthZ -->|Forbidden| Reject3[403 Forbidden]

    Quota -->|Available| Reserve[Reserve Quota]
    Quota -->|Exceeded| Reject4[402 Payment Required<br/>or 429 Quota Exceeded]

    Reserve --> Queue
    Queue --> Worker

    Worker -->|Success| Confirm[Confirm Quota Usage]
    Worker -->|Failure| Refund[Refund Quota]
```

### Layer Responsibilities

#### Layer 1: Authentication (Gateway)
- **Purpose**: Verify identity, extract tenant context
- **Technology**: JWT validation (in-memory, no DB call)
- **Speed**: < 1ms
- **Failure**: 401 Unauthorized

#### Layer 2: Rate Limiting (Gateway)
- **Purpose**: Prevent abuse, DDoS protection
- **Technology**: Redis sliding window or token bucket
- **Limits**: 100 req/min per tenant, 1000 req/min per IP
- **Speed**: < 5ms (Redis in-memory)
- **Failure**: 429 Too Many Requests

#### Layer 3: Authorization (Orchestrator)
- **Purpose**: Check if tenant's plan allows this notification type
- **Example**: Free plan can't send SMS, only email
- **Technology**: In-memory plan config or Redis cache
- **Speed**: < 2ms
- **Failure**: 403 Forbidden

#### Layer 4: Quota Validation (Orchestrator → QuotaService)
- **Purpose**: Enforce usage limits and billing
- **Technology**: Strategy pattern with Redis + PostgreSQL
- **Speed**: < 20ms (Redis read + Lua script)
- **Failure**: 402 Payment Required or 429 Quota Exceeded

---

## Quota Service Architecture

### Strategy Pattern for Billing Models

```go
// Core abstraction
type QuotaStrategy interface {
    // Check quota without reservation (for UI)
    Check(ctx context.Context, req *QuotaCheckRequest) (*QuotaStatus, error)

    // Reserve quota before queueing (transactional)
    Reserve(ctx context.Context, req *QuotaReserveRequest) (*Reservation, error)

    // Confirm quota after successful send
    Confirm(ctx context.Context, reservationID string) error

    // Refund quota on failure
    Refund(ctx context.Context, reservationID string) error
}

type QuotaCheckRequest struct {
    TenantID         string
    NotificationType NotificationType
    Count            int
}

type QuotaStatus struct {
    Allowed          bool
    Remaining        int              // -1 for unlimited (pay-as-you-go with balance)
    Limit            int              // total limit for this period
    ResetAt          time.Time        // when quota resets
    CurrentUsage     int
    EstimatedCost    float64          // for pay-as-you-go
    BlockReason      string           // "quota_exceeded", "insufficient_balance"
}

type Reservation struct {
    ID               string
    TenantID         string
    NotificationType NotificationType
    Count            int
    ReservedAt       time.Time
    ExpiresAt        time.Time        // auto-refund after 5min
    Status           ReservationStatus // pending, confirmed, refunded
}
```

### Supported Billing Models

#### 1. Plan-Based Strategy (Free/Pro/Enterprise)

**Configuration**:
```json
{
  "plan": "pro",
  "limits": {
    "email": {
      "monthly": 500,
      "daily": 50,
      "hourly": 10
    },
    "sms": {
      "monthly": 100,
      "daily": 20,
      "hourly": 5
    },
    "whatsapp": {
      "monthly": 200,
      "daily": 30
    }
  }
}
```

**Implementation**:
- Redis counters: `quota:monthly:{tenant_id}:{type}:{YYYY-MM}`
- Atomic increment with Lua script
- Hard limits enforced
- Quota resets automatically (Redis TTL)

**Refund Logic**:
```go
// On worker failure
func (s *PlanBasedStrategy) Refund(ctx context.Context, reservationID string) error {
    reservation := s.getReservation(reservationID)

    // Decrement Redis counter
    key := fmt.Sprintf("quota:monthly:%s:%s:%s",
        reservation.TenantID,
        reservation.NotificationType,
        currentMonth())

    s.redis.DecrBy(ctx, key, reservation.Count)

    // Mark reservation as refunded
    s.updateReservationStatus(reservationID, StatusRefunded)

    return nil
}
```

#### 2. Pay-As-You-Go Strategy

**Configuration**:
```json
{
  "plan": "pay_as_you_go",
  "balance": 50.00,
  "pricing": {
    "email": 0.001,
    "sms": 0.05,
    "whatsapp": 0.02,
    "telegram": 0.015
  }
}
```

**Implementation**:
- Check balance >= estimated_cost
- Reserve funds in billing service (pessimistic lock)
- No hard quota limits (unlimited if balance > 0)
- Charge after successful delivery

**Refund Logic**:
```go
func (s *PayAsYouGoStrategy) Refund(ctx context.Context, reservationID string) error {
    reservation := s.getReservation(reservationID)

    // Release held funds in billing service
    cost := s.calculateCost(reservation.NotificationType, reservation.Count)

    err := s.billingClient.ReleaseFunds(ctx, &ReleaseRequest{
        HoldID:   reservationID,
        TenantID: reservation.TenantID,
        Amount:   cost,
    })

    if err != nil {
        // Critical: log for manual reconciliation
        s.logger.Error("failed to release funds",
            "reservation_id", reservationID,
            "amount", cost,
            "error", err)
        return err
    }

    s.updateReservationStatus(reservationID, StatusRefunded)
    return nil
}
```

---

## Data Model

### PostgreSQL Schema

```sql
-- Tenant configuration
CREATE TABLE tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    billing_model VARCHAR(50) NOT NULL, -- 'free', 'pro', 'enterprise', 'pay_as_you_go'
    plan_config JSONB NOT NULL,
    balance DECIMAL(10,2) DEFAULT 0,
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_tenants_billing_model ON tenants(billing_model);

-- Quota limits (for plan-based)
CREATE TABLE quota_limits (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    notification_type VARCHAR(50) NOT NULL,
    monthly_limit INT NOT NULL,
    daily_limit INT,
    hourly_limit INT,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE(tenant_id, notification_type)
);

-- Usage tracking (persistent, Redis is cache)
CREATE TABLE quota_usage (
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    notification_type VARCHAR(50) NOT NULL,
    period_type VARCHAR(20) NOT NULL, -- 'monthly', 'daily', 'hourly'
    period_start TIMESTAMPTZ NOT NULL,
    count INT DEFAULT 0,
    last_updated TIMESTAMPTZ DEFAULT NOW(),
    PRIMARY KEY (tenant_id, notification_type, period_type, period_start)
);

CREATE INDEX idx_quota_usage_lookup ON quota_usage(tenant_id, notification_type, period_start);

-- Reservations (for idempotency and refunds)
CREATE TABLE quota_reservations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    notification_type VARCHAR(50) NOT NULL,
    count INT NOT NULL,
    status VARCHAR(20) NOT NULL, -- 'pending', 'confirmed', 'refunded', 'expired'
    reserved_at TIMESTAMPTZ DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    confirmed_at TIMESTAMPTZ,
    refunded_at TIMESTAMPTZ,
    notification_ids UUID[],
    metadata JSONB
);

CREATE INDEX idx_reservations_status ON quota_reservations(status, expires_at);
CREATE INDEX idx_reservations_tenant ON quota_reservations(tenant_id, reserved_at DESC);

-- Billing transactions (for pay-as-you-go)
CREATE TABLE billing_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    amount DECIMAL(10,2) NOT NULL,
    type VARCHAR(20) NOT NULL, -- 'charge', 'refund', 'hold', 'release'
    reservation_id UUID REFERENCES quota_reservations(id),
    notification_id UUID,
    description TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_billing_tenant ON billing_transactions(tenant_id, created_at DESC);
```

### Redis Keys

```
# Quota counters
quota:monthly:{tenant_id}:{type}:{YYYY-MM}  → counter (INT, TTL=30 days)
quota:daily:{tenant_id}:{type}:{YYYY-MM-DD} → counter (INT, TTL=2 days)
quota:hourly:{tenant_id}:{type}:{YYYY-MM-DD-HH} → counter (INT, TTL=2 hours)

# Tenant config cache
tenant:config:{tenant_id} → JSON (TTL=5 min)

# Rate limiting
ratelimit:tenant:{tenant_id}:{window} → counter (sliding window)
ratelimit:ip:{ip_address}:{window} → counter (sliding window)

# Reservation locks
reservation:{reservation_id} → JSON (TTL=5 min)
```

---

## Quota Reservation Flow (Critical Path)

```mermaid
sequenceDiagram
    participant O as Orchestrator
    participant Q as QuotaService
    participant R as Redis
    participant DB as PostgreSQL
    participant MQ as RabbitMQ
    participant W as Worker

    Note over O,Q: Before Queueing
    O->>Q: Reserve(tenant_id, email, count=1)

    Q->>R: Check current usage
    R-->>Q: usage=450/500

    Q->>R: Atomic increment (Lua script)
    Note over R: INCRBY quota:monthly:tenant123:email:2025-09<br/>IF result <= 500 THEN return OK
    R-->>Q: new_usage=451, OK

    Q->>DB: INSERT INTO quota_reservations
    DB-->>Q: reservation_id

    Q-->>O: Reservation{id, expires_at}

    O->>MQ: Publish{reservation_id, ...}
    O-->>Client: 202 Accepted {reservation_id}

    Note over W,DB: Async Processing
    MQ-->>W: Consume message
    W->>W: Send email via provider

    alt Success
        W->>Q: Confirm(reservation_id)
        Q->>DB: UPDATE quota_reservations SET status='confirmed'
        Q->>DB: INSERT INTO quota_usage (persistent log)
    else Failure (Provider Error)
        W->>Q: Refund(reservation_id)
        Q->>R: DECRBY quota:monthly:tenant123:email:2025-09
        Q->>DB: UPDATE quota_reservations SET status='refunded'
        Note over W: Retry or DLQ
    end
```

---

## API Endpoints for Quota Management

```go
// Check quota (for UI - no side effects)
GET /v1/quota?type=email
Response:
{
  "email": {
    "allowed": true,
    "remaining": 49,
    "limit": 500,
    "current_usage": 451,
    "reset_at": "2025-10-01T00:00:00Z"
  },
  "sms": {
    "allowed": false,
    "remaining": 0,
    "limit": 100,
    "current_usage": 100,
    "reset_at": "2025-10-01T00:00:00Z",
    "block_reason": "quota_exceeded"
  }
}

// Get all quotas (for dashboard)
GET /v1/quota/all
Response:
{
  "billing_model": "pro",
  "quotas": {
    "email": {...},
    "sms": {...},
    "whatsapp": {...}
  }
}

// For pay-as-you-go
GET /v1/quota/balance
Response:
{
  "balance": 47.35,
  "currency": "USD",
  "estimated_notifications": {
    "email": 47350,
    "sms": 947,
    "whatsapp": 2367
  }
}
```

---

## Failure Scenarios & Handling

| Scenario | Detection | Action | Result |
|----------|-----------|--------|--------|
| Worker fails to send | Worker catches exception | Call QuotaService.Refund() | Quota restored |
| Reservation expires | Background job checks expires_at | Auto-refund in Redis | Quota restored |
| Redis down | Fallback to PostgreSQL | Read from quota_usage table | Slower, but works |
| Double refund attempt | Check reservation status | Idempotent (no-op if already refunded) | No over-refund |
| Network timeout | Reservation has 5min TTL | Auto-expires, background job refunds | Eventually consistent |

---

## Performance Characteristics

| Operation | Latency | Bottleneck | Scaling Strategy |
|-----------|---------|------------|------------------|
| Check quota | 2-5ms | Redis read | Redis cluster, read replicas |
| Reserve quota | 10-20ms | Lua script + DB write | Redis cluster, connection pooling |
| Confirm/Refund | 5-10ms | DB update | Async batch updates |
| Rate limiting | 1-3ms | Redis read/write | Separate Redis instance |

**Expected Throughput**: 5,000 reservations/sec per instance

---

## Future Enhancements

1. **Soft Limits**: Warn at 80%, 90% via webhook
2. **Burst Allowance**: Allow 110% for 1 hour/month
3. **Quota Sharing**: Team accounts with shared quotas
4. **Prepaid Packages**: Buy 10,000 emails upfront
5. **Grace Period**: Allow sending after limit for 24h (invoice later)

---

## Consequences

### Positive
- ✅ Clear separation of concerns (4 layers)
- ✅ Flexible billing models via strategy pattern
- ✅ Fast quota checks (< 5ms)
- ✅ Reliable refunds on failures
- ✅ Easy to add new notification types
- ✅ Frontend can disable buttons (quota check endpoint)

### Negative
- ❌ Complexity in refund logic (need monitoring)
- ❌ Redis-PostgreSQL sync (eventual consistency)
- ❌ Reservation cleanup job required
- ❌ Pay-as-you-go requires billing service integration

### Mitigations
- Implement comprehensive monitoring and alerting
- Background reconciliation job (Redis ↔ PostgreSQL)
- Auto-expire reservations with TTL
- Mock billing service for MVP, integrate later

---

## References
- [Stripe Billing Architecture](https://stripe.com/docs/billing)
- [Redis Lua Scripting](https://redis.io/docs/manual/programmability/eval-intro/)
- [Token Bucket Algorithm](https://en.wikipedia.org/wiki/Token_bucket)
