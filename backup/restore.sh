#!/usr/bin/env bash
# restore.sh check [SNAPSHOT|latest]
#   Restores the dump into the scratch database konkoor_restore_check, compares it with the live database
#   (goose version equal, at least one table restored), prints the row counts and drops the scratch database.
# restore.sh restore --target-db NAME [--replace-live] [SNAPSHOT|latest]
#   Restores the dump into NAME (created if missing). NAME equal to $PGDATABASE is refused unless
#   --replace-live (then the whole public schema is dropped and rebuilt from the dump, including objects a
#   newer migration added; stop the backend before doing this).
# Both run in a single transaction and exit non-zero with one JSON ERROR line on any failure.
set -uo pipefail
# shellcheck source=log.sh
. /usr/local/bin/log.sh

CHECK_DB=konkoor_restore_check
TABLES=(counselors students study_plans daily_reports)
err=$(mktemp)
trap 'rm -f "$err"' EXIT

fail() { # fail ERROR_CLASS MESSAGE_OR_EMPTY
  local detail="$2"
  [ -n "$detail" ] || detail=$(last_lines "$err")
  log ERROR "$cmd failed" error_class "$1" error "$detail"
  exit 1
}

valid_name() { [[ "$1" =~ ^[A-Za-z_][A-Za-z0-9_]{0,62}$ ]]; }
valid_snap() { [[ "$1" =~ ^(latest|[0-9a-f]{8,64})$ ]]; }

# psql against the live database's server; the scratch/target database name is always validated first.
sql() { psql -X -v ON_ERROR_STOP=1 -qAt "$@"; }

db_exists() { [ "$(sql -d "$PGDATABASE" -c "SELECT 1 FROM pg_database WHERE datname = '$1'" 2>>"$err")" = 1 ]; }

snapshot_args() { # snapshot_args SNAPSHOT -> restic dump arguments
  if [ "$1" = latest ]; then echo "--tag nightly latest"; else echo "$1"; fi
}

restore_into() { # restore_into DB SNAPSHOT
  local db="$1" snap="$2"
  # shellcheck disable=SC2046 # snapshot_args is two words for latest
  restic dump --quiet $(snapshot_args "$snap") konkoor.dump 2>>"$err" \
    | pg_restore --no-owner --exit-on-error --single-transaction -d "$db" 2>>"$err"
}

# replace_live DB SNAPSHOT: empties the public schema and restores the snapshot into it, in one transaction.
# Dropping the whole schema (not pg_restore --clean, which drops only the objects in the archive) also removes
# tables and indexes created by a newer migration, so going back across a migration leaves no object that the
# next forward deploy would try to create again, and a newer table with a foreign key to a restored one cannot
# block the drop. The schema is recreated as PostgreSQL ships it (owner pg_database_owner, USAGE for PUBLIC);
# the extension btree_gist (dropped with the schema) is recreated by the archive's own CREATE EXTENSION entry.
# COMMIT is sent only when restic and pg_restore both succeeded: if either fails, psql reaches the end of its
# input inside the open transaction and the server rolls everything back (nothing changes).
replace_live() {
  local db="$1" snap="$2"
  {
    printf '%s\n' 'SET client_min_messages = warning;' 'BEGIN;' 'DROP SCHEMA public CASCADE;' \
      'CREATE SCHEMA public AUTHORIZATION pg_database_owner;' 'GRANT USAGE ON SCHEMA public TO PUBLIC;' \
      "COMMENT ON SCHEMA public IS 'standard public schema';"
    # shellcheck disable=SC2046 # snapshot_args is two words for latest
    restic dump --quiet $(snapshot_args "$snap") konkoor.dump 2>>"$err" \
      | pg_restore --no-owner -f - 2>>"$err" \
      && printf '%s\n' 'COMMIT;'
  } | psql -X -q -v ON_ERROR_STOP=1 -d "$db" >/dev/null 2>>"$err"
}

cmd="${1:-}"
shift || true
case "$cmd" in
  check)
    snap="${1:-latest}"
    valid_snap "$snap" || fail usage "invalid snapshot: $snap"
    if db_exists "$CHECK_DB"; then sql -d "$PGDATABASE" -c "DROP DATABASE $CHECK_DB" 2>>"$err" || fail scratch_db ""; fi
    sql -d "$PGDATABASE" -c "CREATE DATABASE $CHECK_DB" 2>>"$err" || fail scratch_db ""
    trap 'sql -d "$PGDATABASE" -c "DROP DATABASE IF EXISTS $CHECK_DB" >/dev/null 2>&1; rm -f "$err"' EXIT
    restore_into "$CHECK_DB" "$snap" || fail restore_failed ""

    restored_tables=$(sql -d "$CHECK_DB" -c "SELECT count(*) FROM pg_tables WHERE schemaname = 'public'" 2>>"$err") \
      || fail compare_failed ""
    [ "${restored_tables:-0}" -ge 1 ] || fail empty_restore "no table restored"
    v_live=$(sql -d "$PGDATABASE" -c "SELECT max(version_id) FROM goose_db_version" 2>>"$err") || fail compare_failed ""
    v_rest=$(sql -d "$CHECK_DB" -c "SELECT max(version_id) FROM goose_db_version" 2>>"$err") || fail compare_failed ""
    [ "$v_live" = "$v_rest" ] || fail version_mismatch "goose version live=$v_live restored=$v_rest"

    counts=()
    for t in "${TABLES[@]}"; do
      live=$(sql -d "$PGDATABASE" -c "SELECT count(*) FROM $t" 2>>"$err") || fail compare_failed ""
      rest=$(sql -d "$CHECK_DB" -c "SELECT count(*) FROM $t" 2>>"$err") || fail compare_failed ""
      counts+=("${t}_live" "@raw:$live" "${t}_restored" "@raw:$rest")
    done
    log INFO "restore-check ok" snapshot "$snap" tables "@raw:$restored_tables" goose_version "@raw:$v_rest" "${counts[@]}"
    ;;

  restore)
    target="" replace_live=false snap=latest
    while [ $# -gt 0 ]; do
      case "$1" in
        --target-db) [ $# -ge 2 ] || fail usage "--target-db needs a name"; target="$2"; shift 2 ;;
        --replace-live) replace_live=true; shift ;;
        -*) fail usage "unknown option $1" ;;
        *) snap="$1"; shift ;;
      esac
    done
    valid_name "$target" || fail usage "--target-db NAME is required (letters, digits, underscore)"
    valid_snap "$snap" || fail usage "invalid snapshot: $snap"
    if [ "$target" = "$PGDATABASE" ]; then
      [ "$replace_live" = true ] || fail refused "target is the live database $PGDATABASE; add --replace-live (stop the backend first)"
      replace_live "$target" "$snap" || fail restore_failed ""
    else
      if ! db_exists "$target"; then
        sql -d "$PGDATABASE" -c "CREATE DATABASE $target" 2>>"$err" || fail target_db ""
      fi
      restore_into "$target" "$snap" || fail restore_failed ""
    fi
    log INFO "restore ok" snapshot "$snap" target_db "$target"
    ;;

  *)
    echo "usage: restore.sh check [SNAPSHOT|latest] | restore --target-db NAME [--replace-live] [SNAPSHOT|latest]" >&2
    exit 2
    ;;
esac
