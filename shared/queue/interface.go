package queue

import "context"

const (
	NotificationsDispatchQueue = "notifications.dispatch.queue"
)

type Message struct {
	TenantID         string
	NotificationID   string
	NotificationType string
	Recipient        string
	Subject          string
	Content          string
	Template         string
	TemplateData     map[string]string
}

// MessageHandler is a callback function for processing consumed messages
type MessageHandler func(msg *Message) error

type QueueManager interface {
	Publish(ctx context.Context, queueName string, msg *Message) error
	Consume(queueName string, handler MessageHandler) error
	Close() error
}
