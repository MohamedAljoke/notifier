#!/bin/bash

# Script to check health of all services

echo "🏥 Health Check - Notifier Services"
echo "===================================="
echo ""

# Check Docker containers
echo "1️⃣ Docker Containers:"
docker ps --filter "name=notifier" --format "table {{.Names}}\t{{.Status}}\t{{.Ports}}" | grep -v "^NAMES"
echo ""

# Check Manager gRPC
echo "2️⃣ Manager gRPC Service:"
if grpcurl -plaintext localhost:8082 list > /dev/null 2>&1; then
    echo "  ✅ Manager gRPC is reachable on :8082"
    grpcurl -plaintext localhost:8082 list | grep -v "^$"
else
    echo "  ❌ Manager gRPC is NOT reachable"
fi
echo ""

# Check Redis
echo "3️⃣ Redis:"
if docker exec notifier-redis redis-cli PING > /dev/null 2>&1; then
    echo "  ✅ Redis is healthy"
    KEYS=$(docker exec notifier-redis redis-cli DBSIZE | grep -oE '[0-9]+')
    echo "  📦 Keys in database: $KEYS"
else
    echo "  ❌ Redis is NOT responding"
fi
echo ""

# Check RabbitMQ
echo "4️⃣ RabbitMQ:"
if docker exec notifier-rabbitmq rabbitmqctl status > /dev/null 2>&1; then
    echo "  ✅ RabbitMQ is healthy"
    echo "  🌐 Management UI: http://localhost:15672 (guest/guest)"
else
    echo "  ❌ RabbitMQ is NOT responding"
fi
echo ""

echo "===================================="
echo "✅ Health check complete!"
