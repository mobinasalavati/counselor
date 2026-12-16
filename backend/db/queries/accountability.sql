-- Policy writes and waivers serialize with every participating student/plan writer.
-- name: LockStudentForReportingPolicy :one
SELECT is_archived FROM students WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: ListReportingPolicies :many
SELECT * FROM student_reporting_policies WHERE student_id = sqlc.arg(student_id) ORDER BY effective_date;

-- name: SetReportingPolicy :exec
INSERT INTO student_reporting_policies(student_id, effective_date, enabled, deadline_minutes, updated_by)
VALUES (sqlc.arg(student_id), sqlc.arg(effective_date), sqlc.arg(enabled), sqlc.arg(deadline_minutes), sqlc.arg(updated_by))
ON CONFLICT(student_id, effective_date) DO UPDATE SET
  enabled = EXCLUDED.enabled, deadline_minutes = EXCLUDED.deadline_minutes,
  updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: GetAccountabilityPlan :one
SELECT * FROM study_plans WHERE id = sqlc.arg(id) AND student_id = sqlc.arg(student_id);

-- name: ListStudentObligations :many
SELECT o.* FROM report_obligations o JOIN study_plans p ON p.id = o.plan_id
WHERE o.student_id = sqlc.arg(student_id) AND (p.status = 'active' OR o.state = 'open')
ORDER BY o.report_date, o.id;

-- name: ListPlanObligations :many
SELECT * FROM report_obligations WHERE plan_id = sqlc.arg(plan_id) ORDER BY report_date, id;

-- name: GetReportObligation :one
SELECT * FROM report_obligations WHERE id = sqlc.arg(id) AND student_id = sqlc.arg(student_id);

-- name: LockReportObligation :one
SELECT * FROM report_obligations WHERE id = sqlc.arg(id) AND student_id = sqlc.arg(student_id) FOR UPDATE;

-- name: FindActiveReportObligation :one
SELECT o.* FROM report_obligations o JOIN study_plans p ON p.id = o.plan_id
WHERE o.student_id = sqlc.arg(student_id) AND o.report_date = sqlc.arg(report_date) AND p.status = 'active' AND o.state<>'cancelled';

-- name: PutReportObligation :exec
INSERT INTO report_obligations(student_id, plan_id, report_date, due_at)
VALUES(sqlc.arg(student_id), sqlc.arg(plan_id), sqlc.arg(report_date), sqlc.arg(due_at))
ON CONFLICT(plan_id, report_date) DO UPDATE SET due_at = EXCLUDED.due_at, state = 'open'
WHERE (report_obligations.state IN ('open','cancelled') AND report_obligations.report_date > sqlc.arg(today)::date)
 OR (report_obligations.state='cancelled' AND report_obligations.report_date=sqlc.arg(today)::date);

-- name: GetStudentArchivedState :one
SELECT is_archived FROM students WHERE id=sqlc.arg(id);

-- name: CancelFutureReportObligation :exec
UPDATE report_obligations SET state = 'cancelled'
WHERE id = sqlc.arg(id) AND state = 'open' AND report_date > sqlc.arg(today)::date;

-- name: CancelFuturePlanObligations :exec
UPDATE report_obligations SET state = 'cancelled'
WHERE plan_id = sqlc.arg(plan_id) AND state = 'open' AND report_date > sqlc.arg(today)::date;

-- name: HasOverdueReports :one
SELECT EXISTS(SELECT 1 FROM report_obligations
WHERE student_id = sqlc.arg(student_id) AND state = 'open' AND due_at <= sqlc.arg(at_time)::timestamptz);

-- name: ListUnsettledStudentObligations :many
SELECT * FROM report_obligations WHERE student_id = sqlc.arg(student_id)
AND state = 'open' AND report_date <= sqlc.arg(through_date)::date ORDER BY plan_id, report_date;

-- name: GetObligationsByIDs :many
SELECT * FROM report_obligations WHERE student_id = sqlc.arg(student_id)
AND id = ANY(sqlc.arg(ids)::bigint[]) ORDER BY id;

-- name: LockObligationsByIDs :many
SELECT * FROM report_obligations WHERE student_id = sqlc.arg(student_id)
AND id = ANY(sqlc.arg(ids)::bigint[]) ORDER BY id FOR UPDATE;

-- name: LockAccountabilityPlans :many
SELECT id FROM study_plans WHERE student_id = sqlc.arg(student_id)
AND id = ANY(sqlc.arg(ids)::bigint[]) ORDER BY id FOR UPDATE;

-- name: WaiveReportObligation :execrows
UPDATE report_obligations SET state = 'waived', waived_at = sqlc.arg(at_time),
  waived_by = sqlc.arg(counselor_id), waiver_reason = sqlc.arg(reason)
WHERE id = sqlc.arg(id) AND student_id = sqlc.arg(student_id) AND state = 'open';

-- name: FulfillReportObligation :execrows
UPDATE report_obligations SET state = 'submitted', report_id = sqlc.arg(report_id), submitted_at = sqlc.arg(at_time)
WHERE id = sqlc.arg(id) AND student_id = sqlc.arg(student_id) AND state = 'open';

-- name: GetObligationReport :one
SELECT r.* FROM daily_reports r WHERE r.id = sqlc.arg(id) AND r.student_id = sqlc.arg(student_id);

-- name: SaveObligationReport :one
INSERT INTO daily_reports(plan_id,student_id,report_date,note,activity_kind)
SELECT p.id,p.student_id,sqlc.arg(report_date)::date,sqlc.narg(note)::text,sqlc.arg(activity_kind)::text
FROM study_plans p WHERE p.id = sqlc.arg(plan_id) AND p.student_id = sqlc.arg(student_id)
AND p.status = 'active' AND sqlc.arg(report_date)::date BETWEEN p.start_date AND p.end_date
ON CONFLICT(plan_id,report_date) DO UPDATE SET note = EXCLUDED.note,
  activity_kind = EXCLUDED.activity_kind, revision = daily_reports.revision + 1
RETURNING *;
-- name: GetTaskPlanForCounselor :one
SELECT p.* FROM tasks t JOIN study_plans p ON p.id=t.plan_id JOIN students s ON s.id=p.student_id
WHERE t.id=sqlc.arg(task_id) AND s.counselor_id=sqlc.arg(counselor_id);

-- name: LockAccountabilityPlanShare :one
SELECT * FROM study_plans WHERE id=sqlc.arg(id) AND student_id=sqlc.arg(student_id) FOR SHARE;

-- name: ListRecoveryTasks :many
SELECT t.id,t.subject_id,s.name AS subject_name,t.title,t.task_type,t.unit
FROM tasks t JOIN subjects s ON s.id=t.subject_id
WHERE t.plan_id=sqlc.arg(plan_id) AND t.student_id=sqlc.arg(student_id) ORDER BY t.id;

-- name: CountCounselorObligations :many
SELECT o.student_id,
 count(*) FILTER (WHERE o.due_at<=sqlc.arg(at_time)::timestamptz)::bigint AS overdue,
 count(*) FILTER (WHERE o.report_date<=sqlc.arg(today)::date)::bigint AS unsettled
FROM report_obligations o JOIN students s ON s.id=o.student_id
WHERE s.counselor_id=sqlc.arg(counselor_id) AND NOT s.is_archived AND o.state='open'
GROUP BY o.student_id;

