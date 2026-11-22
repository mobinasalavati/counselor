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

echo "10) / carries a CSP with frame-ancestors 'none' and X-Content-Type-Options: nosniff"
headers=$(curl -sI "${retry[@]}" "$base/" | tr -d '\r')
grep -iq "^content-security-policy:.*frame-ancestors 'none'" <<<"$headers"
grep -iq '^x-content-type-options: nosniff' <<<"$headers"

echo "11) a missing bundle file is a real 404; index.html is revalidated on every load"
headers=$(curl -sI "${retry[@]}" "$base/assets/nope.js" | tr -d '\r')
code=$(head -n 1 <<<"$headers" | awk '{print $2}')
[ "$code" = 404 ] || { echo "expected 404 for /assets/nope.js, got $code"; exit 1; }
for path in /index.html /; do
  headers=$(curl -sI "${retry[@]}" "$base$path" | tr -d '\r')
  grep -iq '^cache-control: no-cache' <<<"$headers" || { echo "expected Cache-Control: no-cache on $path"; exit 1; }
done

echo "12) a mistyped /s/ link serves the SPA; /s/logout still reaches the backend"
page=$(curl -fsS "${retry[@]}" "$base/s/abc")
grep -q 'dir="rtl"' <<<"$page"
# The backend answers 204 with a request id and clears the student cookie; nginx's own 404 or the SPA shell
# would be HTML.
resp=$(curl -sS "${retry[@]}" -i -X POST -H "Origin: $base" "$base/s/logout" | tr -d '\r')
head -n 1 <<<"$resp" | grep -q ' 204 ' || { echo "expected 204 from POST /s/logout"; echo "$resp"; exit 1; }
grep -iq '^x-request-id:' <<<"$resp" || { echo "POST /s/logout did not come from the backend"; exit 1; }
if grep -iq 'text/html' <<<"$resp"; then echo "POST /s/logout answered HTML"; exit 1; fi

# Steps 13-16 exercise the rate limits. They use plain curl without --retry, which would retry 429 answers.
# The backend allows 5 logins per minute per client address and 10 per hour per email: each phase gets its
# own throwaway address so the hourly budget is never the limit that fires.
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
hdr="$tmp/headers"
run_id="$$-$RANDOM"

# login_status <email> [extra curl args]: one wrong-password login; prints the status code, leaves the
# response headers in $hdr and the body in $tmp/body.
login_status() {
  local email=$1
  shift
  curl -sS --max-time 20 -X POST -H "Origin: $base" -H 'Content-Type: application/json' "$@" \
    -d "{\"email\":\"$email\",\"password\":\"wrong-password\"}" \
    -D "$hdr" -o "$tmp/body" -w '%{http_code}' "$base/api/v1/auth/login"
}

echo "13) a login with Origin: $base and a wrong password is 401, not 403"
email_a="smoke-a-$run_id@example.com"
code=$(login_status "$email_a")
if [ "$code" = 429 ]; then
  # A previous run (or any other login from this address) used the minute's budget: wait it out once.
  wait_s=$(grep -i '^retry-after:' "$hdr" | tr -d '\r' | awk '{print $2}')
  [[ "$wait_s" =~ ^[0-9]+$ ]] || wait_s=60
  echo "   login budget in use, waiting $((wait_s + 1)) s"
  sleep $((wait_s + 1))
  code=$(login_status "$email_a")
fi
[ "$code" = 401 ] || { echo "expected 401, got $code"; cat "$tmp/body"; exit 1; }
grep -q '"code":"invalid_credentials"' "$tmp/body"

echo "14) twenty verify-pin calls with distinct tokens inside 10 s are never answered by the edge 429"
started=$SECONDS
for i in $(seq 1 20); do
  # A well-formed token (43 base64url characters whose last one is A, Q, g or w): only those own a
  # per-token budget in the backend; any other shape shares one junk budget of 10 per minute per client.
  # It differs from the token that the log checks search for.
  tok=$(printf 'p%041dA' "$i")
  code=$(curl -sS --max-time 10 -X POST -H "Origin: $base" -H 'Content-Type: application/json' \
    -d '{"pin":"0000"}' -D "$hdr" -o "$tmp/body" -w '%{http_code}' "$base/s/$tok/verify-pin")
  if [ "$code" != 401 ]; then
    echo "verify-pin call $i answered $code, expected 401"
    cat "$hdr" "$tmp/body"
    exit 1
  fi
done
# 20 calls stay far below the edge burst of 60 at any speed; the elapsed time is informational.
echo "   20 calls answered 401 in $((SECONDS - started))s"

echo "15) six logins with six different spoofed X-Forwarded-For values: five 401, then 429"
# Spend what is left of this address's minute budget, then wait until every recorded attempt has left the
# backend's one-minute window, so the six logins below start from a full budget.
drained=0
for _ in 1 2 3 4 5 6; do
  code=$(login_status "$email_a")
  if [ "$code" = 429 ]; then drained=1; break; fi
done
[ "$drained" = 1 ] || { echo "the login limiter never answered 429 while draining"; exit 1; }
echo "   waiting 61 s for the login budget of this address to reset"
sleep 61
email_b="smoke-b-$run_id@example.com"
for i in 1 2 3 4 5 6; do
  code=$(login_status "$email_b" -H "X-Forwarded-For: 203.0.113.$i")
  if [ "$i" -le 5 ]; then want=401; else want=429; fi
  [ "$code" = "$want" ] || { echo "login $i with a spoofed X-Forwarded-For answered $code, expected $want"; cat "$tmp/body"; exit 1; }
done
grep -q '"code":"rate_limited"' "$tmp/body"
echo "   the 6th login was limited although every X-Forwarded-For differed"

echo "16) 100 rapid POST /s/logout: the edge limiter answers 429 with the JSON envelope"
# One curl process with a URL range keeps the connection alive, so the 100 calls arrive faster than the
# edge rate (120 per minute, burst 60). The query string only makes the URLs distinct.
curl -sS --max-time 60 -X POST -H "Origin: $base" -D "$tmp/logout-headers" \
  -o "$tmp/logout-#1" -w '%{http_code} %{content_type}\n' "$base/s/logout?n=[1-100]" >"$tmp/logout-codes"
limited=$(grep -c '^429 application/json' "$tmp/logout-codes" || true)
[ "$limited" -ge 1 ] || { echo "no 429 with content-type application/json among 100 calls"; sort "$tmp/logout-codes" | uniq -c; exit 1; }
grep -lq '"code":"rate_limited"' "$tmp"/logout-[0-9]* || { echo 'no response body with "code":"rate_limited"'; exit 1; }
grep -iq '^retry-after: 60' "$tmp/logout-headers" || { echo "the edge 429 carries no Retry-After: 60"; exit 1; }
echo "   $limited of 100 calls were answered by the edge limiter"

echo "NOTE: logins from this address are limited for about one minute now, and /s/ requests for a few seconds"
echo "SMOKE OK"
