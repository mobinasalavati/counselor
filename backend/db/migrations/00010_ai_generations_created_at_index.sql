-- +goose Up

-- Backs the operator's monthly cost query (README, Phase 9): ai_generations is filtered and
-- grouped by created_at, and without this index every such query scans the whole table.
CREATE INDEX ai_generations_created_at_idx ON ai_generations (created_at);

-- +goose Down
DROP INDEX ai_generations_created_at_idx;
