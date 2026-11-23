#!/usr/bin/env bash
# Installs a bring-your-own certificate into the `tls` volume of the TLS stack and reloads nginx.
# Usage: scripts/tls-install-cert.sh <fullchain.pem> <privkey.pem>
#   <fullchain.pem>: the server certificate followed by its intermediates (PEM)
#   <privkey.pem>:   the matching unencrypted private key (PEM, RSA or EC)
# The pair is validated (the key matches the certificate, the certificate has not expired) before anything is
# replaced. Do not enable the `letsencrypt` profile with your own certificate: its renewals would overwrite it.
# ENV_FILE (optional) is passed to docker compose as --env-file (default: the repo's .env).
set -euo pipefail

if [ $# -ne 2 ]; then echo "usage: $0 <fullchain.pem> <privkey.pem>" >&2; exit 2; fi
fullchain="$1"
privkey="$2"
for f in "$fullchain" "$privkey"; do
  if [ ! -r "$f" ]; then echo "cannot read $f" >&2; exit 1; fi
done

cd "$(dirname "$0")/.."
compose=(docker compose -f docker-compose.yml -f docker-compose.tls.yml)
if [ -n "${ENV_FILE:-}" ]; then compose+=(--env-file "$ENV_FILE"); fi

project=$("${compose[@]}" config --no-interpolate | awk '/^name:/ {print $2; exit}')
tls_vol="${project}_tls"
if ! docker volume inspect "$tls_vol" >/dev/null 2>&1; then
  echo "==> creating the stack's containers and volumes (project $project)"
  "${compose[@]}" up --no-start nginx
fi

echo "==> validating and installing the certificate into $tls_vol"
# The pair travels on stdin (never as a bind mount or an environment variable): key, a separator, the chain.
# MSYS_NO_PATHCONV keeps Git Bash on Windows from rewriting the container paths.
# The echo before the separator ends a key file that lacks a final newline (a blank line is harmless in PEM).
{ cat "$privkey"; echo; echo "-----KONKOOR-TLS-SPLIT-----"; cat "$fullchain"; } |
MSYS_NO_PATHCONV=1 docker run --rm -i -v "$tls_vol:/tls" alpine:3.24.4 sh -euc '
  apk add --no-cache --quiet openssl
  umask 077
  work=$(mktemp -d)
  awk -v dir="$work" "/^-----KONKOOR-TLS-SPLIT-----\$/ { part = 1; next }
    { print > (dir (part ? \"/fullchain.pem\" : \"/privkey.pem\")) }"
  openssl pkey -in "$work/privkey.pem" -noout -passin pass: 2>/dev/null ||
    { echo "the private key is not a readable unencrypted PEM key" >&2; exit 1; }
  openssl x509 -in "$work/fullchain.pem" -noout 2>/dev/null ||
    { echo "the certificate file holds no PEM certificate" >&2; exit 1; }
  # Same public key in the leaf certificate and the private key (the modulus check, for RSA and EC alike).
  cert_pub=$(openssl x509 -in "$work/fullchain.pem" -noout -pubkey | openssl pkey -pubin -outform DER | sha256sum)
  key_pub=$(openssl pkey -in "$work/privkey.pem" -pubout -outform DER | sha256sum)
  if [ "$cert_pub" != "$key_pub" ]; then echo "the private key does not match the certificate" >&2; exit 1; fi
  openssl x509 -in "$work/fullchain.pem" -noout -checkend 0 >/dev/null ||
    { echo "the certificate has expired" >&2; exit 1; }
  openssl x509 -in "$work/fullchain.pem" -noout -subject -enddate
  # Owned by root, key mode 0600: the nginx master runs as root without CAP_DAC_OVERRIDE, so it reads the key
  # through the owner bits only (a key owned by another uid with mode 0600 would be unreadable to it).
  install -o 0 -g 0 -m 0600 "$work/privkey.pem" /tls/.privkey.pem.new
  install -o 0 -g 0 -m 0644 "$work/fullchain.pem" /tls/.fullchain.pem.new
  mv -f /tls/.privkey.pem.new /tls/privkey.pem
  mv -f /tls/.fullchain.pem.new /tls/fullchain.pem
  rm -rf "$work"
  echo "installed /etc/nginx/tls/fullchain.pem and /etc/nginx/tls/privkey.pem"
'

if [ -n "$("${compose[@]}" ps -q --status running nginx 2>/dev/null)" ]; then
  echo "==> reloading nginx"
  "${compose[@]}" exec -T nginx nginx -t
  "${compose[@]}" exec -T nginx nginx -s reload
else
  echo "nginx is not running; it will use the installed certificate when it starts"
fi

# A Let's Encrypt lineage from scripts/tls-init.sh (or a running certbot) would overwrite this pair at its next
# renewal through the deploy hook. Warn only: the operator may be switching over on purpose.
le_lineage=false
le_vol="${project}_letsencrypt"
if docker volume inspect "$le_vol" >/dev/null 2>&1 &&
  MSYS_NO_PATHCONV=1 docker run --rm -v "$le_vol:/le:ro" alpine:3.24.4 test -e /le/renewal/konkoor.conf; then
  le_lineage=true
fi
certbot_running=$(docker ps -q --filter "label=com.docker.compose.project=$project" \
  --filter "label=com.docker.compose.service=certbot")
if [ "$le_lineage" = true ] || [ -n "$certbot_running" ]; then
  echo "WARNING: a Let's Encrypt certificate (lineage 'konkoor') exists or certbot is running for this stack." >&2
  echo "  Whenever certbot runs, its renewal deploy hook overwrites the certificate you just installed. To stop it:" >&2
  echo "    docker compose --profile letsencrypt rm -sf certbot" >&2
  echo "  and remove letsencrypt from COMPOSE_PROFILES in .env (keep backup in it)." >&2
fi
