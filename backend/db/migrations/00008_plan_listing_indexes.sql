-- +goose Up

-- study_plans had no plain student_id index (only the two partial unique indexes and the gist
-- exclusion), so "all plans of a student" scanned the table. This one backs the plan-history
-- listing and the ownership joins of Phase 4.
CREATE INDEX study_plans_student_id_start_date_idx ON study_plans (student_id, start_date);

-- The composite previous_plan_id foreign key is checked on every plan DELETE; without an index on
-- the referencing column that check scans the table. Partial: most plans have no predecessor.
CREATE INDEX study_plans_previous_plan_id_idx ON study_plans (previous_plan_id)
  WHERE previous_plan_id IS NOT NULL;

-- +goose Down
DROP INDEX study_plans_previous_plan_id_idx;
DROP INDEX study_plans_student_id_start_date_idx;
