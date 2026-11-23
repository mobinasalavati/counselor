#!/usr/bin/env bash
# First TLS boot for a user-supplied domain (docker-compose.yml + docker-compose.tls.yml).
# Usage: scripts/tls-init.sh [--self-signed-only]
#   1. writes a 1-day self-signed placeholder into the `tls` volume if it holds no certificate yet, so nginx
#      can start before any real certificate exists;
#   2. starts nginx (and the backend and database it depends on);
#   3. unless --self-signed-only: obtains a Let's Encrypt certificate over the HTTP-01 webroot challenge,
#      copies it into the `tls` volume, reloads nginx and starts the certbot renewal service.
# SERVER_NAME and ACME_EMAIL come from the environment or, if unset there, from the env file.
# ENV_FILE (optional) is passed to docker compose as --env-file (default: the repo's .env).
set -euo pipefail

self_signed_only=0
case "${1:-}" in
  "") ;;
  --self-signed-only) self_signed_only=1 ;;
  *) echo "usage: $0 [--self-signed-only]" >&2; exit 2 ;;
esac

cd "$(dirname "$0")/.."
env_file="${ENV_FILE:-.env}"
compose=(docker compose -f docker-compose.yml -f docker-compose.tls.yml)
if [ -n "${ENV_FILE:-}" ]; then compose+=(--env-file "$ENV_FILE"); fi

# The value of NAME from the environment, else from the env file (last assignment wins, CR stripped).
env_value() {
  local name="$1"
  if [ -n "${!name:-}" ]; then printf '%s' "${!name}"; return; fi
  [ -f "$env_file" ] || return 0
  sed -n "s/^$name=//p" "$env_file" | tail -n 1 | tr -d '\r"'"'"
}

SERVER_NAME=$(env_value SERVER_NAME)
ACME_EMAIL=$(env_value ACME_EMAIL)
if [ -z "$SERVER_NAME" ]; then echo "SERVER_NAME is not set (environment or $env_file)" >&2; exit 1; fi
if [ "$self_signed_only" -eq 0 ] && [ -z "$ACME_EMAIL" ]; then
  echo "ACME_EMAIL is not set (environment or $env_file); it is required for Let's Encrypt" >&2; exit 1
fi
export SERVER_NAME

project=$("${compose[@]}" config --no-interpolate | awk '/^name:/ {print $2; exit}')
tls_vol="${project}_tls"

echo "==> creating the stack's containers and volumes (project $project)"
"${compose[@]}" up --no-start nginx

echo "==> placeholder certificate for $SERVER_NAME (only if the tls volume holds none)"
# MSYS_NO_PATHCONV keeps Git Bash on Windows from rewriting the container paths.
MSYS_NO_PATHCONV=1 docker run --rm -e SERVER_NAME -v "$tls_vol:/tls" alpine:3.24.4 sh -euc '
  if [ -s /tls/fullchain.pem ] && [ -s /tls/privkey.pem ]; then
    echo "the tls volume already holds a certificate; keeping it"
    exit 0
  fi
  apk add --no-cache --quiet openssl
  umask 077
  openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj "/CN=$SERVER_NAME" \
    -addext "subjectAltName=DNS:$SERVER_NAME" \
    -keyout /tls/privkey.pem -out /tls/fullchain.pem 2>/dev/null
  # Owned by root: the nginx master runs as root without CAP_DAC_OVERRIDE and reads the key through the owner bits.
  chown 0:0 /tls/privkey.pem /tls/fullchain.pem
  chmod 0600 /tls/privkey.pem
  chmod 0644 /tls/fullchain.pem
  echo "wrote a 1-day self-signed placeholder for $SERVER_NAME"
'

echo "==> starting nginx"
"${compose[@]}" up -d --wait nginx

if [ "$self_signed_only" -eq 1 ]; then
  echo "==> --self-signed-only: nginx serves the placeholder certificate; certbot was not started"
  exit 0
fi

echo "==> requesting a Let's Encrypt certificate for $SERVER_NAME"
echo "    Running this step means you accept the Let's Encrypt Subscriber Agreement:"
echo "    https://letsencrypt.org/repository/"
# The service's entrypoint is the renewal loop: run certbot itself for the first issuance.
"${compose[@]}" --profile letsencrypt run --rm --entrypoint certbot certbot certonly \
  --webroot -w /var/www/acme -d "$SERVER_NAME" --cert-name konkoor \
  --email "$ACME_EMAIL" --agree-tos --no-eff-email --non-interactive \
  --deploy-hook 'cp -L "$RENEWED_LINEAGE"/fullchain.pem "$RENEWED_LINEAGE"/privkey.pem /tls/'

echo "==> reloading nginx with the new certificate"
"${compose[@]}" exec -T nginx nginx -t
"${compose[@]}" exec -T nginx nginx -s reload

echo "==> starting the certbot renewal service"
"${compose[@]}" --profile letsencrypt up -d
echo "Done. Make sure COMPOSE_PROFILES in the deploy host's .env contains letsencrypt (e.g. COMPOSE_PROFILES=backup,letsencrypt;"
echo "keep backup in it) so later 'docker compose up -d' keeps certbot running."
