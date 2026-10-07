-- +goose Up
CREATE TABLE tasks (
  id           bigserial     PRIMARY KEY,
  plan_id      bigint        NOT NULL,
  student_id   bigint        NOT NULL,  -- denormalised on purpose (spec §5-2): lets composite FKs tie plan and subject to one student
  subject_id   bigint        NOT NULL,
  title        text          NOT NULL,
  task_type    text          NOT NULL,
  target_value numeric(10,2) NOT NULL,
  unit         text          NOT NULL,
  weight       int           NOT NULL DEFAULT 1,
  source       text          NOT NULL DEFAULT 'counselor',
  created_at   timestamptz   NOT NULL DEFAULT now(),
  updated_at   timestamptz   NOT NULL DEFAULT now(),
  CONSTRAINT tasks_plan_id_student_id_fkey
    FOREIGN KEY (plan_id, student_id) REFERENCES study_plans (id, student_id) ON DELETE CASCADE,
  CONSTRAINT tasks_subject_id_student_id_fkey
    FOREIGN KEY (subject_id, student_id) REFERENCES subjects (id, student_id),
  CONSTRAINT tasks_task_type_check CHECK (task_type IN ('study', 'test')),
  CONSTRAINT tasks_target_value_check CHECK (target_value > 0),
  CONSTRAINT tasks_unit_check CHECK (unit IN ('question', 'page', 'session', 'chapter', 'item')),
  CONSTRAINT tasks_weight_check CHECK (weight > 0),
  CONSTRAINT tasks_source_check CHECK (source IN ('counselor', 'ai')),
  CONSTRAINT chk_unit_matches_type CHECK (
    (task_type = 'test'  AND unit  = 'question') OR
    (task_type = 'study' AND unit <> 'question')
  ),
  CONSTRAINT tasks_id_plan_id_key UNIQUE (id, plan_id)
);
CREATE INDEX tasks_plan_id_idx ON tasks (plan_id);
CREATE INDEX tasks_subject_id_idx ON tasks (subject_id);
CREATE TRIGGER tasks_set_updated_at BEFORE UPDATE ON tasks
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE daily_reports (
  id          bigserial   PRIMARY KEY,
  plan_id     bigint      NOT NULL,
  student_id  bigint      NOT NULL,
  report_date date        NOT NULL,  -- Asia/Tehran calendar day, computed by the server (spec §3-1)
  note        text,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT daily_reports_plan_id_student_id_fkey
    FOREIGN KEY (plan_id, student_id) REFERENCES study_plans (id, student_id) ON DELETE CASCADE,
  CONSTRAINT daily_reports_plan_id_report_date_key UNIQUE (plan_id, report_date),
  CONSTRAINT daily_reports_id_plan_id_key UNIQUE (id, plan_id)
);
-- "report_date lies inside the plan's range" cannot be a CHECK (it reads another table);
-- it is enforced by the Phase 5 upsert query, as spec §5-1 states.
CREATE TRIGGER daily_reports_set_updated_at BEFORE UPDATE ON daily_reports
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE task_progress (
  id              bigserial     PRIMARY KEY,
  plan_id         bigint        NOT NULL,
  task_id         bigint        NOT NULL,
  daily_report_id bigint        NOT NULL,
  amount          numeric(10,2),  -- study tasks only: that day's amount
  correct_count   int,            -- test tasks only
  wrong_count     int,
  blank_count     int,
  created_at      timestamptz   NOT NULL DEFAULT now(),
  updated_at      timestamptz   NOT NULL DEFAULT now(),
  -- Both FKs go through plan_id, so task and report always belong to the same plan.
  CONSTRAINT task_progress_task_id_plan_id_fkey
    FOREIGN KEY (task_id, plan_id) REFERENCES tasks (id, plan_id) ON DELETE CASCADE,
  CONSTRAINT task_progress_daily_report_id_plan_id_fkey
    FOREIGN KEY (daily_report_id, plan_id) REFERENCES daily_reports (id, plan_id) ON DELETE CASCADE,
  -- Without this, re-submitting a day would count that day's tests twice.
  CONSTRAINT task_progress_task_id_daily_report_id_key UNIQUE (task_id, daily_report_id),
  CONSTRAINT chk_progress_shape CHECK (
    (amount IS NOT NULL AND correct_count IS NULL AND wrong_count IS NULL AND blank_count IS NULL)
    OR
    (amount IS NULL AND correct_count IS NOT NULL AND wrong_count IS NOT NULL AND blank_count IS NOT NULL)
  ),
  CONSTRAINT chk_progress_nonneg CHECK (
    coalesce(amount, 0)      >= 0 AND coalesce(correct_count, 0) >= 0 AND
    coalesce(wrong_count, 0) >= 0 AND coalesce(blank_count, 0)   >= 0
  )
);
CREATE INDEX task_progress_daily_report_id_idx ON task_progress (daily_report_id);
CREATE TRIGGER task_progress_set_updated_at BEFORE UPDATE ON task_progress
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE task_progress;
DROP TABLE daily_reports;
DROP TABLE tasks;
