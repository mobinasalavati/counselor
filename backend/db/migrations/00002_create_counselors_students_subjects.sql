-- +goose Up

-- Keeps updated_at honest on every UPDATE regardless of what the client sends.
-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  NEW.updated_at := now();
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TABLE counselors (
  id            bigserial   PRIMARY KEY,
  email         text        NOT NULL,
  password_hash text        NOT NULL,
  name          text        NOT NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT counselors_email_key UNIQUE (email)
);
CREATE TRIGGER counselors_set_updated_at BEFORE UPDATE ON counselors
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE counselor_sessions (
  token_hash   bytea       PRIMARY KEY,
  counselor_id bigint      NOT NULL,
  expires_at   timestamptz NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT counselor_sessions_counselor_id_fkey
    FOREIGN KEY (counselor_id) REFERENCES counselors (id) ON DELETE CASCADE
);
CREATE INDEX counselor_sessions_counselor_id_idx ON counselor_sessions (counselor_id);

CREATE TABLE students (
  id                  bigserial   PRIMARY KEY,
  counselor_id        bigint      NOT NULL,
  name                text        NOT NULL,
  track               text        NOT NULL,
  grade               text        NOT NULL,
  target_rank         int,
  exam_date           date,
  access_token        text        NOT NULL,
  pin_hash            text        NOT NULL,
  failed_pin_attempts int         NOT NULL DEFAULT 0,
  pin_locked_until    timestamptz,
  is_archived         boolean     NOT NULL DEFAULT false,
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT students_counselor_id_fkey FOREIGN KEY (counselor_id) REFERENCES counselors (id),
  CONSTRAINT students_access_token_key UNIQUE (access_token),
  CONSTRAINT students_id_counselor_id_key UNIQUE (id, counselor_id)
);
CREATE INDEX students_counselor_id_idx ON students (counselor_id);
CREATE TRIGGER students_set_updated_at BEFORE UPDATE ON students
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE student_sessions (
  token_hash bytea       PRIMARY KEY,
  student_id bigint      NOT NULL,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT student_sessions_student_id_fkey
    FOREIGN KEY (student_id) REFERENCES students (id) ON DELETE CASCADE
);
CREATE INDEX student_sessions_student_id_idx ON student_sessions (student_id);

-- Subjects live at student level and are archived, never deleted (spec §5-2).
CREATE TABLE subjects (
  id             bigserial   PRIMARY KEY,
  student_id     bigint      NOT NULL,
  name           text        NOT NULL,
  baseline_level text        NOT NULL,
  resource       text,
  note           text,
  is_archived    boolean     NOT NULL DEFAULT false,
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT subjects_student_id_fkey FOREIGN KEY (student_id) REFERENCES students (id),
  CONSTRAINT subjects_baseline_level_check CHECK (baseline_level IN ('weak', 'medium', 'good')),
  CONSTRAINT subjects_student_id_name_key UNIQUE (student_id, name),
  CONSTRAINT subjects_id_student_id_key UNIQUE (id, student_id)
);
CREATE TRIGGER subjects_set_updated_at BEFORE UPDATE ON subjects
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE subjects;
DROP TABLE student_sessions;
DROP TABLE students;
DROP TABLE counselor_sessions;
DROP TABLE counselors;
DROP FUNCTION set_updated_at();
