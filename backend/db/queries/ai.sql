-- name: InsertAIGeneration :exec
-- One row per provider call (success or not). plan_id is NULL-able because the row must
-- outlive the plan (ON DELETE SET NULL); error carries only an ai.ErrorCode, never provider text.
INSERT INTO ai_generations (plan_id, purpose, model, prompt_tokens, completion_tokens, status, error)
VALUES (
  sqlc.narg('plan_id'),
  @purpose,
  @model,
  sqlc.narg('prompt_tokens'),
  sqlc.narg('completion_tokens'),
  @status,
  sqlc.narg('error')
);

-- Stores a successful notes generation on the plan's analysis: the summary replaces the old one, the status
-- becomes the given one ('ok'), ai_error the given code (NULL on success), and regenerated_count grows by
-- attempt (1 for a regenerate, 0 for the notes written at completion). Zero rows affected means the plan has
-- no stored analysis of this counselor.
-- name: SetPlanAnalysisAIResult :execrows
UPDATE plan_analyses a
SET ai_summary = sqlc.narg(ai_summary), ai_status = sqlc.arg(ai_status)::text, ai_error = sqlc.narg(ai_error),
    regenerated_count = a.regenerated_count + sqlc.arg(attempt)::int
FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE a.plan_id = sqlc.arg(plan_id) AND p.id = a.plan_id AND s.counselor_id = sqlc.arg(counselor_id);

-- Records a failed notes generation: only the status and the error code change, so the summary and subject
-- notes of an earlier success stay. regenerated_count grows by attempt like SetPlanAnalysisAIResult.
-- name: SetPlanAnalysisAIFailure :execrows
UPDATE plan_analyses a
SET ai_status = 'failed', ai_error = sqlc.arg(ai_error)::text,
    regenerated_count = a.regenerated_count + sqlc.arg(attempt)::int
FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE a.plan_id = sqlc.arg(plan_id) AND p.id = a.plan_id AND s.counselor_id = sqlc.arg(counselor_id);

-- The note of one subject of a stored analysis; a NULL note clears it.
-- name: SetPlanSubjectAINote :execrows
UPDATE plan_subject_analyses psa
SET ai_notes = sqlc.narg(ai_notes)
FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE psa.plan_id = sqlc.arg(plan_id) AND psa.subject_id = sqlc.arg(subject_id)
  AND p.id = psa.plan_id AND s.counselor_id = sqlc.arg(counselor_id);

-- The plan's non-empty daily-report notes, newest first, at most 30 (the prompt keeps the newest 30). The
-- reader reverses them to oldest first.
-- name: ListReportNotesForPlan :many
SELECT r.report_date, r.note::text AS note
FROM daily_reports r
JOIN study_plans p ON p.id = r.plan_id
JOIN students s ON s.id = p.student_id
WHERE r.plan_id = sqlc.arg(plan_id) AND s.counselor_id = sqlc.arg(counselor_id)
  AND r.student_id = p.student_id AND btrim(COALESCE(r.note, ''), E' \t\r\n') <> ''
  AND r.activity_kind NOT IN ('no_study','unassigned')
ORDER BY r.report_date DESC, r.id DESC
LIMIT 30;

-- The profile facts the prompts use, of the plan's student. The name is returned only so the caller can redact
-- it from free text; it is never part of a prompt.
-- name: GetStudentPromptFacts :one
SELECT s.name, s.track, s.grade, s.target_rank, s.exam_date
FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE p.id = sqlc.arg(plan_id) AND s.counselor_id = sqlc.arg(counselor_id);
