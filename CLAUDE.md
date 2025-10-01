# Notifier - Multi-Channel Notification System

## Project Overview

This is a **case study project** demonstrating Go expertise and system design principles. Built as a production-ready showcase for recruiters, this project implements a scalable, multi-tenant notification system supporting Email, SMS, and WhatsApp.

## Purpose

- **Go Best Practices**: Demonstrates idiomatic Go, clean architecture, and proper error handling
- **System Design**: Showcases distributed systems, microservices, and scalability patterns
- **Production Readiness**: Includes monitoring, rate limiting, containerization, and fault tolerance

## Architecture

### Services

1. **Manager Service** (Port 8082)

   - gRPC API for notification requests
   - Quota validation per tenant
   - Message queueing to RabbitMQ
   - Request validation and authentication

2. **Dispatcher Service** (Planned)

   - Consumes from RabbitMQ
   - Routes to appropriate channel handlers
   - Retry logic with exponential backoff
   - Dead letter queue handling

3. **Subscription Service** (Planned)
   - Manages user notification preferences
   - Opt-in/opt-out handling
   - Preference storage (Redis/PostgreSQL)

### Infrastructure

- **RabbitMQ**: Message broker for async processing
- **PostgreSQL**: Tenant data, quotas, notification logs (planned)
- **Redis**: Rate limiting, caching (planned)
- **Docker Compose**: Container orchestration

## Technology Stack

- **Language**: Go 1.25
- **gRPC**: Service communication with Protocol Buffers
- **RabbitMQ**: Message queue
- **Docker**: Containerization
- **Go Workspaces**: Monorepo management

## Project Structure

```
notifier/
├── services/
│   ├── manager/          # gRPC API service
│   ├── dispatcher/       # Message processing service
│   └── subscription/     # User preference service
├── shared/
│   └── proto/
│       └── notification/ # Protobuf definitions
├── go.work               # Go workspace configuration
└── docker-compose.yml    # Service orchestration
```

## Current Status

### Completed ✅

- [x] gRPC service setup with protobuf definitions
- [x] Manager service with notification endpoint
- [x] Go workspace configuration for monorepo
- [x] Docker containerization for manager service
- [x] RabbitMQ integration setup

### In Progress 🚧

- [ ] Quota validation implementation
- [ ] RabbitMQ message publishing
- [ ] Dispatcher service implementation
- [ ] Channel handlers (Email, SMS, WhatsApp)

### Planned 📋

- [ ] Database schema and migrations
- [ ] Rate limiting per tenant
- [ ] Retry mechanism with exponential backoff
- [ ] Dead letter queue handling
- [ ] Monitoring and metrics (Prometheus)
- [ ] Distributed tracing (Jaeger)
- [ ] Unit and integration tests
- [ ] API documentation
- [ ] Kubernetes deployment manifests

## Design Patterns & Principles

### Applied Patterns

- **Clean Architecture**: Separation of concerns (handlers, usecases, repositories)
- **Repository Pattern**: Data access abstraction
- **Factory Pattern**: Service initialization
- **Strategy Pattern**: Multiple notification channels

### SOLID Principles

- Single Responsibility: Each service has one clear purpose
- Open/Closed: Extensible for new notification channels
- Dependency Inversion: Interfaces over concrete implementations

## System Design Considerations

### Scalability

- Horizontal scaling via stateless services
- Message queue for async processing
- Connection pooling for databases

### Reliability

- Retry mechanisms with exponential backoff
- Circuit breakers for external APIs
- Dead letter queues for failed messages

### Performance

- Connection pooling
- Caching frequently accessed data
- Batch processing for high-volume operations

### Security

- Multi-tenancy isolation
- API authentication (planned)
- Rate limiting per tenant
- Input validation

## Documentation & Planning (`__docs__/`)

The `__docs__/` directory contains **both planning artifacts and final architecture** - showcasing the thinking process to recruiters.

### Current Structure

```
__docs__/
└── planning/
    ├── FINAL_ARCHITECTURE.md    # Complete system design with Mermaid diagrams
    └── IMPLEMENTATION_PLAN.md   # 8-week phased implementation plan
```

### Recommended Additions

As the project evolves, consider adding:

- **ADRs** (Architecture Decision Records): Document why you chose RabbitMQ over Kafka, PostgreSQL over MongoDB, etc.
- **Iteration Docs**: Keep "v1" vs "v2" architecture comparisons
- **Performance Analysis**: Benchmarks, bottleneck identification
- **Security Audit**: Threat modeling, penetration test results

### Using Mermaid Diagrams

All diagrams use Mermaid for version control and easy updates:

- **System Architecture**: C4 diagrams showing services and boundaries
- **Sequence Diagrams**: Request flows through services
- **State Diagrams**: Notification lifecycle
- **ER Diagrams**: Database schema

### Philosophy

**Show the messy thinking process** - recruiters value seeing how you iterate, make decisions, and refine architecture. Keep all iterations, mark what worked and what didn't.

## Development Workflow

### Working with Claude

When providing code or discussing features, please:

1. **Specify the service**: manager/dispatcher/subscription
2. **Explain the context**: Where this code fits in the architecture
3. **State the goal**: What problem we're solving
4. **Quality expectations**: Production-ready, well-tested, documented
5. **Be open to suggestions**: Claude will recommend better patterns, frameworks, and industry standards

### Code Quality Standards

- Idiomatic Go code following official style guides
- Comprehensive error handling with proper wrapping
- Clear variable and function names (no abbreviations unless common)
- Comments for complex logic and public APIs
- Structured logging with `log/slog`
- Unit tests for business logic (aim for >80% coverage)
- Integration tests for service interactions
- Pre-commit hooks for formatting and linting

### Recommended Tools & Frameworks

- **Linting**: `golangci-lint` for code quality
- **Validation**: `validator/v10` for struct validation
- **Logging**: `log/slog` (stdlib) for structured logging
- **DI**: `google/wire` for dependency injection (optional, shows advanced Go)
- **Testing**: `testify` for assertions, `mockery` for mocks
- **Migration**: `golang-migrate` for database migrations
- **Tracing**: OpenTelemetry for distributed tracing

## Running the Project

### Prerequisites

- Docker and Docker Compose
- Go 1.25+
- Protocol Buffers compiler (for proto changes)

### Commands

```bash
# Build and run all services
docker-compose up --build

# Build specific service
docker-compose build manager

# Run tests
go test ./...

# Regenerate protobuf (when .proto files change)
protoc --go_out=. --go-grpc_out=. proto/notification.proto
```

## Key Decisions Log

### Why gRPC?

- Type-safe contracts via protobuf
- Better performance than REST for service-to-service communication
- Built-in code generation
- Streaming support for future features

### Why RabbitMQ?

- Proven message broker with strong guarantees
- Support for complex routing patterns
- Dead letter queue functionality
- Good operational tooling

### Why Monorepo with Go Workspaces?

- Shared code reuse (protobuf definitions)
- Atomic changes across services
- Simplified dependency management
- Better developer experience

## Future Enhancements

- **Templating Engine**: HTML/text templates for emails
- **Webhook Support**: Callback URLs for notification status
- **Analytics Dashboard**: Delivery rates, failure analysis
- **Multi-region Support**: Geographic distribution
- **A/B Testing**: Template performance testing

---

**Note**: This project is actively developed as a learning exercise and portfolio piece. Focus is on demonstrating production-ready patterns and system design thinking rather than complete feature coverage.
