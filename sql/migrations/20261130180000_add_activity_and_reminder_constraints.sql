-- +goose Up

ALTER TABLE activities
ADD CONSTRAINT activities_task_completion_requires_task_check
CHECK (
    source <> 'task_completion'
    OR task_id IS NOT NULL
);

ALTER TABLE reminders
ADD CONSTRAINT reminders_attempts_nonnegative_check
CHECK (attempts >= 0);


-- +goose Down

ALTER TABLE reminders
DROP CONSTRAINT IF EXISTS reminders_attempts_nonnegative_check;

ALTER TABLE activities
DROP CONSTRAINT IF EXISTS activities_task_completion_requires_task_check;
