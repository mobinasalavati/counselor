#!/usr/bin/env bash
# Runs scripts/e2e-smoke.sh against the running prod-like stack: creates a throwaway counselor in the backend
# container, then runs the smoke inside a container on the stack's network, so the traffic goes through nginx
# exactly like a browser's.
# Usage: scripts/e2e-run.sh [docker compose args...] [--secret-file FILE]
#   e2e-run.sh                                  CI / Linux, the repo's .env
#   e2e-run.sh --env-file ./prod-local.env      another env file
#   ENV_FILE=./prod-local.env e2e-run.sh        the same
# Git Bash on Windows: --env-file needs a path the Windows docker.exe understands (C:\dir\x.env or an existing
# /c/dir/x.env, which is converted here); the docker calls of this script set MSYS_NO_PATHCONV=1 themselves.
#
# --secret-file FILE: the created student's access token (line 1) and PIN (line 2) are written to FILE (mode
# 600), for `scripts/check-logs.sh --secret-file FILE`. They are never printed. The caller removes FILE. Without
# the option they are not kept anywhere.
# The throwaway counselor's random password is passed on stdin and in the environment only; it is never printed.
# Every run creates one counselor (e2e-<unix time>@example.test) and archives its student; the stack keeps both.
#
# Order matters on a fresh stack: run this, then check-logs.sh, then smoke.sh (the smoke spends the login budget).
# E2E_NETWORK overrides the compose network (default konkoor-prod_edge); E2E_IMAGE the tool image.
set -euo pipefail

cd "$(dirname "$0")/.."
# shellcheck source=e2e-lib.sh
. scripts/e2e-lib.sh
split_args "$@"

network="${E2E_NETWORK:-konkoor-prod_edge}"
email="e2e-$(date +%s)@example.test"
# 36 random characters; the counselor password limit is 10-72 bytes.
password=$(head -c 48 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 36)
[ "${#password}" -eq 36 ] || { echo "could not generate a password" >&2; exit 1; }
export E2E_EMAIL="$email" E2E_PASSWORD="$password"

run_args=()
if [ -n "$SECRET_FILE" ]; then
  : >"$SECRET_FILE"
  chmod 600 "$SECRET_FILE"
  secret_dir=$(cd "$(dirname "$SECRET_FILE")" && pwd)
  run_args+=(-v "$(win_path "$secret_dir")/$(basename "$SECRET_FILE"):/out/secrets" -e E2E_SECRET_OUT=/out/secrets)
fi
scripts_dir=$(win_path "$PWD/scripts")

echo "creating counselor $email"
printf '%s\n' "$password" | MSYS_NO_PATHCONV=1 docker compose "${COMPOSE_ARGS[@]}" exec -T backend \
  /server create-counselor "$email" "E2E Counselor"

echo "running the end-to-end smoke through nginx on $network"
MSYS_NO_PATHCONV=1 docker run --rm --network "$network" \
  -v "$scripts_dir:/w:ro" \
  -e E2E_EMAIL -e E2E_PASSWORD "${run_args[@]}" \
  "$E2E_IMAGE" sh -c 'apk add --no-cache bash curl jq >/dev/null && bash /w/e2e-smoke.sh http://nginx'
