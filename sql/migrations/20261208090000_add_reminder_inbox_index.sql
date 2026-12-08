-- +goose Up

CREATE INDEX reminders_user_remind_at_idx
    ON reminders (user_id, remind_at DESC);

CREATE INDEX reminders_inbox_idx
    ON reminders (user_id, remind_at DESC)
    WHERE status = 'sent' AND acknowledged_at IS NULL;


-- +goose Down

DROP INDEX IF EXISTS reminders_inbox_idx;
DROP INDEX IF EXISTS reminders_user_remind_at_idx;
