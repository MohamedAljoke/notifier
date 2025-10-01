# ADR 002: RabbitMQ for Asynchronous Notification Processing

**Status**: Accepted
**Date**: 2025-10-01
**Deciders**: System Architect

## Context

The notification system needs to:
- Decouple API requests from actual notification delivery
- Handle different notification types (email, SMS, WhatsApp)
- Support retry logic and dead letter queues
- Scale workers independently per notification type
- Provide delivery guarantees (at-least-once)

## Decision

We will use **RabbitMQ** as the message broker with a **topic exchange** pattern for routing notifications to type-specific queues.

### Architecture

```
Manager Service (Publisher)
    ↓
RabbitMQ Exchange (topic: "notifications")
    ├─ routing key: "email"    → Queue: notifications.email    → Email Worker
    ├─ routing key: "sms"      → Queue: notifications.sms      → SMS Worker
    └─ routing key: "whatsapp" → Queue: notifications.whatsapp → WhatsApp Worker
```

### Topology Configuration

**Exchange**:
- Name: `notifications`
- Type: `topic`
- Durable: `true` (survives broker restart)

**Queues**:
```
notifications.email    → Routing key: "email"
notifications.sms      → Routing key: "sms"
notifications.whatsapp → Routing key: "whatsapp"
notifications.telegram → Routing key: "telegram"
```

**Message Properties**:
- `ContentType`: `application/json`
- `DeliveryMode`: `Persistent` (disk-backed)
- `MessageId`: Unique notification ID

### Message Format

```json
{
  "id": "notif-12345",
  "reservation_id": "rsv_xyz",
  "tenant_id": "tenant-123",
  "type": "email",
  "recipient": "user@example.com",
  "subject": "Welcome!",
  "content": "Hello World",
  "template_data": {
    "name": "John"
  }
}
```

## Implementation

### Publisher (Manager Service)

```go
type Publisher interface {
    Publish(ctx context.Context, msg *NotificationMessage) error
    Close() error
}

type RabbitMQPublisher struct {
    conn    *amqp.Connection
    channel *amqp.Channel
}

// Topology setup on initialization
func setupTopology() {
    // 1. Declare exchange
    channel.ExchangeDeclare("notifications", "topic", durable=true)

    // 2. Declare queues
    channel.QueueDeclare("notifications.email", durable=true)

    // 3. Bind queue to exchange
    channel.QueueBind("notifications.email", "email", "notifications")
}

// Publish with routing key = notification type
func Publish(msg *NotificationMessage) {
    channel.PublishWithContext(
        ctx,
        "notifications",  // exchange
        msg.Type,         // routing key (email, sms, etc)
        amqp.Publishing{
            Body: json.Marshal(msg),
            DeliveryMode: amqp.Persistent,
        },
    )
}
```

### Consumer (Dispatcher/Worker Services)

```go
func (d *Dispatcher) Consume(queueName string) {
    msgs, _ := channel.Consume(queueName, ...)

    for msg := range msgs {
        var notif NotificationMessage
        json.Unmarshal(msg.Body, &notif)

        // Send notification
        err := strategy.Send(ctx, &notif)

        if err != nil {
            // Refund quota
            quotaService.Refund(ctx, notif.ReservationID)

            // Retry or move to DLQ
            msg.Nack(false, shouldRetry(err))
        } else {
            // Confirm quota usage
            quotaService.Confirm(ctx, notif.ReservationID)
            msg.Ack(false)
        }
    }
}
```

## Consequences

### Positive
✅ Decoupled architecture (Manager doesn't wait for delivery)
✅ Independent scaling per notification type
✅ Built-in retry and DLQ support
✅ Persistent messages (no data loss)
✅ Flexible routing (topic exchange)
✅ Industry-standard (proven reliability)

### Negative
❌ Additional infrastructure dependency
❌ Message ordering not guaranteed
❌ Complexity in failure handling
❌ Network latency (vs in-process queue)

### Mitigations
- RabbitMQ clustering for HA
- Dead letter queues for failed messages
- Monitoring and alerting on queue depth
- Circuit breakers for downstream services

## Alternatives Considered

### 1. Kafka
**Rejected**: Overkill for our use case
- Pros: High throughput, ordering guarantees, replay capability
- Cons: Complex operations, resource-heavy, unnecessary for notification system

### 2. AWS SQS
**Considered**: Good for AWS deployments
- Pros: Managed service, no ops burden
- Cons: Vendor lock-in, higher latency, no complex routing

### 3. Redis Streams
**Rejected**: Limited DLQ support, less mature
- Pros: Same infrastructure as quota system
- Cons: Not designed for message brokering, poor tooling

### 4. Direct Database Queue
**Rejected**: Not scalable
- Pros: Simple, no extra dependency
- Cons: Polling overhead, poor throughput, database bottleneck

## Design Rationale

### Why Topic Exchange?
- Flexible routing based on notification type
- Easy to add new notification types (just add queue binding)
- Workers subscribe to specific queues

### Why Not Fanout?
- Would send every message to every queue (inefficient)

### Why Not Direct?
- Less flexible than topic for future patterns (e.g., `email.high-priority`)

## Failure Scenarios

| Scenario | Detection | Action | Outcome |
|----------|-----------|--------|---------|
| Publish fails | Error from `Publish()` | Refund quota immediately | No message loss |
| Worker crashes | Unacknowledged message | RabbitMQ requeues | Message redelivered |
| Provider fails | Worker catches error | Refund quota, Nack message | Retry or DLQ |
| RabbitMQ down | Connection error | Circuit breaker, return 503 | Graceful degradation |

## Monitoring

Key metrics to track:
- Queue depth (alert if > 1000)
- Message publish rate
- Consumer lag
- Dead letter queue size
- Connection errors

## Future Enhancements

1. **Priority Queues**: High-priority notifications processed first
2. **Delayed Messages**: Schedule notifications for future delivery
3. **Dead Letter Queue Replay**: Re-process failed messages after fix
4. **Multi-Region**: Cross-region replication for geo-distribution

## References
- [RabbitMQ Best Practices](https://www.rabbitmq.com/tutorials/tutorial-one-go.html)
- [Topic Exchange Pattern](https://www.rabbitmq.com/tutorials/tutorial-five-go.html)
- Code: `services/manager/internal/queue/rabbitmq.go`
