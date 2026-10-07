-- +goose Up
CREATE TABLE study_plans (
  id               bigserial   PRIMARY KEY,
  student_id       bigint      NOT NULL,
  start_date       date        NOT NULL,
  end_date         date        NOT NULL,
  status           text        NOT NULL,
  previous_plan_id bigint,
  activated_at     timestamptz,
  completed_at     timestamptz,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT study_plans_student_id_fkey FOREIGN KEY (student_id) REFERENCES students (id),
  CONSTRAINT study_plans_status_check CHECK (status IN ('draft', 'active', 'completed', 'cancelled')),
  CONSTRAINT chk_plan_dates CHECK (end_date >= start_date),
  CONSTRAINT study_plans_id_student_id_key UNIQUE (id, student_id),
  -- Composite on purpose: a plan chain can never cross students. A NULL previous_plan_id is not checked.
  CONSTRAINT study_plans_previous_plan_same_student_fkey
    FOREIGN KEY (previous_plan_id, student_id) REFERENCES study_plans (id, student_id)
);

-- At most one active and one draft plan per student (spec §5-1).
CREATE UNIQUE INDEX uq_one_active_plan ON study_plans (student_id) WHERE status = 'active';
CREATE UNIQUE INDEX uq_one_draft_plan  ON study_plans (student_id) WHERE status = 'draft';

-- Real plans (not draft/cancelled) must not overlap; the range is inclusive on both ends.
ALTER TABLE study_plans ADD CONSTRAINT no_plan_overlap
  EXCLUDE USING gist (
    student_id WITH =,
    daterange(start_date, end_date, '[]') WITH &&
  ) WHERE (status IN ('active', 'completed'));

CREATE TRIGGER study_plans_set_updated_at BEFORE UPDATE ON study_plans
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE study_plans;
