package processor

import (
	"context"
	"fmt"
	"log"

	"dispatcher/internal/handlers"
	"shared/queue"
)

type Processor struct {
	handlers map[string]handlers.ChannelHandler
}

func NewProcessor() *Processor {
	return &Processor{
		handlers: map[string]handlers.ChannelHandler{
			"email":    handlers.NewEmailHandler("sendgrid"),
			"whatsapp": handlers.NewWhatsAppHandler("whatsapp-cloud-api"),
		},
	}
}

func (p *Processor) Process(msg *queue.Message) error {
	log.Printf("📨 Processing message: ID=%s Type=%s Tenant=%s",
		msg.NotificationID, msg.NotificationType, msg.TenantID)

	handler, exists := p.handlers[msg.NotificationType]
	if !exists {
		return fmt.Errorf("unsupported notification type: %s", msg.NotificationType)
	}

	if err := handler.ValidateMessage(msg); err != nil {
		return fmt.Errorf("message validation failed: %w", err)
	}

	ctx := context.Background()
	result, err := handler.Send(ctx, msg)
	if err != nil {
		return fmt.Errorf("failed to send notification: %w", err)
	}

	if result != nil && result.Success {
		log.Printf("✅ Notification sent successfully: ID=%s Provider=%s MessageID=%s",
			msg.NotificationID, result.ProviderName, result.MessageID)
	} else if result != nil {
		log.Printf("❌ Notification failed: ID=%s Error=%v Retryable=%t",
			msg.NotificationID, result.Error, result.Retryable)
	}

	return nil
}
