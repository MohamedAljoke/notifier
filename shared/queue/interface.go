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

type QueueManager interface {
	Publish(ctx context.Context, queueName string, msg *Message) error
	Close() error
}
