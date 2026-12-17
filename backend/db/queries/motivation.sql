-- These operations are called under student -> plan -> obligation -> report/day locks.
-- name: LockReportDay :exec
SELECT pg_advisory_xact_lock(hashtextextended(concat('report:',sqlc.arg(plan_id)::bigint,':',sqlc.arg(report_date)::date),0));

-- name: GetReportForDay :one
SELECT * FROM daily_reports WHERE plan_id=sqlc.arg(plan_id) AND student_id=sqlc.arg(student_id) AND report_date=sqlc.arg(report_date)::date;

-- name: LockReportForDay :one
SELECT * FROM daily_reports WHERE plan_id=sqlc.arg(plan_id) AND student_id=sqlc.arg(student_id) AND report_date=sqlc.arg(report_date)::date FOR UPDATE;

-- name: AdoptExistingObligationReports :exec
UPDATE report_obligations o SET state='submitted',report_id=r.id,submitted_at=r.created_at
FROM daily_reports r WHERE o.plan_id=sqlc.arg(plan_id) AND o.state='open' AND r.plan_id=o.plan_id AND r.student_id=o.student_id AND r.report_date=o.report_date;

-- name: EnrollStudentMotivation :exec
INSERT INTO motivation_enrollments(student_id,enrolled_at)
SELECT s.id,GREATEST(sqlc.arg(at_time)::timestamptz,c.rollout_at) FROM students s CROSS JOIN motivation_config c
WHERE s.id=sqlc.arg(student_id) AND NOT s.is_archived AND EXISTS(SELECT 1 FROM report_obligations o JOIN study_plans p ON p.id=o.plan_id
WHERE o.student_id=s.id AND p.status='active' AND o.state<>'cancelled' AND o.due_at>=sqlc.arg(at_time)::timestamptz)
ON CONFLICT(student_id) DO NOTHING;

-- name: GetMotivationEnrollment :one
SELECT * FROM motivation_enrollments WHERE student_id=sqlc.arg(student_id);

-- name: GetReportDraft :one
SELECT * FROM report_drafts WHERE student_id=sqlc.arg(student_id) AND plan_id=sqlc.arg(plan_id) AND report_date=sqlc.arg(report_date)::date;

-- name: ListReportDrafts :many
SELECT * FROM report_drafts WHERE student_id=sqlc.arg(student_id) ORDER BY report_date DESC,plan_id DESC;

-- name: SaveReportDraft :one
INSERT INTO report_drafts(student_id,plan_id,report_date,base_report_revision,task_revision,data,updated_at,expires_at)
VALUES(sqlc.arg(student_id),sqlc.arg(plan_id),sqlc.arg(report_date)::date,sqlc.arg(base_report_revision),sqlc.arg(task_revision),sqlc.arg(data),sqlc.arg(at_time),sqlc.narg(expires_at))
ON CONFLICT(plan_id,report_date) DO UPDATE SET revision=report_drafts.revision+1,base_report_revision=EXCLUDED.base_report_revision,
task_revision=EXCLUDED.task_revision,data=EXCLUDED.data,updated_at=EXCLUDED.updated_at,expires_at=EXCLUDED.expires_at
RETURNING *;

-- name: PurgeExpiredReportDrafts :execrows
DELETE FROM report_drafts WHERE expires_at IS NOT NULL AND expires_at <= sqlc.arg(now_time)::timestamptz;

-- name: ConsumeReportDraft :exec
DELETE FROM report_drafts WHERE student_id=sqlc.arg(student_id) AND plan_id=sqlc.arg(plan_id) AND report_date=sqlc.arg(report_date)::date;

-- name: GetReportReview :one
SELECT r.*,c.name AS counselor_name FROM report_reviews r JOIN counselors c ON c.id=r.counselor_id WHERE r.report_id=sqlc.arg(report_id);

-- name: ListReportReviewReceipts :many
SELECT r.*,c.name AS counselor_name FROM report_reviews r JOIN counselors c ON c.id=r.counselor_id
WHERE r.student_id=sqlc.arg(student_id) AND r.report_id=ANY(sqlc.arg(report_ids)::bigint[]);

-- name: SaveReportReview :exec
INSERT INTO report_reviews(report_id,plan_id,student_id,report_date,report_revision,counselor_id,reaction,message,reviewed_at,updated_at)
VALUES(sqlc.arg(report_id),sqlc.arg(plan_id),sqlc.arg(student_id),sqlc.arg(report_date),sqlc.arg(report_revision),sqlc.arg(counselor_id),sqlc.arg(reaction),sqlc.arg(message),sqlc.arg(at_time),sqlc.arg(at_time))
ON CONFLICT(report_id) DO UPDATE SET report_revision=EXCLUDED.report_revision,counselor_id=EXCLUDED.counselor_id,reaction=EXCLUDED.reaction,message=EXCLUDED.message,updated_at=EXCLUDED.updated_at
WHERE (report_reviews.report_revision,report_reviews.reaction,report_reviews.message) IS DISTINCT FROM (EXCLUDED.report_revision,EXCLUDED.reaction,EXCLUDED.message);

-- name: PlanContentHash :one
SELECT md5(jsonb_build_object('start',p.start_date,'end',p.end_date,'tasks',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',t.id,'subject',t.subject_id,'title',t.title,'type',t.task_type,'unit',t.unit,'target',t.target_value,'weight',t.weight) ORDER BY t.id) FROM tasks t WHERE t.plan_id=p.id),'[]'::jsonb))::text)::text AS content_hash
FROM study_plans p WHERE p.id=sqlc.arg(plan_id) AND p.student_id=sqlc.arg(student_id);

-- name: GetPlanExplanation :one
SELECT e.*,c.name AS counselor_name FROM plan_explanations e JOIN counselors c ON c.id=e.counselor_id WHERE e.plan_id=sqlc.arg(plan_id) AND e.student_id=sqlc.arg(student_id);

-- name: SavePlanExplanation :exec
INSERT INTO plan_explanations(plan_id,student_id,counselor_id,content_hash,message,updated_at)
VALUES(sqlc.arg(plan_id),sqlc.arg(student_id),sqlc.arg(counselor_id),sqlc.arg(content_hash),sqlc.arg(message),sqlc.arg(at_time))
ON CONFLICT(plan_id) DO UPDATE SET content_hash=EXCLUDED.content_hash,message=EXCLUDED.message,counselor_id=EXCLUDED.counselor_id,updated_at=EXCLUDED.updated_at
WHERE (plan_explanations.content_hash,plan_explanations.message) IS DISTINCT FROM (EXCLUDED.content_hash,EXCLUDED.message);

-- name: ListMotivationFacts :many
SELECT o.*,EXISTS(SELECT 1 FROM daily_reports r WHERE r.student_id=o.student_id AND r.report_date=o.report_date AND
(r.created_at<sqlc.arg(enrolled_at)::timestamptz OR r.created_at<(SELECT min(o2.created_at) FROM report_obligations o2 WHERE o2.student_id=o.student_id AND o2.report_date=o.report_date AND o2.state<>'cancelled')))::boolean AS prior_report
FROM report_obligations o WHERE o.student_id=sqlc.arg(student_id) ORDER BY o.report_date,o.id;

-- name: SaveMotivationPoint :exec
INSERT INTO motivation_points(student_id,report_date,earned_at) VALUES(sqlc.arg(student_id),sqlc.arg(report_date),sqlc.arg(earned_at)) ON CONFLICT DO NOTHING;

-- name: ListMotivationPoints :many
SELECT * FROM motivation_points WHERE student_id=sqlc.arg(student_id) ORDER BY report_date;

-- name: SaveMotivationBadge :exec
INSERT INTO motivation_badges(student_id,code,earned_at) VALUES(sqlc.arg(student_id),sqlc.arg(code),sqlc.arg(earned_at)) ON CONFLICT DO NOTHING;

-- name: ListMotivationBadges :many
SELECT * FROM motivation_badges WHERE student_id=sqlc.arg(student_id) ORDER BY earned_at,code;

-- name: GetMotivationGoal :one
SELECT * FROM motivation_goals WHERE student_id=sqlc.arg(student_id) AND week_start=sqlc.arg(week_start);

-- name: SaveMotivationGoal :exec
INSERT INTO motivation_goals(student_id,week_start,requested_target,updated_at) VALUES(sqlc.arg(student_id),sqlc.arg(week_start),sqlc.arg(requested_target),sqlc.arg(at_time))
ON CONFLICT(student_id,week_start) DO UPDATE SET requested_target=EXCLUDED.requested_target,updated_at=EXCLUDED.updated_at;

-- name: GetMotivationWeek :one
SELECT result FROM motivation_weeks WHERE student_id=sqlc.arg(student_id) AND week_start=sqlc.arg(week_start);

-- name: SaveMotivationWeek :exec
INSERT INTO motivation_weeks(student_id,week_start,result) VALUES(sqlc.arg(student_id),sqlc.arg(week_start),sqlc.arg(result)) ON CONFLICT DO NOTHING;

-- name: GetStudentArchivedNoLock :one
SELECT is_archived FROM students WHERE id=sqlc.arg(id);

-- name: ListMotivationGoals :many
SELECT week_start,requested_target FROM motivation_goals WHERE student_id=sqlc.arg(student_id);

-- name: ListMotivationWeeks :many
SELECT week_start,result FROM motivation_weeks WHERE student_id=sqlc.arg(student_id);

-- name: PinMotivationGoal :exec
INSERT INTO motivation_goals(student_id,week_start,requested_target,updated_at) VALUES(sqlc.arg(student_id),sqlc.arg(week_start),sqlc.arg(requested_target),sqlc.arg(at_time))
ON CONFLICT(student_id,week_start) DO NOTHING;

-- name: ListMotivationSettleStudents :many
SELECT e.student_id FROM motivation_enrollments e JOIN students s ON s.id=e.student_id
WHERE NOT s.is_archived AND e.enrolled_at <= sqlc.arg(now_time)::timestamptz ORDER BY e.student_id;
