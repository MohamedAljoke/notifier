package handlers

import (
	"context"
	"shared/queue"
)

// EmailHandler implements the ChannelHandler interface for email notifications
type EmailHandler struct {
	providerName string
}

var _ ChannelHandler = (*EmailHandler)(nil)

func NewEmailHandler(providerName string) *EmailHandler {
	return &EmailHandler{
		providerName: providerName,
	}
}

func (h *EmailHandler) Send(ctx context.Context, msg *queue.Message) (*SendResult, error) {
	// TODO: Implement email sending logic
	return nil, nil
}

func (h *EmailHandler) GetChannelType() string {
	return "email"
}

func (h *EmailHandler) ValidateMessage(msg *queue.Message) error {
	// TODO: Implement validation
	return nil
}

func (h *EmailHandler) GetProviderName() string {
	return h.providerName
}
