#!/bin/bash

# Script to check current quota usage in Redis

TENANT_ID="${1:-tenant-123}"
TYPE="${2:-EMAIL}"

# Get current month in YYYY-MM format
MONTH=$(date +%Y-%m)

echo "📊 Checking quota for tenant: $TENANT_ID"
echo "  Type: $TYPE"
echo "  Month: $MONTH"
echo ""

# Check Redis
KEY="quota:monthly:$TENANT_ID:$TYPE:$MONTH"

echo "🔍 Querying Redis..."
USAGE=$(docker exec notifier-redis redis-cli GET "$KEY" 2>/dev/null)

if [ -z "$USAGE" ]; then
  echo "  No usage recorded yet (0 sent)"
else
  echo "  Current usage: $USAGE"
fi

# Show TTL
TTL=$(docker exec notifier-redis redis-cli TTL "$KEY" 2>/dev/null)
if [ "$TTL" -gt 0 ]; then
  DAYS=$((TTL / 86400))
  echo "  Resets in: $DAYS days"
fi

echo ""
echo "💡 Tip: Pro plan limit is 500 emails/month"
