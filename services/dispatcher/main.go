package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"dispatcher/internal/processor"
	"shared/queue"
	"shared/tracing"
)

func main() {
	log.Println("🚀 Starting Dispatcher Service...")

	// Initialize tracing
	ctx := context.Background()
	shutdownTracing, err := tracing.InitTracer(tracing.Config{
		ServiceName:    "notifier-dispatcher",
		ServiceVersion: "1.0.0",
		JaegerEndpoint: "jaeger:4317",
		Enabled:        true,
	})
	if err != nil {
		log.Fatalf("Failed to initialize tracing: %v", err)
	}
	defer func() {
		if err := shutdownTracing(ctx); err != nil {
			log.Printf("Error shutting down tracer: %v", err)
		}
	}()

	// Connect to RabbitMQ
	log.Println("📡 Connecting to RabbitMQ...")
	conn, err := queue.ConnectRabbitMQ("guest", "guest", "rabbitmq:5672", "")
	if err != nil {
		log.Fatalf("❌ Failed to connect to RabbitMQ: %v", err)
	}
	defer conn.Close()

	// Create queue manager
	queueManager, err := queue.NewRabbitMQManager(conn)
	if err != nil {
		log.Fatalf("❌ Failed to create queue manager: %v", err)
	}
	defer queueManager.Close()

	// Declare the queue (ensure it exists)
	if err := queueManager.DeclareQueue(queue.NotificationsDispatchQueue); err != nil {
		log.Fatalf("❌ Failed to declare queue: %v", err)
	}

	// Create message processor
	proc := processor.NewProcessor()
	log.Println("✅ Processor initialized with handlers: email, sms, whatsapp")

	// Setup graceful shutdown
	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, os.Interrupt, syscall.SIGTERM)

	// Start consuming messages in a goroutine
	errChan := make(chan error, 1)
	go func() {
		log.Printf("👂 Listening for messages on queue: %s", queue.NotificationsDispatchQueue)
		err := queueManager.Consume(queue.NotificationsDispatchQueue, proc.Process)
		if err != nil {
			errChan <- err
		}
	}()

	// Wait for shutdown signal or error
	select {
	case <-shutdown:
		log.Println("🛑 Shutdown signal received, stopping gracefully...")
	case err := <-errChan:
		log.Printf("❌ Consumer error: %v", err)
	}

	log.Println("👋 Dispatcher service stopped")
}
