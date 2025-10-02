package main

import (
	"context"
	"log"
	"net"
	"os"

	"manager/internal/quota"
	"manager/usecases"
	"shared/cache"
	pb "shared/proto/notification"
	"shared/queue"
	"shared/tracing"

	"github.com/redis/go-redis/v9"
	grpc "google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

const GrpcAddr = "8082"

type App struct {
	Config *Config
}

func main() {
	app := App{
		Config: LoadConfig(),
	}

	// Initialize tracing
	ctx := context.Background()
	shutdown, err := tracing.InitTracer(tracing.Config{
		ServiceName:    "notifier-manager",
		ServiceVersion: "1.0.0",
		JaegerEndpoint: "jaeger:4317",
		Enabled:        true,
	})
	if err != nil {
		log.Fatalf("Failed to initialize tracing: %v", err)
	}
	defer func() {
		if err := shutdown(ctx); err != nil {
			log.Printf("Error shutting down tracer: %v", err)
		}
	}()

	queueConn, err := queue.ConnectRabbitMQ("guest", "guest", "rabbitmq:5672", "")
	if err != nil {
		log.Fatalf("Failed to connect to RabbitMQ: %v", err)
	}
	defer queueConn.Close()

	queueManager, err := queue.NewRabbitMQManager(queueConn)
	if err != nil {
		log.Fatalf("Failed to create RabbitMQ manager: %v", err)
	}
	defer queueManager.Close()

	// Declare the notifications dispatch queue
	if err := queueManager.DeclareQueue(queue.NotificationsDispatchQueue); err != nil {
		log.Fatalf("Failed to declare queue: %v", err)
	}

	// Setup dependencies
	redisClient := app.setupRedis()
	quotaManager := app.setupQuotaManager(redisClient)

	// Start server with dependencies
	app.startGRPCServer(quotaManager, queueManager)
}

func (app *App) startGRPCServer(quotaManager quota.QuotaManager, queueManager queue.QueueManager) {
	// Create notification service
	notificationSVC := usecases.NewNotificationSVC(quotaManager, queueManager)

	// Create and start gRPC server
	lis, err := net.Listen("tcp", ":"+GrpcAddr)
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	s := grpc.NewServer()
	pb.RegisterNotificationServiceServer(s, notificationSVC)

	// Enable gRPC reflection for grpcurl/testing
	reflection.Register(s)

	log.Printf("gRPC server listening on port %s", GrpcAddr)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}

// setupRedis creates and tests Redis connection
func (app *App) setupRedis() *redis.Client {
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		redisURL = "localhost:6379"
	}

	client := redis.NewClient(&redis.Options{
		Addr: redisURL,
		DB:   0,
	})

	// Test connection
	ctx := context.Background()
	if err := client.Ping(ctx).Err(); err != nil {
		log.Fatalf("Failed to connect to Redis: %v", err)
	}

	log.Println("✅ Connected to Redis")
	return client
}

// setupQuotaManager creates quota manager with storage and plan provider
func (app *App) setupQuotaManager(redisClient *redis.Client) quota.QuotaManager {
	// Create storage layer (Redis implementation)
	storage := cache.NewRedisClient(redisClient)

	// Create plan provider
	planProvider := quota.NewStaticPlanProvider()

	// Inject dependencies into quota manager
	quotaManager := quota.NewQuotaManager(storage, planProvider)

	log.Println("✅ Quota manager initialized")
	return quotaManager
}
