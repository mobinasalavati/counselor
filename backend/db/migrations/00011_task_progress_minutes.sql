-- +goose Up
-- Minutes studied for the task on that day (spec 2026-11-23 §6-1). NULL only on rows written before this
-- migration ("not recorded", never 0); the report API requires a value on every new row.
ALTER TABLE task_progress ADD COLUMN minutes int;
ALTER TABLE task_progress ADD CONSTRAINT task_progress_minutes_check CHECK (minutes BETWEEN 0 AND 1440);

-- +goose Down
ALTER TABLE task_progress DROP CONSTRAINT task_progress_minutes_check;
ALTER TABLE task_progress DROP COLUMN minutes;
