#!/usr/bin/env bash
# Healthy while the last successful backup is less than 26 h old. Before the first success, healthy only
# during the first 10 minutes after the container started (the start-up backup runs then).
set -uo pipefail
MARKER=/state/last-success
STARTED=/tmp/started-at
MAX_AGE=$((26 * 3600))
GRACE=600
now=$(date +%s)

if [ -s "$MARKER" ]; then
  last=$(cat "$MARKER")
  if [[ "$last" =~ ^[0-9]+$ ]] && [ $((now - last)) -lt "$MAX_AGE" ]; then exit 0; fi
  echo "last successful backup is older than 26 h (marker $last)"
  exit 1
fi
started=$(cat "$STARTED" 2>/dev/null || echo 0)
if [[ "$started" =~ ^[0-9]+$ ]] && [ $((now - started)) -lt "$GRACE" ]; then exit 0; fi
echo "no successful backup yet"
exit 1
