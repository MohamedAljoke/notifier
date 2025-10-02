package handlers

import (
	"context"
	"shared/queue"
)

type SendResult struct {
	Success      bool
	MessageID    string // Provider-specific message ID (e.g., AWS SES MessageId, Twilio SID)
	Error        error
	ProviderName string // "sendgrid", "twilio", "whatsapp-business-api"
	Retryable    bool   // Whether the failure is transient and should be retried
}

// ChannelHandler defines the strategy interface for different notification channels
// Each channel (Email, SMS, WhatsApp, Telegram) implements this interface
type ChannelHandler interface {
	// Send dispatches the notification through the specific channel
	// Returns SendResult with provider-specific details
	Send(ctx context.Context, msg *queue.Message) (*SendResult, error)

	// GetChannelType returns the notification type this handler supports
	// e.g., "email", "sms", "whatsapp", "telegram"
	GetChannelType() string

	// ValidateMessage checks if the message has required fields for this channel
	// e.g., Email requires valid email format in Recipient
	ValidateMessage(msg *queue.Message) error

	// GetProviderName returns the underlying provider name
	// e.g., "sendgrid", "ses", "twilio", "whatsapp-cloud-api"
	GetProviderName() string
}
