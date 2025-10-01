# Final Notification System Architecture (Simplified)

## System Overview - Mermaid Diagram

```mermaid
graph TD
    Client[API Client<br/>with API Key + Secret]

    subgraph "Authentication Service (Port 8083)"
        AuthService([Token Exchange Service])
        style AuthService fill:#ffcc80,stroke:#f57c00,stroke-width:2px,color:#000000
    end

    subgraph "API Gateway (Port 8080)"
        Gateway([Rate Limiter + JWT Validator])
        style Gateway fill:#81d4fa,stroke:#0288d1,stroke-width:2px,color:#000000
    end

    subgraph "Notification Orchestrator (Port 8082)"
        Orchestrator([Quota Validator + Business Logic])
        style Orchestrator fill:#ce93d8,stroke:#8e24aa,stroke-width:2px,color:#000000
    end

    subgraph "Permission & Usage Systems"
        TenantDB[("Tenant Roles<br/>PostgreSQL")]
        UsageService[("Quota Service<br/>Redis + PostgreSQL")]
        style TenantDB fill:#cfd8dc,stroke:#546e7a,stroke-width:1px,color:#000000
        style UsageService fill:#cfd8dc,stroke:#546e7a,stroke-width:1px,color:#000000
    end

    subgraph "Message Queue"
        RabbitMQ([RabbitMQ<br/>notification.requests])
        style RabbitMQ fill:#ffe0b2,stroke:#fb8c00,stroke-width:2px,color:#000000
    end

    subgraph "Delivery Workers"
        EmailWorker([Email Worker<br/>SendGrid/SMTP])
        SMSWorker([SMS Worker<br/>Twilio])
        WhatsAppWorker([WhatsApp Worker<br/>WhatsApp API])
        style EmailWorker fill:#81c784,stroke:#2e7d32,stroke-width:2px,color:#000000
        style SMSWorker fill:#81c784,stroke:#2e7d32,stroke-width:2px,color:#000000
        style WhatsAppWorker fill:#81c784,stroke:#2e7d32,stroke-width:2px,color:#000000
    end

    %% Authentication Flow
    Client -->|1. Exchange API Key + Secret| AuthService
    AuthService -->|"JWT Token (15min TTL)"| Client

    %% Notification Flow
    Client -->|2. POST /v1/notifications<br/>Authorization: Bearer JWT| Gateway
    Gateway -->|+ X-Tenant-ID<br/>+ X-User-Role| Orchestrator

    %% Validation Flow
    Orchestrator --> TenantDB
    Orchestrator --> UsageService
    Orchestrator -->|If quota + permission OK| RabbitMQ

    %% Delivery Flow
    RabbitMQ --> EmailWorker
    RabbitMQ --> SMSWorker
    RabbitMQ --> WhatsAppWorker
    EmailWorker -->|Update status| UsageService
    SMSWorker -->|Update status| UsageService
    WhatsAppWorker -->|Update status| UsageService
```
