# Notification System Implementation Plan

## Domain Model & Core Entities

### 1. Core Domain Entities

```mermaid
erDiagram
    TENANT {
        uuid id PK
        string name
        string plan_type
        boolean is_active
        timestamp created_at
    }

    API_KEY {
        uuid id PK
        uuid tenant_id FK
        string key_hash
        string key_prefix
        string secret_hash
        string role
        boolean is_active
        timestamp expires_at
        timestamp last_used_at
    }

    NOTIFICATION {
        uuid id PK
        uuid tenant_id FK
        string type
        string recipient
        string subject
        text content
        string template_name
        jsonb template_data
        string status
        string priority
        timestamp scheduled_at
        timestamp queued_at
        timestamp processing_at
        timestamp sent_at
        timestamp failed_at
        text error_message
        int retry_count
        string external_id
        jsonb metadata
    }

    QUOTA_LIMIT {
        uuid id PK
        uuid tenant_id FK
        string notification_type
        int monthly_limit
        int daily_limit
        int hourly_limit
        timestamp created_at
    }

    USAGE_COUNTER {
        uuid tenant_id FK
        string notification_type
        string period_type
        date period_start
        int hour
        int count
        timestamp last_updated
    }

    TEMPLATE {
        uuid id PK
        uuid tenant_id FK
        string name
        string type
        string subject_template
        text content_template
        jsonb default_data
        boolean is_active
        timestamp created_at
    }

    TENANT ||--o{ API_KEY : has
    TENANT ||--o{ NOTIFICATION : sends
    TENANT ||--o{ QUOTA_LIMIT : has
    TENANT ||--o{ USAGE_COUNTER : tracks
    TENANT ||--o{ TEMPLATE : owns
    NOTIFICATION }o--|| TEMPLATE : uses
```

### 2. Domain Services & Value Objects

```go
// Core Domain Types
type TenantID string
type NotificationID string
type TemplateID string

// Value Objects
type Recipient struct {
    Email string `json:"email"`
    Name  string `json:"name,omitempty"`
}

type NotificationType string
const (
    NotificationTypeEmail     NotificationType = "email"
    NotificationTypeSMS       NotificationType = "sms"
    NotificationTypeWhatsApp  NotificationType = "whatsapp"
    NotificationTypePush      NotificationType = "push"
)

type NotificationStatus string
const (
    StatusQueued     NotificationStatus = "queued"
    StatusProcessing NotificationStatus = "processing"
    StatusSent       NotificationStatus = "sent"
    StatusFailed     NotificationStatus = "failed"
    StatusRetrying   NotificationStatus = "retrying"
)

type Priority string
const (
    PriorityLow    Priority = "low"
    PriorityNormal Priority = "normal"
    PriorityHigh   Priority = "high"
)

// Core Domain Entity
type Notification struct {
    ID           NotificationID     `json:"id"`
    TenantID     TenantID          `json:"tenant_id"`
    Type         NotificationType  `json:"type"`
    Recipient    Recipient         `json:"recipient"`
    Subject      string            `json:"subject,omitempty"`
    Content      string            `json:"content"`
    Template     *TemplateRef      `json:"template,omitempty"`
    Priority     Priority          `json:"priority"`
    Status       NotificationStatus `json:"status"`
    ScheduledAt  *time.Time        `json:"scheduled_at,omitempty"`
    QueuedAt     time.Time         `json:"queued_at"`
    SentAt       *time.Time        `json:"sent_at,omitempty"`
    FailedAt     *time.Time        `json:"failed_at,omitempty"`
    ErrorMessage string            `json:"error_message,omitempty"`
    RetryCount   int               `json:"retry_count"`
    ExternalID   string            `json:"external_id,omitempty"`
    Metadata     map[string]any    `json:"metadata,omitempty"`
}

type TemplateRef struct {
    ID   TemplateID         `json:"id"`
    Name string             `json:"name"`
    Data map[string]any     `json:"data"`
}

// Domain Services
type NotificationService interface {
    Send(ctx context.Context, req *SendRequest) (*Notification, error)
    SendBulk(ctx context.Context, reqs []*SendRequest) ([]*Notification, error)
    GetStatus(ctx context.Context, notificationID NotificationID) (*Notification, error)
    Retry(ctx context.Context, notificationID NotificationID) error
}

type QuotaService interface {
    CheckQuota(ctx context.Context, tenantID TenantID, notificationType NotificationType, count int) error
    ReserveQuota(ctx context.Context, tenantID TenantID, notificationType NotificationType, count int) (remaining int, err error)
    ReleaseQuota(ctx context.Context, tenantID TenantID, notificationType NotificationType, count int) error
    GetUsage(ctx context.Context, tenantID TenantID) (*UsageReport, error)
}

type TemplateService interface {
    Render(ctx context.Context, templateID TemplateID, data map[string]any) (*RenderedTemplate, error)
    GetTemplate(ctx context.Context, tenantID TenantID, templateName string) (*Template, error)
    CreateTemplate(ctx context.Context, template *Template) error
}
```

## Implementation Phases

### Phase 1: Foundation (Week 1-2) 🏗️

**Goal**: Setup basic infrastructure and auth service

#### 1.1 Project Setup
```bash
# Project structure
notifier/
├── cmd/
│   ├── auth-service/
│   ├── gateway/
│   ├── orchestrator/
│   └── workers/
├── internal/
│   ├── domain/
│   ├── auth/
│   ├── quota/
│   ├── notification/
│   └── shared/
├── pkg/
│   ├── jwt/
│   ├── redis/
│   ├── postgres/
│   └── rabbitmq/
├── deployments/
│   ├── docker/
│   └── k8s/
├── scripts/
└── docs/
```

#### 1.2 Core Infrastructure
- [x] **Database Setup**: PostgreSQL with migrations
- [x] **Message Queue**: RabbitMQ setup
- [x] **Redis**: For caching and quota management
- [x] **Docker**: Containerization for all services
- [x] **Tilt**: Local development orchestration

#### 1.3 Authentication Service (Port 8083)
```go
// Priority endpoints
POST /auth/token          // API key + secret → JWT
POST /auth/refresh        // Refresh token
GET  /auth/validate       // Validate JWT (internal)
POST /admin/api-keys      // Create API key (admin)
GET  /admin/api-keys      // List API keys (admin)
```

**Implementation Tasks:**
- [ ] JWT token generation/validation
- [ ] API key management (CRUD)
- [ ] Password hashing (API secrets)
- [ ] Database models for tenants/API keys
- [ ] Basic admin endpoints

**Success Criteria:**
- Can create tenant + API key
- Can exchange API key/secret for JWT
- JWT validation works
- Basic rate limiting in place

### Phase 2: Gateway + Basic Orchestrator (Week 3-4) 🚪

**Goal**: Request routing and basic notification processing

#### 2.1 API Gateway (Port 8080)
```go
// Core endpoints
POST /v1/notifications     // Send notification
POST /v1/notifications/bulk // Bulk notifications
GET  /v1/notifications/{id} // Get status
GET  /v1/quota             // Check quota status
GET  /health               // Health check
```

**Implementation Tasks:**
- [ ] JWT middleware
- [ ] Rate limiting (Redis-based)
- [ ] Request forwarding to orchestrator
- [ ] Error handling and logging
- [ ] Metrics collection

#### 2.2 Notification Orchestrator (Port 8082)
```go
// Internal endpoints
POST /internal/notifications    // Process notification
GET  /internal/notifications/{id} // Get notification status
POST /internal/notifications/{id}/retry // Retry notification
```

**Implementation Tasks:**
- [ ] Notification domain model
- [ ] Basic quota checking (Redis)
- [ ] RabbitMQ message publishing
- [ ] Database persistence
- [ ] Status tracking

**Success Criteria:**
- Can send notification through full flow
- JWT authentication works end-to-end
- Rate limiting functions properly
- Basic quota enforcement

### Phase 3: Email Delivery + Quota System (Week 5-6) 📧

**Goal**: Complete email delivery with robust quota management

#### 3.1 Email Worker
```go
type EmailWorker struct {
    smtp     SMTPClient
    queue    RabbitMQConsumer
    quota    QuotaService
    template TemplateService
}
```

**Implementation Tasks:**
- [ ] RabbitMQ message consumption
- [ ] SMTP integration (SendGrid/Mailgun)
- [ ] Template rendering engine
- [ ] Delivery status tracking
- [ ] Retry logic with exponential backoff
- [ ] Dead letter queue handling

#### 3.2 Advanced Quota System
**Implementation Tasks:**
- [ ] Hybrid quota strategy (optimistic + pessimistic)
- [ ] Redis-based quota counters
- [ ] PostgreSQL quota limits
- [ ] Quota leakage protection
- [ ] Usage analytics
- [ ] Billing data export

**Success Criteria:**
- Email delivery works reliably
- Quota enforcement prevents over-sending
- Template system works
- Retry logic handles failures
- Usage tracking is accurate

### Phase 4: Monitoring + Production Readiness (Week 7-8) 📊

**Goal**: Production-ready system with monitoring

#### 4.1 Observability
**Implementation Tasks:**
- [ ] Structured logging (JSON)
- [ ] Metrics collection (Prometheus)
- [ ] Distributed tracing
- [ ] Health checks for all services
- [ ] Alerting rules
- [ ] Dashboard (Grafana)

#### 4.2 Production Features
**Implementation Tasks:**
- [ ] Graceful shutdown
- [ ] Circuit breakers
- [ ] Connection pooling
- [ ] Configuration management
- [ ] Security hardening
- [ ] Performance optimization

#### 4.3 Testing
**Implementation Tasks:**
- [ ] Unit tests (70%+ coverage)
- [ ] Integration tests
- [ ] Load testing
- [ ] Chaos engineering tests
- [ ] Security testing

**Success Criteria:**
- System handles 1000+ req/sec
- 99.9% uptime SLA
- Complete observability
- Automated deployments

## Technology Stack Decisions

### Core Technologies
```yaml
Backend Language: Go 1.21+
Database: PostgreSQL 15+
Cache/Queue: Redis 7+ & RabbitMQ 3.12+
Container: Docker + Kubernetes
Monitoring: Prometheus + Grafana + Jaeger
```

### Go Dependencies
```go
// Core framework
"github.com/gin-gonic/gin"

// Database
"github.com/lib/pq"
"gorm.io/gorm"
"gorm.io/driver/postgres"

// Message Queue
"github.com/streadway/amqp"

// Cache
"github.com/go-redis/redis/v8"

// JWT
"github.com/golang-jwt/jwt/v5"

// Configuration
"github.com/spf13/viper"

// Logging
"github.com/sirupsen/logrus"

// Metrics
"github.com/prometheus/client_golang"

// Testing
"github.com/stretchr/testify"
"github.com/testcontainers/testcontainers-go"
```

## Development Environment Setup

### Prerequisites
```bash
# Required tools
- Go 1.21+
- Docker & Docker Compose
- Tilt
- Task (taskfile.dev)
- PostgreSQL client
- Redis CLI
```

### Taskfile Commands
```yaml
# Development
task: dev-setup     # Initialize databases, create migrations
task: dev-start     # Start all services with Tilt
task: dev-stop      # Stop all services
task: dev-clean     # Clean databases and containers

# Testing
task: test          # Run all tests
task: test-unit     # Unit tests only
task: test-integration # Integration tests
task: test-load     # Load testing

# Database
task: migrate-up    # Run migrations
task: migrate-down  # Rollback migrations
task: migrate-create # Create new migration

# Build
task: build         # Build all services
task: docker-build  # Build Docker images
task: lint          # Run linters
task: fmt           # Format code
```

### Tilt Configuration
```python
# Tiltfile for local development
load('ext://helm_resource', 'helm_resource')

# Infrastructure
docker_compose('deployments/docker/infrastructure.yml')

# Services
docker_build('auth-service', '.')
docker_build('gateway', '.')
docker_build('orchestrator', '.')
docker_build('email-worker', '.')

k8s_yaml(['deployments/k8s/auth-service.yaml'])
k8s_yaml(['deployments/k8s/gateway.yaml'])
k8s_yaml(['deployments/k8s/orchestrator.yaml'])
k8s_yaml(['deployments/k8s/email-worker.yaml'])

# Port forwards
k8s_resource('gateway', port_forwards='8080:8080')
k8s_resource('auth-service', port_forwards='8083:8083')
k8s_resource('orchestrator', port_forwards='8082:8082')
```

## Success Metrics by Phase

### Phase 1 Metrics
- [ ] Can create tenant and API keys
- [ ] JWT token exchange works
- [ ] Basic authentication flow complete
- [ ] Infrastructure is containerized

### Phase 2 Metrics
- [ ] Can send notification via API
- [ ] Gateway properly routes requests
- [ ] Basic quota enforcement works
- [ ] End-to-end flow functional

### Phase 3 Metrics
- [ ] Email delivery success rate > 99%
- [ ] Quota system prevents over-sending
- [ ] Template rendering works correctly
- [ ] Retry logic handles failures

### Phase 4 Metrics
- [ ] System handles 1000+ notifications/sec
- [ ] 99.9% uptime achieved
- [ ] Complete monitoring in place
- [ ] Ready for production deployment

## Risk Mitigation

### Technical Risks
1. **Quota Race Conditions**: Use Redis transactions + hybrid approach
2. **Message Loss**: Implement persistent queues + dead letters
3. **Database Bottlenecks**: Connection pooling + read replicas
4. **External API Failures**: Circuit breakers + retry logic

### Timeline Risks
1. **Scope Creep**: Focus on email only for MVP
2. **Complexity**: Start simple, add features incrementally
3. **Integration Issues**: Test early and often
4. **Performance**: Load test each phase

This plan provides a clear roadmap from zero to production-ready notification system in 8 weeks!