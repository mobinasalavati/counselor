# Sourced by the backup scripts. One JSON object per line on stdout; secrets are redacted from every value.

# json_str VALUE -> VALUE as a JSON string (quotes included), with secrets and URL credentials redacted.
json_str() {
  local s="$1" secret
  for secret in "${RESTIC_PASSWORD:-}" "${PGPASSWORD:-}" "${AWS_SECRET_ACCESS_KEY:-}" "${B2_ACCOUNT_KEY:-}"; do
    if [ -n "$secret" ]; then s="${s//"$secret"/***}"; fi
  done
  # user:password@ in a repository URL (rest:, sftp:, s3 with an embedded key); then JSON escaping:
  # backslash, quote, tab, other control characters dropped, newlines joined as \n.
  printf '"%s"' "$(printf '%s' "$s" \
    | sed -E 's#(://)[^/@[:space:]]+@#\1***@#g; s/\\/\\\\/g; s/"/\\"/g; s/\t/\\t/g' \
    | tr -d '\000-\010\013\014\015\016-\037' \
    | sed ':a;N;$!ba;s/\n/\\n/g')"
}

# log LEVEL MSG [key value]... -> {"time":...,"level":...,"msg":...,"key":"value",...}
# A value of the form @raw:<json> is emitted as-is (numbers).
log() {
  local level="$1" msg="$2" line k v
  shift 2
  line="{\"time\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\",\"level\":\"$level\",\"msg\":$(json_str "$msg")"
  while [ $# -ge 2 ]; do
    k="$1" v="$2"
    shift 2
    case "$v" in
      @raw:*) line="$line,\"$k\":${v#@raw:}" ;;
      *) line="$line,\"$k\":$(json_str "$v")" ;;
    esac
  done
  printf '%s}\n' "$line"
}

# last_lines FILE -> the last 5 lines of FILE joined by " | ", keeping the last 600 characters (the final error;
# restic's retry messages come first) for error fields
last_lines() {
  local s
  s=$(tail -n 5 "$1" 2>/dev/null | tr '\n' '|' | sed 's/|$//; s/|/ | /g')
  [ "${#s}" -le 600 ] || s="...${s: -600}"
  printf '%s' "$s"
}
