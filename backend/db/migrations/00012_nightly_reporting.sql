-- +goose Up
ALTER TABLE daily_reports ADD COLUMN activity_kind text NOT NULL DEFAULT 'legacy';
ALTER TABLE daily_reports ADD CONSTRAINT daily_reports_activity_kind_check
  CHECK (activity_kind IN ('legacy', 'tasks', 'no_study', 'unassigned'));
ALTER TABLE daily_reports ADD COLUMN revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0);
ALTER TABLE daily_reports ADD CONSTRAINT daily_reports_identity_day_key UNIQUE (id, plan_id, student_id, report_date);

CREATE TABLE student_reporting_policies (
  student_id bigint NOT NULL REFERENCES students(id) ON DELETE CASCADE,
  effective_date date NOT NULL,
  enabled boolean NOT NULL,
  deadline_minutes int NOT NULL CHECK (deadline_minutes BETWEEN 1 AND 1439),
  updated_by bigint NOT NULL REFERENCES counselors(id),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (student_id, effective_date)
);

CREATE TABLE report_obligations (
  id bigserial PRIMARY KEY,
  student_id bigint NOT NULL,
  plan_id bigint NOT NULL,
  report_date date NOT NULL,
  due_at timestamptz NOT NULL,
  state text NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'submitted', 'waived', 'cancelled')),
  report_id bigint,
  submitted_at timestamptz,
  waived_at timestamptz,
  waived_by bigint REFERENCES counselors(id),
  waiver_reason text,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT report_obligations_plan_student_fkey FOREIGN KEY (plan_id, student_id)
    REFERENCES study_plans(id, student_id) ON DELETE CASCADE,
  CONSTRAINT report_obligations_report_day_fkey FOREIGN KEY (report_id, plan_id, student_id, report_date)
    REFERENCES daily_reports(id, plan_id, student_id, report_date),
  CONSTRAINT report_obligations_plan_day_key UNIQUE (plan_id, report_date),
  CONSTRAINT report_obligations_submission_check CHECK (
    (state = 'submitted' AND report_id IS NOT NULL AND submitted_at IS NOT NULL)
    OR (state <> 'submitted' AND report_id IS NULL AND submitted_at IS NULL)
  ),
  CONSTRAINT report_obligations_waiver_check CHECK (
    (state = 'waived' AND waived_at IS NOT NULL AND waived_by IS NOT NULL
      AND waiver_reason IS NOT NULL AND length(btrim(waiver_reason)) BETWEEN 1 AND 1000)
    OR (state <> 'waived' AND waived_at IS NULL AND waived_by IS NULL AND waiver_reason IS NULL)
  ),
  CONSTRAINT report_obligations_due_day_check CHECK (
    (due_at AT TIME ZONE 'Asia/Tehran')::date = report_date
  )
);
CREATE INDEX report_obligations_student_due_idx ON report_obligations(student_id, state, due_at);

-- +goose Down
DROP TABLE report_obligations;
DROP TABLE student_reporting_policies;
ALTER TABLE daily_reports DROP CONSTRAINT daily_reports_identity_day_key;
ALTER TABLE daily_reports DROP COLUMN revision;
ALTER TABLE daily_reports DROP COLUMN activity_kind;
