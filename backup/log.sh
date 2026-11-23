# Sourced by the backup scripts. One JSON object per line on stdout; secrets are redacted from every value.

# redact TEXT -> TEXT with the secret values and any user:password@ of a URL replaced by ***.
# Must run on the full text, before any truncation: a cut inside a secret would leave a fragment that no longer
# matches.
redact() {
  local s="$1" secret repo_cred=""
  # the credentials embedded in the repository URL itself (rest:https://user:pass@host/...), matched verbatim,
  # so a password containing '/' or '@' is still caught
  case "${RESTIC_REPOSITORY:-}" in
    *://*@*) repo_cred="${RESTIC_REPOSITORY#*://}"; repo_cred="${repo_cred%@*}" ;;
  esac
  for secret in "$repo_cred" "${RESTIC_PASSWORD:-}" "${PGPASSWORD:-}" "${AWS_SECRET_ACCESS_KEY:-}" "${B2_ACCOUNT_KEY:-}"; do
    if [ -n "$secret" ]; then s="${s//"$secret"/***}"; fi
  done
  # user:password@ in any other URL (rest:, s3 with an embedded key)
  printf '%s' "$s" | sed -E 's#(://)[^/@[:space:]]+@#\1***@#g'
}

# json_str VALUE -> VALUE as a JSON string (quotes included), redacted, then JSON-escaped: backslash, quote, tab,
# other control characters dropped, newlines joined as \n.
json_str() {
  printf '"%s"' "$(redact "$1" \
    | sed -E 's/\\/\\\\/g; s/"/\\"/g; s/\t/\\t/g' \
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

# last_lines FILE -> the last 5 lines of FILE, redacted, joined by " | ", then cut to the last 600 characters
# (the final error; restic's retry messages come first) for error fields. Redaction runs on the raw lines,
# before the join, so a secret that itself contains '|' is still matched verbatim.
last_lines() {
  local s
  s=$(redact "$(tail -n 5 "$1" 2>/dev/null)")
  s="${s//$'\n'/ | }"
  [ "${#s}" -le 600 ] || s="...${s: -600}"
  printf '%s' "$s"
}
