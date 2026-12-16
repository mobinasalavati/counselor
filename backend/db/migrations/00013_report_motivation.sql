-- +goose Up
CREATE TABLE motivation_config (
  id boolean PRIMARY KEY DEFAULT true CHECK(id),
  rollout_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
INSERT INTO motivation_config(id) VALUES(true);

CREATE TABLE motivation_enrollments (
  student_id bigint PRIMARY KEY REFERENCES students(id),
  enrolled_at timestamptz NOT NULL,
  rule_version integer NOT NULL DEFAULT 1 CHECK(rule_version=1)
);
INSERT INTO motivation_enrollments(student_id,enrolled_at)
SELECT s.id,c.rollout_at FROM students s CROSS JOIN motivation_config c
WHERE NOT s.is_archived AND EXISTS(SELECT 1 FROM report_obligations o JOIN study_plans p ON p.id=o.plan_id
  WHERE o.student_id=s.id AND p.status='active' AND o.state<>'cancelled' AND o.due_at>=c.rollout_at);

CREATE TABLE report_drafts (
  student_id bigint NOT NULL,
  plan_id bigint NOT NULL,
  report_date date NOT NULL,
  revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
  base_report_revision bigint NOT NULL DEFAULT 0 CHECK(base_report_revision>=0),
  task_revision text NOT NULL DEFAULT '' CHECK(length(task_revision)<=128),
  data jsonb NOT NULL CHECK(jsonb_typeof(data)='object' AND octet_length(data::text)<=131072),
  updated_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz,
  PRIMARY KEY(plan_id,report_date),
  FOREIGN KEY(plan_id,student_id) REFERENCES study_plans(id,student_id) ON DELETE CASCADE
);
CREATE INDEX report_drafts_student_idx ON report_drafts(student_id,report_date);

CREATE TABLE report_reviews (
  report_id bigint PRIMARY KEY,
  plan_id bigint NOT NULL,
  student_id bigint NOT NULL,
  report_date date NOT NULL,
  report_revision bigint NOT NULL CHECK(report_revision>0),
  counselor_id bigint NOT NULL REFERENCES counselors(id),
  reaction text NOT NULL CHECK(reaction IN ('seen','encourage','discuss')),
  message text NOT NULL DEFAULT '' CHECK(length(message)<=1000),
  reviewed_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL,
  FOREIGN KEY(report_id,plan_id,student_id,report_date) REFERENCES daily_reports(id,plan_id,student_id,report_date) ON DELETE CASCADE
);
CREATE TABLE plan_explanations (
  plan_id bigint PRIMARY KEY,
  student_id bigint NOT NULL,
  counselor_id bigint NOT NULL REFERENCES counselors(id),
  content_hash text NOT NULL CHECK(length(content_hash)=32),
  message text NOT NULL CHECK(length(message) BETWEEN 1 AND 2000),
  updated_at timestamptz NOT NULL,
  FOREIGN KEY(plan_id,student_id) REFERENCES study_plans(id,student_id) ON DELETE CASCADE
);
CREATE TABLE motivation_goals (
  student_id bigint NOT NULL REFERENCES students(id),
  week_start date NOT NULL,
  requested_target integer NOT NULL CHECK(requested_target BETWEEN 1 AND 7),
  updated_at timestamptz NOT NULL,
  PRIMARY KEY(student_id,week_start)
);
CREATE TABLE motivation_points (
  student_id bigint NOT NULL REFERENCES students(id),
  report_date date NOT NULL,
  earned_at timestamptz NOT NULL,
  PRIMARY KEY(student_id,report_date)
);
CREATE TABLE motivation_badges (
  student_id bigint NOT NULL REFERENCES students(id),
  code text NOT NULL CHECK(code IN ('first_report','three_days','full_week')),
  earned_at timestamptz NOT NULL,
  PRIMARY KEY(student_id,code)
);
CREATE TABLE motivation_weeks (
  student_id bigint NOT NULL REFERENCES students(id),
  week_start date NOT NULL,
  result jsonb NOT NULL CHECK(jsonb_typeof(result)='object'),
  PRIMARY KEY(student_id,week_start)
);

-- Detached drafts have a bounded private retention period; active recovery drafts remain available.
-- +goose StatementBegin
CREATE FUNCTION detach_plan_report_drafts() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.status IN ('cancelled','completed') AND OLD.status IS DISTINCT FROM NEW.status THEN
  UPDATE report_drafts SET expires_at=LEAST(COALESCE(expires_at,NEW.updated_at+interval '7 days'),NEW.updated_at+interval '7 days') WHERE plan_id=NEW.id;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER detach_plan_report_drafts AFTER UPDATE OF status ON study_plans FOR EACH ROW EXECUTE FUNCTION detach_plan_report_drafts();
-- +goose StatementBegin
CREATE FUNCTION settle_obligation_report_draft() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.state IN ('waived','cancelled') THEN
  UPDATE report_drafts SET expires_at=LEAST(COALESCE(expires_at,COALESCE(NEW.waived_at,clock_timestamp())+interval '7 days'),COALESCE(NEW.waived_at,clock_timestamp())+interval '7 days') WHERE plan_id=NEW.plan_id AND report_date=NEW.report_date;
 ELSIF NEW.state='open' THEN
  UPDATE report_drafts SET expires_at=NULL WHERE plan_id=NEW.plan_id AND report_date=NEW.report_date;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER settle_obligation_report_draft AFTER INSERT OR UPDATE OF state ON report_obligations FOR EACH ROW EXECUTE FUNCTION settle_obligation_report_draft();

-- +goose Down
DROP TRIGGER settle_obligation_report_draft ON report_obligations;
DROP FUNCTION settle_obligation_report_draft();
DROP TRIGGER detach_plan_report_drafts ON study_plans;
DROP FUNCTION detach_plan_report_drafts();
DROP TABLE motivation_weeks,motivation_badges,motivation_points,motivation_goals,plan_explanations,report_reviews,report_drafts,motivation_enrollments,motivation_config;
