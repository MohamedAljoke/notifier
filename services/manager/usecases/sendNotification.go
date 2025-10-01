package usecases

import (
	"context"
	"fmt"
	"strings"

	"manager/internal/queue"
	"manager/internal/quota"
	pb "shared/proto/notification"
)

type NotificationService struct {
	pb.UnimplementedNotificationServiceServer
	quotaManager quota.QuotaManager
	queueManager queue.QueueManager
}

func NewNotificationSVC(quotaManager quota.QuotaManager, queueManager queue.QueueManager) *NotificationService {
	return &NotificationService{
		quotaManager: quotaManager,
		queueManager: queueManager,
	}
}

func (n *NotificationService) SendNotification(ctx context.Context, req *pb.SendNotificationRequest) (*pb.SendNotificationResponse, error) {
	// Reserve quota
	reservation, err := n.quotaManager.Reserve(ctx, &quota.QuotaReserveRequest{
		TenantID:         req.TenantId,
		NotificationType: strings.ToLower(req.Type.String()), // Convert EMAIL -> email
		Count:            1,
	})
	if err != nil {
		return nil, err
	}

	// Publish to RabbitMQ
	msg := &queue.Message{
		TenantID:         req.TenantId,
		NotificationID:   reservation.ID,
		NotificationType: strings.ToLower(req.Type.String()),
		Recipient:        req.Recipient,
		Subject:          req.Subject,
		Content:          req.Content,
		Template:         req.Template,
		TemplateData:     req.TemplateData,
	}

	if err := n.queueManager.Publish(ctx, queue.NotificationsDispatchQueue, msg); err != nil {
		// Refund quota on publish failure
		n.quotaManager.Refund(ctx, reservation.ID)
		return nil, fmt.Errorf("failed to queue notification: %w", err)
	}

	return &pb.SendNotificationResponse{
		NotificationId: reservation.ID,
		Status:         "queued",
		Message:        "Notification queued successfully",
	}, nil
}
