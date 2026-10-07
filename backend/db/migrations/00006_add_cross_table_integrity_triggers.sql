-- +goose Up

-- chk_progress_shape cannot see tasks.task_type, so a study task could receive test-shaped
-- progress (or vice versa). Rows with an invalid shape are left to chk_progress_shape.
-- FOR SHARE keeps a concurrent task_type change from slipping between this check and the insert.
-- +goose StatementBegin
CREATE FUNCTION enforce_progress_matches_task_type() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  t_type         text;
  is_study_shape boolean := NEW.amount IS NOT NULL;
  is_test_shape  boolean := NEW.correct_count IS NOT NULL
                        AND NEW.wrong_count   IS NOT NULL
                        AND NEW.blank_count   IS NOT NULL;
BEGIN
  IF is_study_shape = is_test_shape THEN
    RETURN NEW;
  END IF;
  SELECT task_type INTO t_type FROM tasks WHERE id = NEW.task_id FOR SHARE;
  IF t_type IS NULL THEN
    RETURN NEW; -- missing task: the foreign key reports it
  END IF;
  IF (t_type = 'study') <> is_study_shape THEN
    RAISE EXCEPTION 'task_progress row shape does not match task % of type %', NEW.task_id, t_type
      USING ERRCODE = 'check_violation', CONSTRAINT = 'task_progress_matches_task_type';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER task_progress_matches_task_type BEFORE INSERT OR UPDATE ON task_progress
  FOR EACH ROW EXECUTE FUNCTION enforce_progress_matches_task_type();

-- Without this lock the trigger above could be bypassed by changing task_type afterwards.
-- +goose StatementBegin
CREATE FUNCTION guard_task_type_after_progress() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.task_type IS DISTINCT FROM OLD.task_type
     AND EXISTS (SELECT 1 FROM task_progress WHERE task_id = OLD.id) THEN
    RAISE EXCEPTION 'task % already has progress; task_type cannot change', OLD.id
      USING ERRCODE = 'check_violation', CONSTRAINT = 'tasks_task_type_locked';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER tasks_task_type_locked BEFORE UPDATE OF task_type ON tasks
  FOR EACH ROW EXECUTE FUNCTION guard_task_type_after_progress();

-- +goose Down
DROP TRIGGER tasks_task_type_locked ON tasks;
DROP FUNCTION guard_task_type_after_progress();
DROP TRIGGER task_progress_matches_task_type ON task_progress;
DROP FUNCTION enforce_progress_matches_task_type();
