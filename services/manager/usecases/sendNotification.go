package usecases

import (
	"context"
	"strings"

	"manager/internal/quota"
	pb "shared/proto/notification"
)

type NotificationService struct {
	pb.UnimplementedNotificationServiceServer
	quotaManager quota.QuotaManager
}

func NewNotificationSVC(quotaManager quota.QuotaManager) *NotificationService {
	return &NotificationService{
		quotaManager: quotaManager,
	}
}

func (n *NotificationService) SendNotification(ctx context.Context, req *pb.SendNotificationRequest) (*pb.SendNotificationResponse, error) {

	reservation, err := n.quotaManager.Reserve(ctx, &quota.QuotaReserveRequest{
		TenantID:         req.TenantId,
		NotificationType: strings.ToLower(req.Type.String()), // Convert EMAIL -> email
		Count:            1,
	})
	if err != nil {
		return nil, err
	}
	// TODO: Send to RabbitMQ

	return &pb.SendNotificationResponse{
		NotificationId: reservation.ID,
		Status:         "queued",
		Message:        "Notification queued successfully",
	}, nil
}
