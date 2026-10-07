#!/usr/bin/env bash
# Smoke test against the nginx entrypoint. Usage: scripts/smoke.sh [base_url]
set -euo pipefail
base="${1:-http://localhost}"

echo "1) GET /api/v1/healthz through nginx"
body=$(curl -fsS "$base/api/v1/healthz")
echo "$body"
grep -q '"status":"ok"' <<<"$body"

echo "2) GET / serves the RTL SPA shell"
curl -fsS "$base/" | grep -q 'dir="rtl"'

echo "3) /s/ responses carry Referrer-Policy: no-referrer"
curl -sI "$base/s/some-token/anything" | tr -d '\r' | grep -iq '^referrer-policy: no-referrer'

echo "4) unknown API route returns the JSON error envelope"
curl -sS "$base/api/v1/nope" | grep -q '"code":"not_found"'

echo "SMOKE OK"
