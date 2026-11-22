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
