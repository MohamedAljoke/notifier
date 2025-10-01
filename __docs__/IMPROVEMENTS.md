# System Improvements Tracker

**Generated**: 2025-10-01
**Last Updated**: 2025-10-01
**Status**: Active Development

---

## ✅ Completed Improvements

### 1. ~~RabbitMQ Integration~~ (DONE)
**Completed**: RabbitMQ fully integrated with proper architecture
- ✅ Created `QueueManager` interface with `Publish()` method
- ✅ Implemented `RabbitMQManager` with reusable design
- ✅ Added queue naming convention: `notifications.dispatch.queue`
- ✅ Injected queue manager into `NotificationService`
- ✅ Publish to RabbitMQ after quota reservation
- ✅ Quota refund on publish failure (usecases/sendNotification.go:51)
- ✅ Proper error wrapping with `%w`
- ✅ JSON serialization for messages
- ✅ Persistent message delivery mode

**Remaining Queue Improvements** (see P0 section below):
- Channel is not thread-safe (single channel shared)
- No connection recovery on failure
- No publisher confirms (at-least-once delivery not guaranteed)

---

## Critical Issues (P0 - Must Fix)

### 1. RabbitMQ Channel Thread-Safety Issue
**Location**: `services/manager/internal/queue/rabbitmq.go:14`
**Problem**: Single `amqp.Channel` shared across concurrent requests
```go
type RabbitMQManager struct {
    conn *amqp.Connection  // Thread-safe
    ch   *amqp.Channel     // NOT thread-safe ⚠️
}
```

**Impact**:
- Race conditions on concurrent publishes
- Channel errors can break all requests
- Potential panics under load

**Solution**: Implement channel pool
```go
type RabbitMQManager struct {
    conn     *amqp.Connection
    chPool   chan *amqp.Channel  // Pool of channels
    poolSize int
}

func NewRabbitMQManager(conn *amqp.Connection, poolSize int) (*RabbitMQManager, error) {
    chPool := make(chan *amqp.Channel, poolSize)

    // Pre-create channels
    for i := 0; i < poolSize; i++ {
        ch, err := conn.Channel()
        if err != nil {
            return nil, err
        }
        chPool <- ch
    }

    return &RabbitMQManager{conn: conn, chPool: chPool, poolSize: poolSize}, nil
}

func (rm *RabbitMQManager) Publish(ctx context.Context, queueName string, msg *Message) error {
    // Get channel from pool
    ch := <-rm.chPool
    defer func() { rm.chPool <- ch }()  // Return to pool

    // Use channel...
}
```

**Tasks**:
- [ ] Add channel pool with configurable size (default: 10)
- [ ] Update `NewRabbitMQManager` to accept pool size
- [ ] Update `Publish` to acquire/release channels
- [ ] Add pool metrics (available/in-use channels)
- [ ] Test under concurrent load (100+ goroutines)

---

### 2. No Connection Recovery
**Location**: `services/manager/internal/queue/rabbitmq.go:81`
**Problem**: Connection drops are fatal, no reconnection logic

**Impact**:
- Service crashes on RabbitMQ restart
- Network hiccups cause permanent failure
- Manual restart required

**Solution**: Add connection wrapper with auto-reconnect
```go
type ResilientConnection struct {
    url      string
    conn     *amqp.Connection
    mu       sync.RWMutex
    notifyClose chan *amqp.Error
}

func (rc *ResilientConnection) ensureConnection() error {
    rc.mu.Lock()
    defer rc.mu.Unlock()

    if rc.conn != nil && !rc.conn.IsClosed() {
        return nil
    }

    // Reconnect with exponential backoff
    conn, err := amqp.DialConfig(rc.url, amqp.Config{
        Heartbeat: 10 * time.Second,
        Locale:    "en_US",
    })
    if err != nil {
        return err
    }

    rc.conn = conn
    rc.notifyClose = conn.NotifyClose(make(chan *amqp.Error))

    // Watch for disconnections
    go rc.watchConnection()

    return nil
}
```

**Tasks**:
- [ ] Implement connection wrapper with auto-reconnect
- [ ] Add exponential backoff (1s → 2s → 4s → max 30s)
- [ ] Add connection health checks (heartbeat)
- [ ] Handle channel recreation after reconnect
- [ ] Log reconnection attempts

---

### 3. No Publisher Confirms
**Location**: `services/manager/internal/queue/rabbitmq.go:55`
**Problem**: Fire-and-forget publish, no delivery guarantee
```go
err = rm.ch.Publish(...)  // Returns immediately, might fail silently
```

**Impact**:
- Messages can be lost without notification
- No confirmation from RabbitMQ broker
- Can't guarantee at-least-once delivery

**Solution**: Enable publisher confirms
```go
func NewRabbitMQManager(conn *amqp.Connection) (*RabbitMQManager, error) {
    ch, err := conn.Channel()
    if err != nil {
        return nil, err
    }

    // Enable publisher confirms
    if err := ch.Confirm(false); err != nil {
        return nil, fmt.Errorf("failed to enable confirms: %w", err)
    }

    return &RabbitMQManager{conn: conn, ch: ch}, nil
}

func (rm *RabbitMQManager) Publish(ctx context.Context, queueName string, msg *Message) error {
    // ... marshal and publish ...

    // Wait for confirmation
    select {
    case confirm := <-rm.ch.NotifyPublish(make(chan amqp.Confirmation, 1)):
        if !confirm.Ack {
            return fmt.Errorf("publish not confirmed by broker")
        }
    case <-ctx.Done():
        return ctx.Err()
    case <-time.After(5 * time.Second):
        return fmt.Errorf("publish confirmation timeout")
    }

    return nil
}
```

**Tasks**:
- [ ] Enable `ch.Confirm(false)` on channel creation
- [ ] Wait for publish confirmation before returning
- [ ] Add timeout for confirmation wait (5s default)
- [ ] Handle NACK from broker (retry or error)
- [ ] Add metrics for confirm success/failure

---

### 4. Hardcoded RabbitMQ Credentials
**Location**: `services/manager/main.go:30`
**Problem**: Credentials hardcoded in code
```go
queueConn, err := queue.ConnectRabbitMQ("guest", "guest", "rabbitmq:5672", "")
```

**Impact**:
- Security risk (credentials in code)
- Can't change per environment
- Can't use secrets management

**Solution**: Use environment variables
```go
// main.go
rabbitMQConfig := queue.RabbitMQConfig{
    Username: os.Getenv("RABBITMQ_USER"),
    Password: os.Getenv("RABBITMQ_PASS"),
    Host:     os.Getenv("RABBITMQ_HOST"),
    VHost:    os.Getenv("RABBITMQ_VHOST"),
}

queueConn, err := queue.ConnectRabbitMQ(rabbitMQConfig)
```

**Tasks**:
- [ ] Create `RabbitMQConfig` struct
- [ ] Read from environment variables
- [ ] Add defaults (localhost for dev)
- [ ] Document in README
- [ ] Add to `.env.example`

---

### 5. Reservation Memory Leak
**Location**: `services/manager/internal/quota/redis.go:79`
**Problem**: In-memory `reservations` map grows unbounded
```go
r.reservations[reservation.ID] = reservation // Never cleaned automatically
```

**Impact**: Memory leak in long-running service

**Solutions** (pick one):

**Option A: Move to Redis**
```go
func (r *RedisQuotaManager) Reserve(ctx context.Context, req *QuotaReserveRequest) (*QuotaReservationResponse, error) {
    // ... quota check ...

    reservation := &QuotaReservationResponse{...}

    // Store in Redis with 1-hour TTL
    key := fmt.Sprintf("reservation:%s", reservation.ID)
    data, _ := json.Marshal(reservation)
    r.client.Set(ctx, key, data, 1*time.Hour)

    return reservation, nil
}
```

**Option B: Background Cleanup Goroutine**
```go
func (r *RedisQuotaManager) startCleanup() {
    ticker := time.NewTicker(5 * time.Minute)
    go func() {
        for range ticker.C {
            r.cleanExpiredReservations()
        }
    }()
}
```

**Recommendation**: Option A (Redis) for distributed refunds across multiple manager instances

**Tasks**:
- [ ] Migrate reservation storage to Redis
- [ ] Add TTL (1 hour default)
- [ ] Update `Refund()` to fetch from Redis
- [ ] Add cleanup for expired reservations

---

### 6. No Graceful Shutdown
**Location**: `services/manager/main.go:54`
**Problem**: `s.Serve(lis)` blocks forever, no signal handling

**Impact**:
- In-flight requests lost on shutdown
- Resources not cleaned up (Redis, RabbitMQ connections)

**Solution**:
```go
func (app *App) startGRPCServer(quotaManager quota.QuotaManager) {
    // ... setup ...

    // Graceful shutdown handler
    stop := make(chan os.Signal, 1)
    signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

    go func() {
        if err := s.Serve(lis); err != nil {
            log.Fatalf("Failed to serve: %v", err)
        }
    }()

    <-stop
    log.Println("Shutting down gracefully...")
    s.GracefulStop()

    // Close connections
    app.cleanup()
}
```

**Tasks**:
- [ ] Add signal handling (SIGTERM, SIGINT)
- [ ] Implement `app.cleanup()` to close Redis/RabbitMQ
- [ ] Add graceful drain period (30s default)
- [ ] Test with `docker-compose down` (sends SIGTERM)

---

### 7. Missing Input Validation
**Location**: `services/manager/usecases/sendNotification.go:22`
**Problem**: No validation on request fields

**Risks**:
- Empty `tenant_id` → invalid Redis keys
- Invalid email format → wasted quota
- XSS in `content` field
- SQL injection if content persisted

**Solution**:
```go
import "github.com/go-playground/validator/v10"

type SendNotificationRequest struct {
    TenantID  string `validate:"required,uuid"`
    Recipient string `validate:"required,email"`
    Content   string `validate:"required,max=10000"`
}

func (n *NotificationService) SendNotification(ctx context.Context, req *pb.SendNotificationRequest) (*pb.SendNotificationResponse, error) {
    // Validate
    if err := n.validator.Struct(req); err != nil {
        return nil, status.Errorf(codes.InvalidArgument, "validation failed: %v", err)
    }

    // ... existing code ...
}
```

**Tasks**:
- [ ] Add `go-playground/validator/v10` dependency
- [ ] Define validation rules per notification type
- [ ] Validate recipient format (email/phone/WhatsApp ID)
- [ ] Sanitize `content` field
- [ ] Return `codes.InvalidArgument` gRPC errors

---

### 8. No Structured Logging
**Location**: Throughout codebase
**Problem**: Using `log.Printf` instead of `log/slog`

**Impact**:
- No request tracing
- No log levels (debug/info/error)
- No structured fields for querying

**Solution**:
```go
import "log/slog"

func (n *NotificationService) SendNotification(ctx context.Context, req *pb.SendNotificationRequest) (*pb.SendNotificationResponse, error) {
    logger := slog.With(
        "tenant_id", req.TenantId,
        "type", req.Type.String(),
        "recipient", req.Recipient,
    )

    logger.Info("processing notification request")

    // ... quota check ...

    logger.Info("quota reserved", "reservation_id", reservation.ID)

    // ... publish ...

    return &pb.SendNotificationResponse{...}, nil
}
```

**Tasks**:
- [ ] Replace all `log.Printf` with `slog`
- [ ] Add request ID to context (via gRPC interceptor)
- [ ] Configure JSON output for production
- [ ] Add log levels (DEBUG for dev, INFO for prod)

---

### 9. Custom Error Types Missing
**Location**: `services/manager/internal/quota/redis.go` (multiple locations)
**Problem**: Using `fmt.Errorf` everywhere

**Impact**:
- Can't distinguish error types in handlers
- No proper gRPC status codes
- Hard to retry selectively

**Solution**:
```go
// internal/errors/errors.go
package errors

import "errors"

var (
    ErrQuotaExceeded   = errors.New("quota exceeded")
    ErrInvalidTenant   = errors.New("invalid tenant")
    ErrRedisConnection = errors.New("redis connection failed")
)

// Usage
if current + count > limit {
    return nil, fmt.Errorf("%w: limit is %d", ErrQuotaExceeded, limit)
}

// In handler
if errors.Is(err, ErrQuotaExceeded) {
    return nil, status.Error(codes.ResourceExhausted, err.Error())
}
```

**Tasks**:
- [ ] Create `internal/errors/errors.go`
- [ ] Define domain errors (quota, validation, infrastructure)
- [ ] Use `fmt.Errorf("%w", ...)` for wrapping
- [ ] Map errors to gRPC codes in handler

---

## High Priority (P1 - Should Have)

### 10. No Observability (Metrics/Tracing)
**Problem**: No visibility into system behavior

**Missing Metrics**:
- Notification requests per tenant
- Quota usage percentage
- RabbitMQ publish failures
- Request latency (p50/p95/p99)

**Solution**:
```go
import "github.com/prometheus/client_golang/prometheus"

var (
    notificationCounter = prometheus.NewCounterVec(
        prometheus.CounterOpts{
            Name: "notifications_total",
            Help: "Total notifications requested",
        },
        []string{"tenant_id", "type", "status"},
    )

    quotaGauge = prometheus.NewGaugeVec(
        prometheus.GaugeOpts{
            Name: "quota_usage_percent",
            Help: "Current quota usage percentage",
        },
        []string{"tenant_id", "type"},
    )
)

// In SendNotification
notificationCounter.WithLabelValues(req.TenantId, req.Type.String(), "success").Inc()
```

**Tasks**:
- [ ] Add Prometheus client
- [ ] Expose `/metrics` endpoint (HTTP server on port 9090)
- [ ] Add OpenTelemetry for distributed tracing
- [ ] Create Grafana dashboard JSON
- [ ] Add `trace_id` to proto response

---

### 11. Circuit Breaker Missing
**Problem**: No fault isolation for Redis/RabbitMQ failures

**Impact**: Cascading failures when dependencies down

**Solution**:
```go
import "github.com/sony/gobreaker"

type ResilientRedisClient struct {
    client  *redis.Client
    breaker *gobreaker.CircuitBreaker
}

func (r *ResilientRedisClient) Get(ctx context.Context, key string) (string, error) {
    result, err := r.breaker.Execute(func() (interface{}, error) {
        return r.client.Get(ctx, key).Result()
    })

    if err != nil {
        return "", err
    }

    return result.(string), nil
}
```

**Tasks**:
- [ ] Add circuit breaker for Redis operations
- [ ] Add circuit breaker for RabbitMQ publish
- [ ] Configure thresholds (5 failures → open, 30s timeout)
- [ ] Emit metrics on state changes

---

### 12. Idempotency Missing
**Problem**: Duplicate sends on client retry

**Solution**:
```proto
message SendNotificationRequest {
    string idempotency_key = 8;  // Client-provided
}
```

```go
// Check Redis before processing
key := fmt.Sprintf("idempotency:%s", req.IdempotencyKey)
exists, _ := r.client.Exists(ctx, key).Result()
if exists > 0 {
    // Return cached response
    cached := r.client.Get(ctx, key+"response").Val()
    return unmarshal(cached), nil
}

// Process request...

// Cache response for 24 hours
r.client.Set(ctx, key+"response", marshal(response), 24*time.Hour)
```

**Tasks**:
- [ ] Add `idempotency_key` to proto
- [ ] Check Redis before processing
- [ ] Cache successful responses (24h TTL)
- [ ] Document idempotency guarantees

---

### 13. Rate Limiting Missing
**Problem**: Only monthly quota, no per-second rate limiting

**Risk**: Burst of 10K requests in 1 second exhausts quota

**Solution**:
```go
// Token bucket with sliding window
func (r *RedisQuotaManager) checkRateLimit(ctx context.Context, tenantID string) error {
    key := fmt.Sprintf("ratelimit:%s:%d", tenantID, time.Now().Unix())

    count, _ := r.client.Incr(ctx, key).Result()
    r.client.Expire(ctx, key, 1*time.Second)

    if count > 100 { // 100 req/s per tenant
        return ErrRateLimitExceeded
    }

    return nil
}
```

**Tasks**:
- [ ] Implement sliding window rate limiter
- [ ] Make limits configurable per plan (free: 10/s, pro: 100/s)
- [ ] Add rate limit headers to response
- [ ] Return `codes.ResourceExhausted` when exceeded

---

## Medium Priority (P2 - Nice to Have)

### 14. Database Layer Missing
**Problem**: Using static plan provider, no persistence

**Tasks**:
- [ ] Add PostgreSQL migrations (golang-migrate)
- [ ] Create schema: `tenants`, `plans`, `notification_logs`
- [ ] Implement repository pattern for tenant CRUD
- [ ] Add audit log for quota changes
- [ ] Replace `StaticPlanProvider` with DB queries

---

### 15. Health Check Endpoint
**Problem**: No `/health` for Kubernetes liveness/readiness

**Solution**:
```go
// Separate HTTP server for health/metrics
func (app *App) startHealthServer() {
    http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
        // Check Redis
        if err := app.redisClient.Ping(r.Context()).Err(); err != nil {
            w.WriteHeader(500)
            return
        }

        w.WriteHeader(200)
        w.Write([]byte("OK"))
    })

    http.ListenAndServe(":9090", nil)
}
```

**Tasks**:
- [ ] Add HTTP server on port 9090
- [ ] Implement `/health` (checks Redis/RabbitMQ)
- [ ] Implement `/ready` (checks dependencies + warmup)
- [ ] Add to docker-compose healthcheck

---

### 16. Request Timeout Handling
**Problem**: No context timeout enforcement

**Solution**:
```go
func (n *NotificationService) SendNotification(ctx context.Context, req *pb.SendNotificationRequest) (*pb.SendNotificationResponse, error) {
    ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
    defer cancel()

    // All operations now respect 5s timeout
}
```

**Tasks**:
- [ ] Add per-request timeout (5s default)
- [ ] Pass context to all Redis/RabbitMQ calls
- [ ] Return `codes.DeadlineExceeded` on timeout

---

### 17. Configuration Management
**Problem**: Hardcoded values (ports, timeouts, limits)

**Solution**:
```go
// config.go
type Config struct {
    GRPCPort      string        `env:"GRPC_PORT" default:"8082"`
    RedisURL      string        `env:"REDIS_URL" required:"true"`
    RabbitMQURL   string        `env:"RABBITMQ_URL" required:"true"`
    RequestTimeout time.Duration `env:"REQUEST_TIMEOUT" default:"5s"`
}

// Use caarlos0/env for parsing
```

**Tasks**:
- [ ] Externalize all config to env vars
- [ ] Add validation (required fields, valid formats)
- [ ] Document all env vars in README
- [ ] Add `.env.example` file

---

## Portfolio Enhancements

### 18. Architecture Decision Records (ADRs)
**Location**: `__docs__/architecture/ADRs/`

**Tasks**:
- [ ] `001-redis-quota-storage.md` - Why Redis over PostgreSQL
- [ ] `002-lua-atomic-operations.md` - Race condition prevention
- [ ] `003-reservation-refund-pattern.md` - Quota rollback strategy
- [ ] `004-grpc-over-rest.md` - Why gRPC for service-to-service
- [ ] `005-rabbitmq-message-broker.md` - Why RabbitMQ over Kafka/SQS

---

### 19. Benchmarks & Performance Tests
**Location**: `services/manager/internal/quota/`

```go
// quota_benchmark_test.go
func BenchmarkQuotaReservation(b *testing.B) {
    // Show Lua script can handle 10K+ req/s
    b.RunParallel(func(pb *testing.PB) {
        for pb.Next() {
            _, err := quotaManager.Reserve(ctx, req)
            if err != nil {
                b.Fatal(err)
            }
        }
    })
}
```

**Tasks**:
- [ ] Add benchmark for quota reservation
- [ ] Add benchmark for RabbitMQ publish
- [ ] Document results in `__docs__/performance/`
- [ ] Add load test with `k6` script

---

### 20. Testing Coverage
**Current**: No tests
**Target**: 80%+ coverage

**Tasks**:
- [ ] Unit tests for quota manager (mock Redis)
- [ ] Integration tests with real Redis (testcontainers)
- [ ] gRPC handler tests (mock dependencies)
- [ ] End-to-end test (Docker Compose + grpcurl)
- [ ] Add coverage report to CI

---

## Future Features

### 21. Notification Templates
- [ ] HTML/text email templates
- [ ] Variable substitution (`{{user.name}}`)
- [ ] Template versioning
- [ ] A/B testing support

### 22. Webhook Callbacks
- [ ] Add `callback_url` to proto
- [ ] POST delivery status to webhook
- [ ] Retry with exponential backoff
- [ ] HMAC signature verification

### 23. Multi-Region Support
- [ ] Region-aware routing
- [ ] Cross-region replication
- [ ] Latency-based load balancing

---

## Notes

**Priority Legend**:
- **P0**: Blocking production deployment
- **P1**: Important for production-grade system
- **P2**: Quality-of-life improvements

**Estimated Effort**:
- P0 fixes: ~3 weeks (9 critical items)
- P1 features: ~2 weeks (4 items)
- P2 features: ~1 week (3 items)
- Portfolio enhancements: Ongoing

**Completed This Sprint**:
- ✅ RabbitMQ integration (interface, implementation, injection)
- ✅ Queue naming convention (`notifications.dispatch.queue`)
- ✅ Quota refund on publish failure
- ✅ Persistent message delivery

**Next Sprint Focus**:
1. **P0**: Channel pooling for thread-safety (critical for production load)
2. **P0**: Publisher confirms for delivery guarantees
3. **P0**: Connection recovery (resilience)
4. **P0**: Move RabbitMQ credentials to environment variables
