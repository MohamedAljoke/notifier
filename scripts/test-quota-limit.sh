#!/bin/bash

# Script to test quota limits by sending multiple notifications

TENANT_ID="${1:-tenant-test}"
COUNT="${2:-10}"

echo "🔄 Sending $COUNT notifications to test quota..."
echo "  Tenant: $TENANT_ID"
echo ""

success=0
failed=0

for i in $(seq 1 $COUNT); do
  response=$(grpcurl -plaintext -d '{
    "tenant_id": "'"$TENANT_ID"'",
    "type": "EMAIL",
    "recipient": "test@example.com",
    "subject": "Test #'"$i"'",
    "content": "Testing quota limits - message #'"$i"'"
  }' localhost:8082 notification.NotificationService/SendNotification 2>&1)

  if echo "$response" | grep -q "notification_id"; then
    ((success++))
    if [ $((i % 10)) -eq 0 ]; then
      echo "✅ Sent $i/$COUNT"
    fi
  else
    ((failed++))
    echo "❌ Failed at request $i"
    echo "   Reason: $response"
    break
  fi
done

echo ""
echo "📊 Results:"
echo "  ✅ Success: $success"
echo "  ❌ Failed: $failed"
