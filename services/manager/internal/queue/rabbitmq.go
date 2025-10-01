package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/streadway/amqp"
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

func (rm *RabbitMQManager) Close() error {
	if err := rm.ch.Close(); err != nil {
		return err
	}
	return rm.conn.Close()
}

func ConnectRabbitMQ(username, password, host, vhost string) (*amqp.Connection, error) {
	return amqp.Dial(fmt.Sprintf("amqp://%s:%s@%s/%s", username, password, host, vhost))
}
