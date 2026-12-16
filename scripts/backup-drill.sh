#!/usr/bin/env bash
# Backup round-trip drill against a running stack (docker-compose.yml with the `backup` profile).
# Usage: scripts/backup-drill.sh
# ENV_FILE (optional) is passed to docker compose as --env-file (default: the repo's .env).
#
# 1. success: `backup drill` into a throwaway repository inside the container (init + backup + restore-check
#    of the live database) exits 0 and ends with a JSON "drill ok" line; the drill's own marker
#    /state/drill-last-success is then set.
# 2. failure: the same drill with a wrong PGPASSWORD exits non-zero, prints a JSON ERROR line and leaves the
#    drill marker unchanged.
# 3. the production freshness marker /state/last-success (read by the healthcheck) is unchanged by the whole
#    drill. If it does not exist, a sentinel is written first and removed again at the end (only while the
#    marker still holds the sentinel). On a live stack run the drill after the backup service logged `backup ok`.
# 4. log redaction: a credential that straddles the 600-character cut of an error field, or that contains '|'
#    (the separator of the joined error lines), leaves no fragment.
# The drill's repository lives in the one-off container's /tmp and disappears with it.
set -uo pipefail

cd "$(dirname "$0")/.."
compose=(docker compose)
if [ -n "${ENV_FILE:-}" ]; then compose+=(--env-file "$ENV_FILE"); fi
compose+=(--profile backup)
drill_env=(-e RESTIC_REPOSITORY=/tmp/drill-repo -e RESTIC_PASSWORD=drill-only)

failed=0
pass() { echo "PASS: $1"; }
fail() { echo "FAIL: $1"; failed=1; }

# Build the image first: on a fresh runner the first `docker compose run` builds it and prints the build
# progress on stdout, which would otherwise be captured as the content of the production marker below.
"${compose[@]}" build --quiet backup >/dev/null || { echo "cannot build the backup image"; exit 1; }

in_backup() { "${compose[@]}" run --rm --no-deps -T --entrypoint sh backup -c "$1" 2>/dev/null; }
read_file() { in_backup "cat $1"; }

# --- production marker: remember it (or plant a sentinel) so the drill can be shown not to touch it
prod_before=$(read_file /state/last-success)
planted=false
# Removes the sentinel only while the marker still holds it: a real marker written meanwhile by the running
# backup container (its start-up backup to a slow off-site repository) is never deleted.
remove_sentinel() {
  in_backup "if [ \"\$(cat /state/last-success 2>/dev/null)\" = $prod_before ]; then rm -f /state/last-success; fi"
}
if [ -z "$prod_before" ]; then
  prod_before=1000000001
  in_backup "echo $prod_before > /state/last-success" || { echo "cannot write the sentinel marker"; exit 1; }
  planted=true
  trap remove_sentinel EXIT
fi

echo "== drill (success case)"
out=$("${compose[@]}" run --rm -T "${drill_env[@]}" backup drill 2>&1)
rc=$?
echo "$out"
[ "$rc" -eq 0 ] && pass "drill exits 0" || fail "drill exited $rc"
last=$(grep '^{' <<<"$out" | tail -n 1)
if grep -q '"msg":"drill ok"' <<<"$last"; then pass "last JSON line is drill ok"; else fail "last JSON line is not drill ok: $last"; fi
if grep -Eq '"level":"ERROR"' <<<"$out"; then fail "success case logged an ERROR line"; else pass "no ERROR line"; fi
if grep -q 'drill-only' <<<"$out"; then fail "repository password appears in the output"; else pass "password not logged"; fi

before=$(read_file /state/drill-last-success)
now=$(date +%s)
if [[ "$before" =~ ^[0-9]+$ ]] && [ $((now - before)) -lt 600 ]; then
  pass "drill marker set by the successful drill ($before)"
else
  fail "drill marker missing or stale after the successful drill: '$before'"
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
after=$(read_file /state/drill-last-success)
[ "$after" = "$before" ] && pass "drill marker unchanged ($after)" || fail "drill marker changed: '$before' -> '$after'"

prod_after=$(read_file /state/last-success)
if [ "$prod_after" = "$prod_before" ]; then
  pass "production marker /state/last-success untouched by the drill ($prod_after)"
else
  fail "production marker changed by the drill: '$prod_before' -> '$prod_after'"
fi

echo "== redaction across the 600-character cut of an error field"
# Each secret is placed so that the last 600 characters of the error text start in its middle. The error
# field must contain no 5-character fragment of it.
url_pw=UrlPwAbCdEfGhIjKlMn
repo_pw=RepoPwQrStUvWxYz0123
other_pw=OthPwZyXwVuTsRqPoNm
pipe_pw='PgPw|GhJkLmNbVcXz'
# shellcheck disable=SC2016 # expanded inside the container
redact_out=$("${compose[@]}" run --rm --no-deps -T \
  -e "RESTIC_REPOSITORY=rest:https://drilluser:$url_pw@repo.invalid/r" -e "RESTIC_PASSWORD=$repo_pw" \
  -e "PGPASSWORD=$pipe_pw" -e "T_URL_PW=$url_pw" -e "T_OTHER_PW=$other_pw" \
  --entrypoint bash backup -c '
    . /usr/local/bin/log.sh
    f=$(mktemp)
    # one line PREFIX SECRET SUFFIX PADDING whose last 600 characters begin 10 characters before the
    # end of SECRET, i.e. the cut falls inside it
    straddle() {
      local pad=$((600 - 10 - ${#3}))
      printf "%s%s%s%0${pad}d\n" "$1" "$2" "$3" 0 >"$f"
      log ERROR "redaction check" case "$4" error "$(last_lines "$f")"
    }
    straddle "retry: Head rest:https://drilluser:" "$T_URL_PW" "@repo.invalid/r/config: refused " repository_url
    straddle "wrong password " "$RESTIC_PASSWORD" " " restic_password
    straddle "dial http://someone:" "$T_OTHER_PW" "@other.invalid/x " other_url
    straddle "password authentication failed: " "$PGPASSWORD" " " pg_password_with_pipe
  ' 2>&1)
echo "$redact_out" | cut -c1-160
[ "$(grep -c '"msg":"redaction check"' <<<"$redact_out")" -eq 4 ] && pass "four redaction lines" || fail "redaction lines missing"
for pw in "$url_pw" "$repo_pw" "$other_pw" "$pipe_pw"; do
  leaked=""
  for ((i = 0; i + 5 <= ${#pw}; i++)); do
    frag=${pw:i:5}
    if grep -qF "$frag" <<<"$redact_out"; then leaked="$frag"; break; fi
  done
  [ -z "$leaked" ] && pass "no fragment of ${pw:0:5}... in the log" || fail "fragment '$leaked' of ${pw:0:5}... leaked"
done

if [ "$planted" = true ]; then remove_sentinel && trap - EXIT; fi
if [ "$failed" -ne 0 ]; then echo "backup drill FAILED"; exit 1; fi
echo "backup drill passed"
