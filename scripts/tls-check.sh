#!/usr/bin/env bash
# Checks a running TLS stack (docker-compose.yml + docker-compose.tls.yml) from the deploy host.
# Usage: scripts/tls-check.sh <https_base> [--cacert FILE]
#   e.g. scripts/tls-check.sh https://app.example.com
#        scripts/tls-check.sh https://localhost --cacert /tmp/placeholder.pem
# ENV_FILE (optional) is passed to docker compose as --env-file (default: the repo's .env).
# Every check runs; the script exits non-zero if any failed.
set -uo pipefail

usage() { echo "usage: $0 <https_base> [--cacert FILE]" >&2; exit 2; }
[ $# -ge 1 ] || usage
base="${1%/}"
shift
tls_opts=()
while [ $# -gt 0 ]; do
  case "$1" in
    --cacert) [ $# -ge 2 ] || usage; tls_opts+=(--cacert "$2"); shift 2 ;;
    *) usage ;;
  esac
done
case "$base" in https://*) ;; *) echo "https_base must start with https://" >&2; exit 2 ;; esac

hostport="${base#https://}"
hostport="${hostport%%/*}"
host="${hostport%%:*}"
http_base="http://$host"

cd "$(dirname "$0")/.."
compose=(docker compose -f docker-compose.yml -f docker-compose.tls.yml)
if [ -n "${ENV_FILE:-}" ]; then compose+=(--env-file "$ENV_FILE"); fi

# Schannel (curl on Windows) checks revocation, which a self-signed certificate cannot satisfy.
if curl -V 2>/dev/null | grep -q Schannel; then tls_opts+=(--ssl-no-revoke); fi
curl_https=(curl -sS --max-time 10 "${tls_opts[@]}")
curl_http=(curl -sS --max-time 10)

failed=0
pass() { echo "PASS: $1"; }
fail() { echo "FAIL: $1"; failed=1; }

echo "1) HTTPS /api/v1/healthz returns status ok"
body=$("${curl_https[@]}" "$base/api/v1/healthz" 2>&1)
if grep -q '"status":"ok"' <<<"$body"; then pass "healthz over HTTPS"; else fail "healthz over HTTPS: $body"; fi

echo "2) HTTPS GET / is 200 with HSTS (no includeSubDomains) and the security headers"
headers=$("${curl_https[@]}" -o /dev/null -D - "$base/" 2>&1 | tr -d '\r')
if grep -q '^HTTP/[0-9.]* 200' <<<"$headers"; then pass "GET / status 200"; else fail "GET / status: $(head -1 <<<"$headers")"; fi
if grep -iqx 'strict-transport-security: max-age=31536000' <<<"$headers"; then
  pass "Strict-Transport-Security: max-age=31536000"
else
  fail "Strict-Transport-Security missing or not exactly max-age=31536000: $(grep -i '^strict-transport-security' <<<"$headers")"
fi
for want in 'referrer-policy: no-referrer' 'x-content-type-options: nosniff' 'x-frame-options: DENY'; do
  if grep -iqx "$want" <<<"$headers"; then pass "$want"; else fail "missing header: $want"; fi
done
if grep -iq "^content-security-policy: .*frame-ancestors 'none'" <<<"$headers"; then pass "Content-Security-Policy"; else fail "missing Content-Security-Policy"; fi

echo "3) HSTS also reaches locations that add headers of their own (student link, proxied API error)"
token=$(printf 'k%.0s' $(seq 43))
for path in "/s/$token" "/api/v1/nope"; do
  h=$("${curl_https[@]}" -o /dev/null -D - "$base$path" 2>&1 | tr -d '\r')
  if grep -iqx 'strict-transport-security: max-age=31536000' <<<"$h"; then pass "HSTS on $path"; else fail "no HSTS on $path"; fi
done

echo "4) plain HTTP redirects to HTTPS and never sends HSTS"
h=$("${curl_http[@]}" -o /dev/null -D - "$http_base/plans/1" 2>&1 | tr -d '\r')
if grep -q '^HTTP/[0-9.]* 301' <<<"$h"; then pass "http /plans/1 -> 301"; else fail "http /plans/1 status: $(head -1 <<<"$h")"; fi
if grep -iqx "location: https://$host/plans/1" <<<"$h"; then pass "Location: https://$host/plans/1"; else fail "Location: $(grep -i '^location' <<<"$h")"; fi
if grep -iq '^strict-transport-security' <<<"$h"; then fail "HSTS sent over plain HTTP"; else pass "no HSTS over plain HTTP"; fi

echo "5) the ACME challenge path stays reachable over plain HTTP"
project=$("${compose[@]}" config --no-interpolate 2>/dev/null | awk '/^name:/ {print $2; exit}')
webroot_vol="${project:-konkoor-prod}_acme-webroot"
if ! docker volume inspect "$webroot_vol" >/dev/null 2>&1; then
  fail "volume $webroot_vol does not exist (TLS stack not deployed)"
else
  challenge="tls-check-$(date +%s)-$RANDOM"
  # MSYS_NO_PATHCONV keeps Git Bash on Windows from rewriting the container paths.
  MSYS_NO_PATHCONV=1 docker run --rm -v "$webroot_vol:/var/www/acme" alpine:3.24.4 \
    sh -c "mkdir -p /var/www/acme/.well-known/acme-challenge && echo $challenge > /var/www/acme/.well-known/acme-challenge/tls-check"
  out=$("${curl_http[@]}" -w '\n%{http_code}' "$http_base/.well-known/acme-challenge/tls-check" 2>&1)
  if [ "$(tail -1 <<<"$out")" = 200 ] && [ "$(head -1 <<<"$out")" = "$challenge" ]; then
    pass "http /.well-known/acme-challenge/tls-check -> 200 with the written body"
  else
    fail "acme challenge: $(tr '\n' ' ' <<<"$out")"
  fi
  MSYS_NO_PATHCONV=1 docker run --rm -v "$webroot_vol:/var/www/acme" alpine:3.24.4 \
    rm -f /var/www/acme/.well-known/acme-challenge/tls-check
fi

if [ "$failed" -ne 0 ]; then echo "TLS CHECK FAILED"; exit 1; fi
echo "TLS CHECK OK"
