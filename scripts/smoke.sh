#!/usr/bin/env bash
# Smoke test against the nginx entrypoint. Usage: scripts/smoke.sh [base_url]
set -euo pipefail
base="${1:-http://localhost}"
retry=(--retry 5 --retry-connrefused --retry-delay 1)

echo "1) GET /api/v1/healthz through nginx"
body=$(curl -fsS "${retry[@]}" "$base/api/v1/healthz")
echo "$body"
grep -q '"status":"ok"' <<<"$body"

echo "2) GET / serves the RTL SPA shell"
page=$(curl -fsS "${retry[@]}" "$base/")
grep -q 'dir="rtl"' <<<"$page"

echo "3) /s/ responses carry Referrer-Policy: no-referrer"
headers=$(curl -sI "${retry[@]}" "$base/s/some-token/anything" | tr -d '\r')
grep -iq '^referrer-policy: no-referrer' <<<"$headers"

echo "4) unknown API route returns the JSON error envelope"
err=$(curl -sS "${retry[@]}" "$base/api/v1/nope")
grep -q '"code":"not_found"' <<<"$err"

echo "5) / (SPA) also carries Referrer-Policy: no-referrer"
headers=$(curl -sI "${retry[@]}" "$base/" | tr -d '\r')
grep -iq '^referrer-policy: no-referrer' <<<"$headers"

echo "6) a counselor deep link (/plans/1) serves the SPA shell"
page=$(curl -fsS "${retry[@]}" "$base/plans/1")
grep -q 'dir="rtl"' <<<"$page"

echo "SMOKE OK"
