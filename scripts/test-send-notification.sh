#!/bin/bash

# Script to test sending a notification to the Manager service

# Default values
TENANT_ID="${1:-tenant-123}"
TYPE="${2:-EMAIL}"
RECIPIENT="${3:-test@example.com}"
SUBJECT="${4:-Test Notification}"
CONTENT="${5:-Hello from Manager Service!}"

echo "📤 Sending notification..."
echo "  Tenant: $TENANT_ID"
echo "  Type: $TYPE"
echo "  Recipient: $RECIPIENT"
echo ""

grpcurl -plaintext -d '{
  "tenant_id": "'"$TENANT_ID"'",
  "type": "'"$TYPE"'",
  "recipient": "'"$RECIPIENT"'",
  "subject": "'"$SUBJECT"'",
  "content": "'"$CONTENT"'"
}' localhost:8082 notification.NotificationService/SendNotification

echo ""
