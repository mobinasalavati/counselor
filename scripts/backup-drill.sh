#!/usr/bin/env bash
# Backup round-trip drill against a running stack (docker-compose.yml with the `backup` profile).
# Usage: scripts/backup-drill.sh
# ENV_FILE (optional) is passed to docker compose as --env-file (default: the repo's .env).
#
# 1. success: `backup drill` into a throwaway repository inside the container (init + backup + restore-check
#    of the live database) exits 0 and ends with a JSON "drill ok" line; the success marker is then set.
# 2. failure: the same drill with a wrong PGPASSWORD exits non-zero, prints a JSON ERROR line and leaves
#    /state/last-success unchanged.
# The drill's repository lives in the one-off container's /tmp and disappears with it. Run it in CI or
# staging: on a production host the success case would refresh the real freshness marker.
set -uo pipefail

cd "$(dirname "$0")/.."
compose=(docker compose)
if [ -n "${ENV_FILE:-}" ]; then compose+=(--env-file "$ENV_FILE"); fi
compose+=(--profile backup)
drill_env=(-e RESTIC_REPOSITORY=/tmp/drill-repo -e RESTIC_PASSWORD=drill-only)

failed=0
pass() { echo "PASS: $1"; }
fail() { echo "FAIL: $1"; failed=1; }

read_marker() { "${compose[@]}" run --rm --no-deps -T --entrypoint cat backup /state/last-success 2>/dev/null; }

echo "== drill (success case)"
out=$("${compose[@]}" run --rm -T "${drill_env[@]}" backup drill 2>&1)
rc=$?
echo "$out"
[ "$rc" -eq 0 ] && pass "drill exits 0" || fail "drill exited $rc"
last=$(grep '^{' <<<"$out" | tail -n 1)
if grep -q '"msg":"drill ok"' <<<"$last"; then pass "last JSON line is drill ok"; else fail "last JSON line is not drill ok: $last"; fi
if grep -Eq '"level":"ERROR"' <<<"$out"; then fail "success case logged an ERROR line"; else pass "no ERROR line"; fi
if grep -q 'drill-only' <<<"$out"; then fail "repository password appears in the output"; else pass "password not logged"; fi

before=$(read_marker)
now=$(date +%s)
if [[ "$before" =~ ^[0-9]+$ ]] && [ $((now - before)) -lt 600 ]; then
  pass "marker set by the successful drill ($before)"
else
  fail "marker missing or stale after the successful drill: '$before'"
fi

echo "== drill (failure case: wrong PGPASSWORD)"
# Let at least one second pass so a wrongly refreshed marker would differ from $before.
sleep 1
out=$("${compose[@]}" run --rm -T "${drill_env[@]}" -e PGPASSWORD=wrong backup drill 2>&1)
rc=$?
echo "$out"
[ "$rc" -ne 0 ] && pass "failing drill exits $rc" || fail "failing drill exited 0"
if grep '^{' <<<"$out" | grep -q '"level":"ERROR"'; then pass "JSON ERROR line logged"; else fail "no JSON ERROR line"; fi
if grep -q '"msg":"drill ok"' <<<"$out"; then fail "failing drill printed drill ok"; else pass "no drill ok"; fi
if grep -q 'drill-only' <<<"$out"; then fail "repository password appears in the output"; else pass "password not logged"; fi
after=$(read_marker)
[ "$after" = "$before" ] && pass "marker unchanged ($after)" || fail "marker changed: '$before' -> '$after'"

if [ "$failed" -ne 0 ]; then echo "backup drill FAILED"; exit 1; fi
echo "backup drill passed"
