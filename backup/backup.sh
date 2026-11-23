#!/usr/bin/env bash
# One backup run: pg_dump (custom format) streamed into restic, then retention (14 daily + 3 monthly), then the
# success marker /state/last-success (epoch seconds). Any failure exits non-zero with one JSON ERROR line and
# leaves the marker untouched, so the healthcheck turns unhealthy once the last success is 26 h old.
set -uo pipefail
# shellcheck source=log.sh
. /usr/local/bin/log.sh

# The healthcheck reads /state/last-success; the drill points this elsewhere so a backup into its throwaway
# repository never counts as a production success.
MARKER="${BACKUP_MARKER:-/state/last-success}"
err=$(mktemp)
out=$(mktemp)
trap 'rm -f "$err" "$out"' EXIT

fail() { # fail ERROR_CLASS STDERR_FILE
  log ERROR "backup failed" error_class "$1" error "$(last_lines "$2")"
  exit 1
}

# restic exit codes (>= 0.17): 10 repository missing, 11 lock failed, 12 wrong password.
restic_class() { # restic_class EXIT_CODE DEFAULT_CLASS
  case "$1" in
    10) echo repository_not_found ;;
    11) echo repository_locked ;;
    12) echo wrong_repository_password ;;
    *) echo "$2" ;;
  esac
}

if [ -z "${RESTIC_REPOSITORY:-}" ] || [ -z "${RESTIC_PASSWORD:-}" ]; then
  echo "RESTIC_REPOSITORY and RESTIC_PASSWORD must be set" >"$err"
  fail config "$err"
fi

start=$(date +%s)
# restic runs pg_dump itself and fails without saving a snapshot when pg_dump exits non-zero (also mid-stream).
# A fixed --host: the container's hostname changes on every recreate, and restic's retention groups by host.
restic backup --json --quiet --host konkoor --stdin-from-command --stdin-filename konkoor.dump --tag nightly \
  -- pg_dump -Fc --no-owner >"$out" 2>"$err"
rc=$?
if [ "$rc" -ne 0 ]; then
  if grep -q 'command failed' "$err"; then fail dump_failed "$err"; fi
  fail "$(restic_class "$rc" backup_failed)" "$err"
fi
snapshot=$(grep -o '"snapshot_id":"[0-9a-f]*"' "$out" | tail -n 1 | cut -d'"' -f4)
if [ -z "$snapshot" ]; then
  echo "restic reported success but no snapshot id" >"$err"
  fail backup_failed "$err"
fi
bytes=$(grep -o '"total_bytes_processed":[0-9]*' "$out" | tail -n 1 | cut -d: -f2)

restic forget --quiet --host konkoor --tag nightly --keep-daily 14 --keep-monthly 3 --prune >"$out" 2>"$err"
rc=$?
if [ "$rc" -ne 0 ]; then fail "$(restic_class "$rc" forget_failed)" "$err"; fi

now=$(date +%s)
printf '%s\n' "$now" >"$MARKER.tmp" && mv -f "$MARKER.tmp" "$MARKER" || {
  echo "cannot write $MARKER" >"$err"
  fail marker_write_failed "$err"
}
log INFO "backup ok" snapshot "$snapshot" bytes "@raw:${bytes:-0}" duration_s "@raw:$((now - start))"
