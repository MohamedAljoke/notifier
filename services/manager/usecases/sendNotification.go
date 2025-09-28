package usecases

import (
	"context"
	"log"
	pb "notifier/shared/proto/notification"
)

type NotificationService struct {
	pb.UnimplementedNotificationServiceServer
}

func NewNotificationSVC() *NotificationService {
	return &NotificationService{}
}

func (n *NotificationService) SendNotification(ctx context.Context, req *pb.SendNotificationRequest) (*pb.SendNotificationResponse, error) {
	log.Printf("Received notification request: Type=%s, Recipient=%s", req.Type, req.Recipient)

	// TODO: Add quota validation
	// TODO: Send to RabbitMQ

	return &pb.SendNotificationResponse{
		NotificationId: "test-123",
		Status:         "queued",
		Message:        "Notification queued successfully",
	}, nil
}
