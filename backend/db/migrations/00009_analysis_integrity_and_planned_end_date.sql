-- +goose Up

-- The original planned last day of a plan that was closed early. Set only by the completion routine
-- when it shortens end_date, never changed afterwards; NULL for every plan that ran to its planned end.
ALTER TABLE study_plans ADD COLUMN planned_end_date date;
ALTER TABLE study_plans ADD CONSTRAINT study_plans_planned_end_date_check
  CHECK (planned_end_date IS NULL OR (status = 'completed' AND planned_end_date > end_date));

-- plan_analyses: percentages are shares of a whole; reported_days cannot exceed the plan's length.
ALTER TABLE plan_analyses ADD CONSTRAINT plan_analyses_overall_completion_pct_range
  CHECK (overall_completion_pct BETWEEN 0 AND 100);
ALTER TABLE plan_analyses ADD CONSTRAINT plan_analyses_adherence_pct_range
  CHECK (adherence_pct BETWEEN 0 AND 100);
ALTER TABLE plan_analyses ADD CONSTRAINT plan_analyses_days_check
  CHECK (plan_days >= 1 AND reported_days >= 0 AND reported_days <= plan_days);
ALTER TABLE plan_analyses ADD CONSTRAINT plan_analyses_regenerated_count_check
  CHECK (regenerated_count >= 0);

-- plan_subject_analyses. score_pct may be negative (never clamped, spec §6-2); the true minimum is
-- -33.33 (every answer wrong), so -33.34 leaves one hundredth of slack for rounding.
ALTER TABLE plan_subject_analyses ADD CONSTRAINT plan_subject_analyses_completion_pct_range
  CHECK (completion_pct BETWEEN 0 AND 100);
ALTER TABLE plan_subject_analyses ADD CONSTRAINT plan_subject_analyses_score_pct_range
  CHECK (score_pct IS NULL OR score_pct BETWEEN -33.34 AND 100);
ALTER TABLE plan_subject_analyses ADD CONSTRAINT plan_subject_analyses_attempted_total_check
  CHECK (attempted_total >= 0);
-- NULL versus 0 (spec §6-2): a score exists exactly when at least one question was attempted.
ALTER TABLE plan_subject_analyses ADD CONSTRAINT plan_subject_analyses_score_null_iff_no_attempts
  CHECK ((score_pct IS NULL) = (attempted_total = 0));

-- The composite foreign keys that keep other tables student-consistent cannot be used here (the table
-- has no student_id), so a trigger checks that the subject belongs to the plan's student. A missing
-- subject or plan is left to the foreign keys. No row lock: neither subjects.student_id nor
-- study_plans.student_id is ever updated.
-- +goose StatementBegin
CREATE FUNCTION enforce_plan_subject_analysis_same_student() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  subject_student bigint;
  plan_student    bigint;
BEGIN
  SELECT student_id INTO subject_student FROM subjects WHERE id = NEW.subject_id;
  SELECT student_id INTO plan_student FROM study_plans WHERE id = NEW.plan_id;
  -- a NULL side means a missing subject or plan, which the foreign keys report
  IF subject_student IS NOT NULL AND plan_student IS NOT NULL AND subject_student <> plan_student THEN
    RAISE EXCEPTION 'subject % does not belong to the student of plan %', NEW.subject_id, NEW.plan_id
      USING ERRCODE = 'check_violation', CONSTRAINT = 'plan_subject_analyses_same_student';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER plan_subject_analyses_same_student
  BEFORE INSERT OR UPDATE OF plan_id, subject_id ON plan_subject_analyses
  FOR EACH ROW EXECUTE FUNCTION enforce_plan_subject_analysis_same_student();

-- +goose Down
DROP TRIGGER plan_subject_analyses_same_student ON plan_subject_analyses;
DROP FUNCTION enforce_plan_subject_analysis_same_student();
ALTER TABLE plan_subject_analyses DROP CONSTRAINT plan_subject_analyses_score_null_iff_no_attempts;
ALTER TABLE plan_subject_analyses DROP CONSTRAINT plan_subject_analyses_attempted_total_check;
ALTER TABLE plan_subject_analyses DROP CONSTRAINT plan_subject_analyses_score_pct_range;
ALTER TABLE plan_subject_analyses DROP CONSTRAINT plan_subject_analyses_completion_pct_range;
ALTER TABLE plan_analyses DROP CONSTRAINT plan_analyses_regenerated_count_check;
ALTER TABLE plan_analyses DROP CONSTRAINT plan_analyses_days_check;
ALTER TABLE plan_analyses DROP CONSTRAINT plan_analyses_adherence_pct_range;
ALTER TABLE plan_analyses DROP CONSTRAINT plan_analyses_overall_completion_pct_range;
ALTER TABLE study_plans DROP CONSTRAINT study_plans_planned_end_date_check;
ALTER TABLE study_plans DROP COLUMN planned_end_date;
