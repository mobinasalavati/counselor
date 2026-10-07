-- +goose Up
CREATE TABLE plan_analyses (
  plan_id                bigint       NOT NULL,
  overall_completion_pct numeric(5,2) NOT NULL,
  adherence_pct          numeric(5,2) NOT NULL,
  reported_days          int          NOT NULL,
  plan_days              int          NOT NULL,
  ai_summary             text,
  ai_status              text         NOT NULL DEFAULT 'pending',
  ai_error               text,
  generated_at           timestamptz  NOT NULL DEFAULT now(),
  regenerated_count      int          NOT NULL DEFAULT 0,
  CONSTRAINT plan_analyses_pkey PRIMARY KEY (plan_id),
  CONSTRAINT plan_analyses_plan_id_fkey FOREIGN KEY (plan_id) REFERENCES study_plans (id) ON DELETE CASCADE,
  CONSTRAINT plan_analyses_ai_status_check CHECK (ai_status IN ('pending', 'ok', 'failed', 'skipped'))
);

-- Real table (not JSON) so cross-plan trend comparison is a plain JOIN (spec §5-2).
CREATE TABLE plan_subject_analyses (
  plan_id         bigint       NOT NULL,
  subject_id      bigint       NOT NULL,
  completion_pct  numeric(5,2) NOT NULL,
  score_pct       numeric(6,2),  -- NULL = no test taken; may be negative (never clamped)
  attempted_total int          NOT NULL DEFAULT 0,
  trend           text         NOT NULL,
  priority        text         NOT NULL,
  ai_notes        text,
  CONSTRAINT plan_subject_analyses_pkey PRIMARY KEY (plan_id, subject_id),
  CONSTRAINT plan_subject_analyses_plan_id_fkey
    FOREIGN KEY (plan_id) REFERENCES plan_analyses (plan_id) ON DELETE CASCADE,
  CONSTRAINT plan_subject_analyses_subject_id_fkey FOREIGN KEY (subject_id) REFERENCES subjects (id),
  CONSTRAINT plan_subject_analyses_trend_check
    CHECK (trend IN ('improving', 'declining', 'stable', 'baseline', 'insufficient_data')),
  CONSTRAINT plan_subject_analyses_priority_check CHECK (priority IN ('high', 'medium', 'low'))
);
CREATE INDEX plan_subject_analyses_subject_id_idx ON plan_subject_analyses (subject_id);

-- LLM usage tracking (cost + debugging); rows outlive their plan.
CREATE TABLE ai_generations (
  id                bigserial   PRIMARY KEY,
  plan_id           bigint,
  purpose           text        NOT NULL,
  model             text        NOT NULL,
  prompt_tokens     int,
  completion_tokens int,
  status            text        NOT NULL,
  error             text,
  created_at        timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT ai_generations_plan_id_fkey FOREIGN KEY (plan_id) REFERENCES study_plans (id) ON DELETE SET NULL,
  CONSTRAINT ai_generations_purpose_check CHECK (purpose IN ('analysis_notes', 'next_plan', 'copy_message')),
  CONSTRAINT ai_generations_status_check CHECK (status IN ('ok', 'failed', 'timeout'))
);
CREATE INDEX ai_generations_plan_id_idx ON ai_generations (plan_id);

-- +goose Down
DROP TABLE ai_generations;
DROP TABLE plan_subject_analyses;
DROP TABLE plan_analyses;
