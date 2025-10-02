package handlers

import (
	"context"
	"shared/queue"
)

// WhatsAppHandler implements the ChannelHandler interface for WhatsApp notifications
type WhatsAppHandler struct {
	providerName string
}

var _ ChannelHandler = (*WhatsAppHandler)(nil)

func NewWhatsAppHandler(providerName string) *WhatsAppHandler {
	return &WhatsAppHandler{
		providerName: providerName,
	}
}

func (h *WhatsAppHandler) Send(ctx context.Context, msg *queue.Message) (*SendResult, error) {
	// TODO: Implement WhatsApp sending logic
	return nil, nil
}

func (h *WhatsAppHandler) GetChannelType() string {
	return "whatsapp"
}

func (h *WhatsAppHandler) ValidateMessage(msg *queue.Message) error {
	// TODO: Implement validation
	return nil
}

func (h *WhatsAppHandler) GetProviderName() string {
	return h.providerName
}
