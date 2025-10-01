#!/bin/bash

# Script to reset quota for a tenant (useful for testing)

TENANT_ID="${1:-tenant-123}"
TYPE="${2:-EMAIL}"

if [ "$1" = "--all" ]; then
  echo "🗑️ Deleting ALL quota keys..."
  docker exec notifier-redis redis-cli --scan --pattern "quota:*" | xargs docker exec -i notifier-redis redis-cli DEL
  echo "✅ All quota keys deleted"
else
  MONTH=$(date +%Y-%m)
  KEY="quota:monthly:$TENANT_ID:$TYPE:$MONTH"

  echo "🗑️ Resetting quota for:"
  echo "  Tenant: $TENANT_ID"
  echo "  Type: $TYPE"
  echo "  Key: $KEY"
  echo ""

  DELETED=$(docker exec notifier-redis redis-cli DEL "$KEY")

  if [ "$DELETED" -eq 1 ]; then
    echo "✅ Quota reset successfully"
  else
    echo "⚠️ Key did not exist (already at 0)"
  fi
fi

echo ""
