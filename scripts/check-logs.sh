#!/usr/bin/env bash
# Structured-log audit of the running prod-like stack. Usage:
#   scripts/check-logs.sh [docker compose args...] [--secret-file FILE]
#   scripts/check-logs.sh --dir DIR [--secret-file FILE]     audit saved logs (backend.log backend.err nginx.out nginx.all backup.log)
#   scripts/check-logs.sh --self-test                        prove that every check can fail (synthetic bad logs)
# --secret-file is the file written by `scripts/e2e-run.sh --secret-file` (access token on line 1, PIN on line 2).
# ENV_FILE (optional) is passed to docker compose as --env-file. See scripts/e2e-run.sh for Git Bash notes.
# jq runs on the host when it is installed, otherwise inside a throwaway container (pinned alpine image).
#
# What is checked (every check prints PASS or FAIL[tag]; the exit status is non-zero if any failed):
#   backend      stdout (the slog JSON stream): every line is a JSON object with time, level and msg
#                (backend-json, backend-fields); every "request" line has request_id, method, route, status and
#                duration_ms (backend-fields); the log is not empty (backend-empty); it holds at least one
#                "request" line (backend-norequest) and one for the route template /s/:access_token/verify-pin
#                that the e2e run produces (backend-noverify), so the field check can never pass vacuously.
#                stderr (Go panics, stdlib log, http.Server errors): normally empty; any line must be a
#                structured JSON object too (backend-stderr)
#   nginx        stdout holds the access log: every line that starts with { or carries "remote_addr" is a JSON
#                object with time, remote_addr, method, uri, status and request_id (nginx-json, nginx-fields),
#                none has a uri starting /s/ (nginx-uri), and there is at least one (nginx-empty). The other
#                stdout lines are the image's entrypoint messages; stderr (the error log) is only searched
#   all logs     (backend stdout and stderr, nginx stdout and stderr, backup, if its container exists) hold no /s/ followed by
#                a 43-character token (token-path), no bare token-shaped string (token-bare), and no "pin"
#                key or pin=/pin: with a digit value (pin-field)
#   --secret-file  neither the token (secret-token) nor the PIN (secret-pin) appears in any of them. The PIN is a
#                4-digit number, so it only counts when it is not part of a longer number, a timestamp or a
#                decimal (not next to a letter, digit, '.', ':' or '-'): quoted ("1234") or after = or a space
#                is a leak, "bytes":1234 and 0.1234 are not.
# The failure messages never print a log line that could hold a secret; /s/ paths are masked.
set -uo pipefail

cd "$(dirname "$0")/.."
# shellcheck source=e2e-lib.sh
. scripts/e2e-lib.sh
split_args "$@" || exit 2

failed=0
pass() { echo "PASS: $1"; }
fail() { echo "FAIL[$1]: $2"; failed=1; }
mask() { sed -E 's#/s/[A-Za-z0-9_-]{6,}#/s/<masked>#g'; }

# jq programs, run with -R (one input line = one string). They print "tag<TAB>message" per violation.
BACKEND_JQ='. as $l
| (try fromjson catch null) as $j
| def bad($k): (($j[$k] | type) != "string") or (($j[$k] | length) == 0);
  def badnum($k): ($j[$k] | type) != "number";
  if ($j | type) != "object" then "backend-json\tnot a JSON object: " + ($l | .[0:100])
  else
    ([ (if bad("time") then "time" else empty end),
       (if bad("level") then "level" else empty end),
       (if bad("msg") then "msg" else empty end) ]) as $base
    | ( if $j.msg == "request" then
          [ (if bad("request_id") then "request_id" else empty end),
            (if bad("method") then "method" else empty end),
            (if bad("route") then "route" else empty end),
            (if badnum("status") then "status" else empty end),
            (if badnum("duration_ms") then "duration_ms" else empty end) ]
        else [] end ) as $req
    | ($base + $req) as $missing
    | if ($missing | length) > 0 then "backend-fields\tmissing or mistyped " + ($missing | join(",")) + " in: " + ($l | .[0:100]) else empty end
  end'
NGINX_JQ='. as $l
| (try fromjson catch null) as $j
| if ($l | startswith("{")) or ($l | contains("\"remote_addr\"")) then
    if ($j | type) != "object" then "nginx-json\tnot a JSON object: " + ($l | .[0:100])
    else
      ([ "time", "remote_addr", "method", "uri", "status", "request_id" ] | map(select($j[.] == null))) as $missing
      | if ($missing | length) > 0 then "nginx-fields\tmissing " + ($missing | join(","))
        elif ($j.uri | type) != "string" then "nginx-fields\turi is not a string"
        elif ($j.uri | startswith("/s/")) then "nginx-uri\tan access line has a uri starting /s/ (the student token would be logged)"
        else empty end
    end
  else empty end'

# The same structure rules for backend stderr, reported under one tag.
BACKEND_ERR_JQ=${BACKEND_JQ//backend-json/backend-stderr}
BACKEND_ERR_JQ=${BACKEND_ERR_JQ//backend-fields/backend-stderr}

# jq_checks DIR: runs the programs; prints one "tag<TAB>message" line per violation.
# With jq on the host it runs there; otherwise in one throwaway container with the directory mounted read-only.
# The self test starts one long-lived container (JQ_CTR) so that its many audits do not each install jq.
jq_checks() {
  local dir=$1
  if command -v jq >/dev/null 2>&1; then
    { [ ! -f "$dir/backend.log" ] || jq -R -r "$BACKEND_JQ" "$dir/backend.log"; } || return 4
    { [ ! -f "$dir/backend.err" ] || jq -R -r "$BACKEND_ERR_JQ" "$dir/backend.err"; } || return 4
    { [ ! -f "$dir/nginx.out" ] || jq -R -r "$NGINX_JQ" "$dir/nginx.out"; } || return 4
  elif [ -n "${JQ_CTR:-}" ]; then
    { [ ! -f "$dir/backend.log" ] || MSYS_NO_PATHCONV=1 docker exec -i "$JQ_CTR" jq -R -r "$BACKEND_JQ" <"$dir/backend.log"; } || return 4
    { [ ! -f "$dir/backend.err" ] || MSYS_NO_PATHCONV=1 docker exec -i "$JQ_CTR" jq -R -r "$BACKEND_ERR_JQ" <"$dir/backend.err"; } || return 4
    { [ ! -f "$dir/nginx.out" ] || MSYS_NO_PATHCONV=1 docker exec -i "$JQ_CTR" jq -R -r "$NGINX_JQ" <"$dir/nginx.out"; } || return 4
  else
    MSYS_NO_PATHCONV=1 docker run --rm -v "$(win_path "$dir"):/d:ro" "$E2E_IMAGE" sh -c '
      apk add --no-cache jq >/dev/null 2>&1 || exit 3
      [ ! -f /d/backend.log ] || jq -R -r "$0" /d/backend.log || exit 4
      [ ! -f /d/backend.err ] || jq -R -r "$2" /d/backend.err || exit 4
      [ ! -f /d/nginx.out ] || jq -R -r "$1" /d/nginx.out || exit 4' "$BACKEND_JQ" "$NGINX_JQ" "$BACKEND_ERR_JQ"
  fi
}

# leak_check TAG DESCRIPTION ERE FILE...: fails when the pattern matches in any existing file (names only).
leak_check() {
  local tag=$1 desc=$2 re=$3 f hits=""
  shift 3
  for f in "$@"; do
    if [ -f "$f" ] && grep -Eq -- "$re" "$f"; then hits="$hits $(basename "$f")"; fi
  done
  if [ -n "$hits" ]; then fail "$tag" "$desc, found in:$hits"; else pass "no $desc"; fi
}

# audit DIR [SECRET_FILE]: runs every check on the logs in DIR; returns 1 if any failed.
audit() {
  local dir=$1 secrets=${2:-} out rc tag n access
  failed=0
  local all=("$dir/backend.log" "$dir/backend.err" "$dir/nginx.out" "$dir/nginx.all" "$dir/backup.log")

  if [ -s "$dir/backend.log" ]; then pass "backend log is not empty"; else fail backend-empty "backend log is empty"; fi
  # Without request lines the per-request field check below would pass vacuously.
  n=0
  [ ! -f "$dir/backend.log" ] || n=$(grep -c '"msg":"request"' "$dir/backend.log" || true)
  if [ "$n" -gt 0 ]; then pass "backend log has $n request lines"; else fail backend-norequest "the backend log has no request line (the request middleware logged nothing)"; fi
  n=0
  [ ! -f "$dir/backend.log" ] || n=$(grep -c '"route":"/s/:access_token/verify-pin"' "$dir/backend.log" || true)
  if [ "$n" -gt 0 ]; then pass "backend log has the /s/:access_token/verify-pin route"; else fail backend-noverify "the backend log has no request line for the route /s/:access_token/verify-pin"; fi
  access=0
  [ ! -f "$dir/nginx.out" ] || access=$(grep -c '"remote_addr"' "$dir/nginx.out" || true)
  if [ "$access" -gt 0 ]; then pass "nginx access log has $access lines"; else fail nginx-empty "nginx access log has no lines"; fi

  out=$(jq_checks "$dir" 2>&1)
  rc=$?
  if [ "$rc" -ne 0 ]; then
    fail tool "jq stage failed with status $rc: $(mask <<<"$out" | head -n 3)"
  else
    for tag in backend-json backend-fields backend-stderr nginx-json nginx-fields nginx-uri; do
      n=$(grep -c "^$tag"$'\t' <<<"$out" || true)
      if [ "$n" -gt 0 ]; then
        fail "$tag" "$n line(s); first: $(grep "^$tag"$'\t' <<<"$out" | head -n 1 | cut -f2 | mask)"
      else
        pass "$tag: no violation"
      fi
    done
  fi

  leak_check token-path "student token after /s/" '/s/[A-Za-z0-9_-]{43}' "${all[@]}"
  leak_check token-bare "bare 43-character token" '(^|[^A-Za-z0-9_-])[A-Za-z0-9_-]{42}[AQgw]($|[^A-Za-z0-9_-])' "${all[@]}"
  leak_check pin-field "pin field with a value" '"[Pp][Ii][Nn]"[[:space:]]*:|(^|[^A-Za-z_-])[Pp][Ii][Nn][[:space:]]*[=:][[:space:]]*"?[0-9]' "${all[@]}"

  if [ -n "$secrets" ]; then
    local token pin f hits_t="" hits_p=""
    token=$(sed -n 1p "$secrets")
    pin=$(sed -n 2p "$secrets")
    if ! [[ "$token" =~ ^[A-Za-z0-9_-]{43}$ && "$pin" =~ ^[0-9]{4}$ ]]; then
      fail tool "the secret file does not hold a 43-character token on line 1 and a 4-digit PIN on line 2"
    else
      for f in "${all[@]}"; do
        [ -f "$f" ] || continue
        if grep -Fq -- "$token" "$f"; then hits_t="$hits_t $(basename "$f")"; fi
        if grep -Eq -- "(^|[^0-9A-Za-z.:-])$pin($|[^0-9A-Za-z.:-])" "$f"; then hits_p="$hits_p $(basename "$f")"; fi
      done
      if [ -n "$hits_t" ]; then fail secret-token "the student access token appears in:$hits_t"; else pass "the student access token is in no log"; fi
      if [ -n "$hits_p" ]; then fail secret-pin "the student PIN appears in:$hits_p"; else pass "the student PIN is in no log"; fi
    fi
  fi
  return "$failed"
}

# collect DIR: saves the logs of the running stack.
collect() {
  local dir=$1 id
  local compose=(docker compose "${COMPOSE_ARGS[@]}" --profile backup)
  # docker logs keeps the streams apart (`compose logs` would send the container's stderr to its own stderr):
  # the backend's stdout is the slog JSON stream, its stderr (panics, stdlib log) must be empty or structured.
  id=$(MSYS_NO_PATHCONV=1 "${compose[@]}" ps -aq backend) || return 1
  [ -n "$id" ] || { echo "no backend container (is the stack up?)" >&2; return 1; }
  docker logs "$id" >"$dir/backend.log" 2>"$dir/backend.err" || { echo "cannot read the backend logs" >&2; return 1; }
  id=$(MSYS_NO_PATHCONV=1 "${compose[@]}" ps -aq nginx) || return 1
  [ -n "$id" ] || { echo "no nginx container" >&2; return 1; }
  # docker logs keeps the streams apart: stdout is the JSON access log, stderr the nginx error log.
  docker logs "$id" >"$dir/nginx.out" 2>"$dir/nginx.err" || return 1
  cat "$dir/nginx.out" "$dir/nginx.err" >"$dir/nginx.all"
  # The backup service only exists when its profile was started; its logs are checked when there are any.
  id=$(MSYS_NO_PATHCONV=1 "${compose[@]}" ps -aq backup) || return 1
  if [ -n "$id" ]; then
    docker logs "$id" >"$dir/backup.log" 2>&1 || return 1
    echo "backup container found: its logs are included"
  else
    echo "no backup container: nothing to check there"
  fi
}

# ---- self test: every check must be able to fail ---------------------------------------------------------
write_good() { # DIR
  local d=$1
  mkdir -p "$d"
  cat >"$d/backend.log" <<'EOF'
{"time":"2026-11-23T00:06:57.948857527Z","level":"WARN","msg":"AI_API_KEY is empty: AI is disabled"}
{"time":"2026-11-23T00:06:57.949172765Z","level":"INFO","msg":"listening","addr":":8080","timezone":"Asia/Tehran"}
{"time":"2026-11-23T00:07:02.888077866Z","level":"INFO","msg":"request","request_id":"32b50eb9503bee9e","method":"POST","route":"/s/:access_token/verify-pin","status":204,"duration_ms":0.4821}
EOF
  : >"$d/backend.err"
  cat >"$d/nginx.out" <<'EOF'
/docker-entrypoint.sh: Configuration complete; ready for start up
{"time":"2026-11-23T00:07:08+00:00","remote_addr":"127.0.0.1","method":"GET","uri":"/api/v1/healthz","status":200,"bytes":4821,"request_time":0.482,"upstream_status":"200","request_id":"6f7a5c4ab6bf964b"}
EOF
  cp "$d/nginx.out" "$d/nginx.all"
  echo '2026/11/23 00:07:03 [notice] 1#1: nginx/1.30.7' >>"$d/nginx.all"
  cat >"$d/backup.log" <<'EOF'
{"time":"2026-11-23T03:00:01Z","level":"INFO","msg":"backup ok"}
crond: crond (busybox 1.37.0) started, log level 8
EOF
  printf '%s%s\n4821\n' "$(printf 'T%.0s' $(seq 42))" "A" >"$d/secrets"
}

SELF_PASS=0
# expect_clean DIR: the audit of a good fixture must pass.
expect_clean() {
  local out
  if out=$(audit "$1" "$1/secrets" 2>&1); then
    echo "SELFTEST ok: a clean log set passes ($(grep -c '^PASS' <<<"$out") checks)"
  else
    echo "SELFTEST BROKEN: a clean log set failed"
    echo "$out"
    SELF_PASS=1
  fi
}
# expect_fail LABEL TAG FILE LINE: a copy of the good fixture with LINE appended to FILE must fail with TAG.
expect_fail() {
  local label=$1 tag=$2 file=$3 line=$4 d out
  d=$(mktemp -d "$SELF_DIR/case.XXXXXX")
  write_good "$d"
  case "$file" in
    empty-backend) : >"$d/backend.log" ;;
    empty-nginx) : >"$d/nginx.out" ;;
    # only the two startup lines
    startup-only-backend) sed -n 1,2p "$d/backend.log" >"$d/backend.tmp" && mv "$d/backend.tmp" "$d/backend.log" ;;
    # the verify-pin request line replaced by LINE
    no-verify-backend) { grep -v verify-pin "$d/backend.log"; printf '%s\n' "$line"; } >"$d/backend.tmp"; mv "$d/backend.tmp" "$d/backend.log" ;;
    *) printf '%s\n' "$line" >>"$d/$file" ;;
  esac
  if out=$(audit "$d" "$d/secrets" 2>&1); then
    echo "SELFTEST BROKEN: '$label' did not fail"
    SELF_PASS=1
  elif grep -q "^FAIL\[$tag\]" <<<"$out"; then
    echo "SELFTEST ok: '$label' fails with $tag"
  else
    echo "SELFTEST BROKEN: '$label' failed, but not with $tag:"
    grep '^FAIL' <<<"$out"
    SELF_PASS=1
  fi
}

self_test() {
  SELF_DIR=$(mktemp -d)
  JQ_CTR=""
  trap 'rm -rf "$SELF_DIR"; [ -z "$JQ_CTR" ] || docker rm -f "$JQ_CTR" >/dev/null 2>&1' EXIT
  if ! command -v jq >/dev/null 2>&1; then
    JQ_CTR=$(docker run -d --rm "$E2E_IMAGE" sleep 1800) || { echo "cannot start the jq container" >&2; return 1; }
    docker exec "$JQ_CTR" apk add --no-cache jq >/dev/null 2>&1 || { echo "cannot install jq in the container" >&2; return 1; }
  fi
  local tok
  tok="$(printf 'T%.0s' $(seq 42))A"
  write_good "$SELF_DIR/good"
  expect_clean "$SELF_DIR/good"
  # structured output on stderr is allowed
  write_good "$SELF_DIR/good-stderr"
  echo '{"time":"2026-11-23T00:07:02Z","level":"ERROR","msg":"fatal","error":"listen tcp :8080: bind: address already in use"}' >"$SELF_DIR/good-stderr/backend.err"
  expect_clean "$SELF_DIR/good-stderr"
  expect_fail "a backend line that is not JSON" backend-json backend.log 'panic: runtime error: index out of range'
  expect_fail "a JSON value that is not an object" backend-json backend.log '12345'
  expect_fail "a request line without duration_ms" backend-fields backend.log '{"time":"2026-11-23T00:07:02Z","level":"INFO","msg":"request","request_id":"32b50eb9503bee9e","method":"GET","route":"/x","status":200}'
  expect_fail "a line without time" backend-fields backend.log '{"level":"INFO","msg":"listening"}'
  expect_fail "an empty backend log" backend-empty empty-backend ''
  expect_fail "a backend log with startup lines only" backend-norequest startup-only-backend ''
  expect_fail "requests but none for /s/:access_token/verify-pin" backend-noverify no-verify-backend '{"time":"2026-11-23T00:07:02Z","level":"INFO","msg":"request","request_id":"32b50eb9503bee9e","method":"GET","route":"/api/v1/healthz","status":200,"duration_ms":0.3}'
  expect_fail "a Go panic on backend stderr only" backend-stderr backend.err 'panic: runtime error: invalid memory address or nil pointer dereference'
  expect_fail "a stdlib log line on backend stderr only" backend-stderr backend.err '2026/11/23 00:07:02 http: TLS handshake error from 10.0.0.1:1234: EOF'
  expect_fail "a structured stderr line without level" backend-stderr backend.err '{"time":"2026-11-23T00:07:02Z","msg":"x"}'
  expect_fail "/s/<token> on backend stderr only (valid JSON)" token-path backend.err "{\"time\":\"2026-11-23T00:07:02Z\",\"level\":\"ERROR\",\"msg\":\"x\",\"path\":\"/s/$tok/verify-pin\"}"
  expect_fail "the secret token on backend stderr only" secret-token backend.err "{\"time\":\"2026-11-23T00:07:02Z\",\"level\":\"ERROR\",\"msg\":\"t=$tok\"}"
  expect_fail "the secret PIN on backend stderr only" secret-pin backend.err '{"time":"2026-11-23T00:07:02Z","level":"ERROR","msg":"x","code":"4821"}'
  expect_fail "a pin field on backend stderr only" pin-field backend.err '{"time":"2026-11-23T00:07:02Z","level":"ERROR","msg":"x","pin":"9137"}'
  expect_fail "/s/<token> in a backend line" token-path backend.log "{\"time\":\"2026-11-23T00:07:02Z\",\"level\":\"INFO\",\"msg\":\"x\",\"path\":\"/s/$tok/verify-pin\"}"
  expect_fail "a bare token in a backend line" token-bare backend.log "{\"time\":\"2026-11-23T00:07:02Z\",\"level\":\"INFO\",\"msg\":\"x\",\"t\":\"$tok\"}"
  expect_fail "a pin field in a backend line" pin-field backend.log '{"time":"2026-11-23T00:07:02Z","level":"INFO","msg":"x","pin":"9137"}'
  expect_fail "pin=NNNN in a backup line" pin-field backup.log 'verify failed pin=9137'
  expect_fail "a truncated nginx access line" nginx-json nginx.out '{"time":"2026-11-23T00:07:08+00:00","remote_addr":"127.0.0.1","method":"GET'
  expect_fail "an nginx access line without uri" nginx-fields nginx.out '{"time":"2026-11-23T00:07:08+00:00","remote_addr":"127.0.0.1","method":"GET","status":200,"request_id":"x"}'
  expect_fail "an nginx access line for /s/..." nginx-uri nginx.out '{"time":"2026-11-23T00:07:08+00:00","remote_addr":"127.0.0.1","method":"GET","uri":"/s/abc","status":200,"bytes":1,"request_time":0.1,"upstream_status":"200","request_id":"x"}'
  expect_fail "an empty nginx access log" nginx-empty empty-nginx ''
  expect_fail "a token in an nginx error line" token-path nginx.all "2026/11/23 00:07:03 [error] 5#5: *1 connect() failed, request: \"POST /s/$tok/verify-pin HTTP/1.1\""
  expect_fail "the secret token in a backup line" secret-token backup.log "{\"time\":\"2026-11-23T03:00:01Z\",\"level\":\"INFO\",\"msg\":\"t=$tok\"}"
  expect_fail "the secret PIN quoted in a backend line" secret-pin backend.log '{"time":"2026-11-23T00:07:02Z","level":"INFO","msg":"x","code":"4821"}'
  expect_fail "the secret PIN after = in an nginx error line" secret-pin nginx.all '2026/11/23 00:07:03 [crit] 5#5: x=4821 y'
  # tool errors: a secret file that is not token + PIN must fail instead of passing silently
  local d out
  d=$(mktemp -d "$SELF_DIR/case.XXXXXX")
  write_good "$d"
  printf 'short\nabcd\n' >"$d/secrets"
  if out=$(audit "$d" "$d/secrets" 2>&1) || ! grep -q '^FAIL\[tool\]' <<<"$out"; then
    echo "SELFTEST BROKEN: a malformed secret file did not fail with tool"
    SELF_PASS=1
  else
    echo "SELFTEST ok: a malformed secret file fails with tool"
  fi
  if [ "$SELF_PASS" -eq 0 ]; then echo "SELFTEST OK"; else echo "SELFTEST FAILED"; fi
  return "$SELF_PASS"
}

# ---- main -------------------------------------------------------------------------------------------------
if [ "$SELF_TEST" = 1 ]; then
  self_test
  exit $?
fi

if [ -n "$SECRET_FILE" ] && [ ! -s "$SECRET_FILE" ]; then
  echo "secret file $SECRET_FILE is missing or empty" >&2
  exit 2
fi

if [ -n "$LOG_DIR" ]; then
  dir=$LOG_DIR
else
  dir=$(mktemp -d)
  trap 'rm -rf "$dir"' EXIT
  collect "$dir" || { echo "LOGS FAILED: could not collect the logs" >&2; exit 1; }
fi

if audit "$dir" "$SECRET_FILE"; then
  echo "LOGS OK"
else
  echo "LOGS FAILED"
  exit 1
fi
