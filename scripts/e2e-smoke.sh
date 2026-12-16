#!/usr/bin/env bash
# End-to-end launch smoke: one counselor and one student walk through the whole product behind nginx.
# Usage: E2E_EMAIL=... E2E_PASSWORD=... scripts/e2e-smoke.sh <base_url>      (normally started by e2e-run.sh)
#
# The counselor account must exist (e2e-run.sh creates a throwaway one). Needs bash, curl and jq; the base URL
# is the nginx entrypoint of the prod-like stack, which runs with SESSION_COOKIE_SECURE=false: with Secure
# cookies curl would not send them back over plain http.
# Optional E2E_SECRET_OUT=<file>: the student's access token (line 1) and PIN (line 2) are written there right
# after the student is created, so that scripts/check-logs.sh --secret-file can prove they never reached a log.
# Nothing secret is ever printed: not the token, not the PIN, not a password, and failures print only the
# status code and the error envelope.
set -euo pipefail

base="${1:?usage: e2e-smoke.sh <base_url>}"
base="${base%/}"
: "${E2E_EMAIL:?E2E_EMAIL is required}"
: "${E2E_PASSWORD:?E2E_PASSWORD is required}"
export E2E_EMAIL E2E_PASSWORD

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cs_jar="$tmp/counselor.jar"
st_jar="$tmp/student.jar"
body="$tmp/body"
hdr="$tmp/headers"
code=""
token=""

die() {
  echo "E2E FAILED: $*" >&2
  exit 1
}

# call <jar> <METHOD> <path> [json]: sends the request (always with Origin, as a browser would), leaves the
# status in $code, the body in $body and the response headers in $hdr. The path may contain the student
# token, so every message names the route with the token masked.
call() {
  local jar=$1 method=$2 path=$3 data=${4-}
  local args=(-sS --max-time 130 -X "$method" -b "$jar" -c "$jar" -H "Origin: $base" -D "$hdr" -o "$body" -w '%{http_code}')
  if [ -n "$data" ]; then
    args+=(-H 'Content-Type: application/json' --data-binary "$data")
  fi
  shown=$path
  if [ -n "$token" ]; then shown=${path//"$token"/<token>}; fi
  code=$(curl "${args[@]}" "$base$path") || die "curl failed: $method $shown"
}

# want <status> <label>: the last call answered that status.
want() {
  [ "$code" = "$1" ] && return 0
  local err
  err=$(jq -c '.error // empty' "$body" 2>/dev/null || true)
  die "$2: $method_shown expected HTTP $1, got $code ${err:+(error: $err)}"
}

# check <label> <jq filter> [jq args]: the last JSON body satisfies the filter (jq -e).
check() {
  local label=$1 filter=$2
  shift 2
  jq -e "$@" "$filter" "$body" >/dev/null 2>&1 || die "$label: response does not match: $filter"
}

# Short helper for the common "call, expect status" pair; the label names the step in failures.
step() {
  local label=$1 jar=$2 method=$3 path=$4 status=$5 data=${6-}
  call "$jar" "$method" "$path" "$data"
  method_shown="$method $shown"
  want "$status" "$label"
}

method_shown=""

echo "1) counselor login and /auth/me"
login=$(jq -nc '{email: $ENV.E2E_EMAIL, password: $ENV.E2E_PASSWORD}')
step "login" "$cs_jar" POST /api/v1/auth/login 200 "$login"
check "login" '.email == $ENV.E2E_EMAIL'
grep -iq '^set-cookie: cs_session=.*HttpOnly' "$hdr" || die "login: the cs_session cookie is not HttpOnly"
step "auth/me" "$cs_jar" GET /api/v1/auth/me 200
check "auth/me" '.email == $ENV.E2E_EMAIL and .ai_enabled == false'

echo "2) create a student and two subjects"
step "create student" "$cs_jar" POST /api/v1/students 201 '{"name":"E2E Student","track":"riazi","grade":"12"}'
sid=$(jq -r '.student.id' "$body")
token=$(jq -r '.access_token' "$body")
pin=$(jq -r '.pin' "$body")
[[ "$sid" =~ ^[0-9]+$ ]] || die "create student: no student id"
[[ "$token" =~ ^[A-Za-z0-9_-]{43}$ ]] || die "create student: the access token is not 43 base64url characters"
[[ "$pin" =~ ^[0-9]{4}$ ]] || die "create student: the PIN is not 4 digits"
export E2E_TOKEN="$token" E2E_PIN="$pin"
if [ -n "${E2E_SECRET_OUT:-}" ]; then
  # Written in place (the caller mounted this file): token on line 1, PIN on line 2.
  printf '%s\n%s\n' "$token" "$pin" >"$E2E_SECRET_OUT"
fi
step "create subjects" "$cs_jar" POST "/api/v1/students/$sid/subjects" 201 \
  '[{"name":"E2E Math","baseline_level":"medium"},{"name":"E2E Physics","baseline_level":"weak"}]'
math=$(jq -r '.subjects[] | select(.name == "E2E Math") | .id' "$body")
phys=$(jq -r '.subjects[] | select(.name == "E2E Physics") | .id' "$body")
[[ "$math" =~ ^[0-9]+$ && "$phys" =~ ^[0-9]+$ ]] || die "create subjects: subject ids missing"

echo "3) a one-week plan with a test task and a study task, approved"
step "dashboard" "$cs_jar" GET /api/v1/dashboard 200
today=$(jq -r '.today' "$body")
[[ "$today" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]] || die "dashboard: no valid .today"
end=$(jq -rn --arg d "$today" '($d + "T00:00:00Z") | fromdateiso8601 + 6 * 86400 | todateiso8601 | .[0:10]')
plan_body=$(jq -nc --arg s "$today" --arg e "$end" '{start_date: $s, end_date: $e}')
step "create plan" "$cs_jar" POST "/api/v1/students/$sid/plans" 201 "$plan_body"
pid=$(jq -r '.id' "$body")
[[ "$pid" =~ ^[0-9]+$ ]] || die "create plan: no plan id"
check "create plan" '.status == "draft"'
tasks_body=$(jq -nc --argjson m "$math" --argjson p "$phys" '[
  {subject_id: $m, title: "E2E practice test", task_type: "test", target_value: 30, unit: "question"},
  {subject_id: $p, title: "E2E reading", task_type: "study", target_value: 20, unit: "page"}]')
step "create tasks" "$cs_jar" POST "/api/v1/plans/$pid/tasks" 201 "$tasks_body"
test_task=$(jq -r '.tasks[] | select(.task_type == "test") | .id' "$body")
study_task=$(jq -r '.tasks[] | select(.task_type == "study") | .id' "$body")
[[ "$test_task" =~ ^[0-9]+$ && "$study_task" =~ ^[0-9]+$ ]] || die "create tasks: task ids missing"
step "approve plan" "$cs_jar" POST "/api/v1/plans/$pid/approve" 200
check "approve plan" '.status == "active"'

echo "4) the student opens the link, enters the PIN and files today's report"
# The access link serves the SPA shell (HTML), not JSON.
code=$(curl -sS --max-time 30 -b "$st_jar" -c "$st_jar" -o "$body" -w '%{http_code}' "$base/s/$token") || die "curl failed: GET /s/<token>"
[ "$code" = 200 ] || die "GET /s/<token> expected HTTP 200, got $code"
grep -q 'dir="rtl"' "$body" || die "GET /s/<token> did not serve the RTL shell"
verify=$(jq -nc '{pin: $ENV.E2E_PIN}')
# The backend answers 204 No Content and sets the st_session cookie.
step "verify-pin" "$st_jar" POST "/s/$token/verify-pin" 204 "$verify"
grep -iq '^set-cookie: st_session=.*HttpOnly' "$hdr" || die "verify-pin: the st_session cookie is not HttpOnly"
step "student plan" "$st_jar" GET /api/v1/s/me/plan 200
check "student plan" '.plan.id == ($pid | tonumber) and (.tasks | length) == 2 and .today == $today' --arg pid "$pid" --arg today "$today"
report=$(jq -nc --argjson t "$test_task" --argjson s "$study_task" \
  '{note: "e2e", entries: [{task_id: $t, correct: 12, wrong: 6, blank: 2, minutes: 30}, {task_id: $s, amount: 7.5, minutes: 45}]}')
step "put report" "$st_jar" PUT "/api/v1/s/me/reports/$today" 200 "$report"
check "put report" '.report_date == $today and (.entries | length) == 2' --arg today "$today"
step "student reports" "$st_jar" GET /api/v1/s/me/reports 200
check "student reports" 'any(.reports[]; .report_date == $today)' --arg today "$today"

echo "5) the counselor sees the report, the dashboard card and a token-free copy message"
step "plan reports" "$cs_jar" GET "/api/v1/plans/$pid/reports" 200
check "plan reports" 'any(.reports[]; .report_date == $today)' --arg today "$today"
step "dashboard" "$cs_jar" GET /api/v1/dashboard 200
check "dashboard" 'any(.students[]; .student_id == ($sid | tonumber) and .active_plan.plan_id == ($pid | tonumber))' \
  --arg sid "$sid" --arg pid "$pid"
step "copy message" "$cs_jar" GET "/api/v1/plans/$pid/copy-message" 200
check "copy message" '.source == "template" and (.message | length) > 0'
check "copy message must not carry the access token" '.message | contains($ENV.E2E_TOKEN) | not'

echo "6) complete the plan, read its analysis, draft the next plan, AI is off"
step "complete plan" "$cs_jar" POST "/api/v1/plans/$pid/complete" 200
check "complete plan" '.plan.status == "completed" and .analysis.ai_status == "skipped"'
step "analysis" "$cs_jar" GET "/api/v1/plans/$pid/analysis" 200
check "analysis" '([.subjects[].subject_id] | sort) == ([$m, $p] | sort)' --argjson m "$math" --argjson p "$phys"
step "generate next" "$cs_jar" POST "/api/v1/plans/$pid/generate-next" 201
check "generate next" '.ai_status == "skipped" and .status == "draft" and .already_existed == false'
step "generate next again" "$cs_jar" POST "/api/v1/plans/$pid/generate-next" 200
check "generate next again" '.already_existed == true'
step "regenerate notes" "$cs_jar" POST "/api/v1/plans/$pid/analysis/regenerate-notes" 503
check "regenerate notes" '.error.code == "ai_not_configured"'

echo "7) logout of both sessions, then clean up"
step "student logout" "$st_jar" POST /s/logout 204
step "student plan after logout" "$st_jar" GET /api/v1/s/me/plan 401
# Archive while the counselor session is still alive.
step "archive student" "$cs_jar" POST "/api/v1/students/$sid/archive" 200
check "archive student" '.is_archived == true'
step "counselor logout" "$cs_jar" POST /api/v1/auth/logout 204
step "auth/me after logout" "$cs_jar" GET /api/v1/auth/me 401

echo "E2E OK"
