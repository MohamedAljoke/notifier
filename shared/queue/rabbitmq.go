package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	amqp "github.com/rabbitmq/amqp091-go"
)

type RabbitMQManager struct {
	conn *amqp.Connection
	ch   *amqp.Channel
}

var _ QueueManager = (*RabbitMQManager)(nil)

func NewRabbitMQManager(conn *amqp.Connection) (*RabbitMQManager, error) {
	ch, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("failed to open channel: %w", err)
	}

	log.Println("✅ RabbitMQ manager initialized")
	return &RabbitMQManager{
		conn: conn,
		ch:   ch,
	}, nil
}

func (rm *RabbitMQManager) DeclareQueue(queueName string) error {
	_, err := rm.ch.QueueDeclare(
		queueName, // name
		true,      // durable (survive broker restart)
		false,     // auto-delete
		false,     // exclusive
		false,     // no-wait
		nil,       // arguments
	)
	if err != nil {
		return fmt.Errorf("failed to declare queue %s: %w", queueName, err)
	}
	return nil
}

func (rm *RabbitMQManager) Publish(ctx context.Context, queueName string, msg *Message) error {
	// Serialize message to JSON
	body, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal message: %w", err)
	}

	// Publish message
	err = rm.ch.Publish(
		"",        // exchange (use default)
		queueName, // routing key (queue name)
		false,     // mandatory
		false,     // immediate
		amqp.Publishing{
			DeliveryMode: amqp.Persistent, // Survive broker restart
			ContentType:  "application/json",
			Body:         body,
		},
	)

	if err != nil {
		return fmt.Errorf("failed to publish message: %w", err)
	}

	return nil
}

func (rm *RabbitMQManager) Consume(queueName string, handler MessageHandler) error {
	// Start consuming messages from the queue
	msgs, err := rm.ch.Consume(
		queueName, // queue
		"",        // consumer tag (auto-generated)
		false,     // auto-ack (manual acknowledgment for reliability)
		false,     // exclusive
		false,     // no-local
		false,     // no-wait
		nil,       // args
	)
	if err != nil {
		return fmt.Errorf("failed to register consumer: %w", err)
	}

	log.Printf("✅ Consumer started for queue: %s", queueName)

	// Process messages in a blocking loop
	for delivery := range msgs {
		// Deserialize message from JSON
		var msg Message
		if err := json.Unmarshal(delivery.Body, &msg); err != nil {
			log.Printf("❌ Failed to unmarshal message: %v", err)
			delivery.Nack(false, false) // Reject and don't requeue
			continue
		}

		// Process message with handler
		if err := handler(&msg); err != nil {
			log.Printf("❌ Handler failed for message %s: %v", msg.NotificationID, err)
			delivery.Nack(false, true) // Reject and requeue for retry
			continue
		}

		// Acknowledge successful processing
		if err := delivery.Ack(false); err != nil {
			log.Printf("⚠️ Failed to acknowledge message: %v", err)
		}
	}

	return nil
}

func (rm *RabbitMQManager) Close() error {
	if err := rm.ch.Close(); err != nil {
		return err
	}
	return rm.conn.Close()
}

func ConnectRabbitMQ(username, password, host, vhost string) (*amqp.Connection, error) {
	return amqp.Dial(fmt.Sprintf("amqp://%s:%s@%s/%s", username, password, host, vhost))
}
