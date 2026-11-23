#!/usr/bin/env bash
# Commands:
#   cron                          (default) one backup at start if BACKUP_ON_START=true, then crond (03:00 daily)
#   backup                        one backup run
#   init                          initialise the repository (no-op if it already exists)
#   snapshots                     list the snapshots
#   restore-check [SNAP|latest]   restore into a scratch database, compare with the live one, drop it
#   restore --target-db NAME [--replace-live] [SNAP|latest]
#   drill                         init (if needed) + backup + restore-check latest, ending "drill ok"; its backup
#                                 writes /state/drill-last-success, never the healthcheck's /state/last-success
set -uo pipefail
# shellcheck source=log.sh
. /usr/local/bin/log.sh

init_repo() {
  local err rc
  err=$(mktemp)
  restic cat config >/dev/null 2>"$err"
  rc=$?
  if [ "$rc" -eq 0 ]; then
    log INFO "repository already initialised"
  elif [ "$rc" -eq 10 ]; then
    if restic init --quiet >/dev/null 2>"$err"; then
      log INFO "repository initialised"
    else
      log ERROR "init failed" error_class init_failed error "$(last_lines "$err")"
      rm -f "$err"
      return 1
    fi
  else
    local class=repository_unavailable
    [ "$rc" -eq 12 ] && class=wrong_repository_password
    log ERROR "init failed" error_class "$class" error "$(last_lines "$err")"
    rm -f "$err"
    return 1
  fi
  rm -f "$err"
}

cmd="${1:-cron}"
[ $# -gt 0 ] && shift
case "$cmd" in
  cron)
    date +%s >/tmp/started-at
    if [ "${BACKUP_ON_START:-true}" = true ]; then
      /usr/local/bin/backup.sh || true # a failure is logged; the healthcheck reports it
    fi
    exec crond -f -l 8
    ;;
  backup) exec /usr/local/bin/backup.sh ;;
  init) init_repo ;;
  snapshots) exec restic snapshots "$@" ;;
  restore-check) exec /usr/local/bin/restore.sh check "$@" ;;
  restore) exec /usr/local/bin/restore.sh restore "$@" ;;
  drill)
    init_repo || exit 1
    # own marker: a drill (usually into a throwaway repository) must not refresh the production freshness marker
    BACKUP_MARKER=/state/drill-last-success /usr/local/bin/backup.sh || exit 1
    /usr/local/bin/restore.sh check latest || exit 1
    log INFO "drill ok"
    ;;
  *)
    echo "unknown command: $cmd (cron|backup|init|snapshots|restore-check|restore|drill)" >&2
    exit 2
    ;;
esac
