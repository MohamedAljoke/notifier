package main

import (
	"log"
	"net"

	"manager/usecases"
	pb "notifier/shared/proto/notification"

	grpc "google.golang.org/grpc"
)

const GrpcAddr = "8082"

type App struct {
	Config *Config
}

func main() {
	app := App{
		Config: LoadConfig(),
	}

	app.startGRPCServer()
}

func (app *App) startGRPCServer() {
	lis, err := net.Listen("tcp", ":"+GrpcAddr)
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	// Create gRPC server
	s := grpc.NewServer()
	notificationSVC := usecases.NewNotificationSVC()
	// Register notification service
	pb.RegisterNotificationServiceServer(s, notificationSVC)

	log.Printf("gRPC server listening on port %s", GrpcAddr)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}
