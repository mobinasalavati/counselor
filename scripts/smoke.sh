#!/usr/bin/env bash
# Smoke test against the nginx entrypoint. Usage: scripts/smoke.sh [base_url]
set -euo pipefail
base="${1:-http://localhost}"
retry=(--retry 5 --retry-connrefused --retry-delay 1)
# A syntactically valid 43-character access token that belongs to no student.
token=$(printf 'k%.0s' $(seq 43))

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

echo "7) a student access link serves the SPA shell with no-referrer"
shell=$(curl -fsS "${retry[@]}" -D - "$base/s/$token" | tr -d '\r')
grep -q 'dir="rtl"' <<<"$shell"
grep -iq '^referrer-policy: no-referrer' <<<"$shell"

echo "8) /me serves the SPA shell"
page=$(curl -fsS "${retry[@]}" "$base/me")
grep -q 'dir="rtl"' <<<"$page"

echo "9) verify-pin is still proxied to the backend"
pin=$(curl -sS "${retry[@]}" -X POST -H "Origin: $base" -H 'Content-Type: application/json' \
  -d '{"pin":"0000"}' "$base/s/$token/verify-pin")
grep -q '"code":"invalid_credentials"' <<<"$pin"

echo "SMOKE OK"
