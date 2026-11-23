# Sourced by scripts/e2e-run.sh and scripts/check-logs.sh (not run on its own).

# Pinned image for the throwaway tool containers (bash, curl, jq are installed into it with apk).
E2E_IMAGE="${E2E_IMAGE:-alpine:3.24.4}"

# win_path PATH -> the form `docker run -v` wants: C:/... under Git Bash on Windows, unchanged elsewhere.
win_path() {
  if command -v cygpath >/dev/null 2>&1; then cygpath -m "$1"; else printf '%s' "$1"; fi
}

# split_args "$@": sets COMPOSE_ARGS to the arguments for `docker compose` (an existing absolute POSIX path such
# as /c/Users/x/prod.env is converted to a Windows path under Git Bash, because the docker calls of these scripts
# run with MSYS_NO_PATHCONV=1), SECRET_FILE to the value of --secret-file, SELF_TEST=1 for --self-test and
# LOG_DIR to the value of --dir. ENV_FILE (like scripts/backup-drill.sh) adds --env-file.
split_args() {
  COMPOSE_ARGS=()
  SECRET_FILE=""
  SELF_TEST=0
  LOG_DIR=""
  if [ -n "${ENV_FILE:-}" ]; then set -- --env-file "$ENV_FILE" "$@"; fi
  while [ $# -gt 0 ]; do
    case "$1" in
      --secret-file) [ $# -ge 2 ] || { echo "--secret-file needs a file" >&2; return 2; }; SECRET_FILE=$2; shift 2 ;;
      --dir) [ $# -ge 2 ] || { echo "--dir needs a directory" >&2; return 2; }; LOG_DIR=$2; shift 2 ;;
      --self-test) SELF_TEST=1; shift ;;
      *)
        if [[ "$1" == /* && -e "$1" ]]; then COMPOSE_ARGS+=("$(win_path "$1")"); else COMPOSE_ARGS+=("$1"); fi
        shift
        ;;
    esac
  done
}
