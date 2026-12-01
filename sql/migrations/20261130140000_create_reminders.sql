-- +goose Up

CREATE TABLE reminders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,

    task_id UUID,
    application_id UUID,

    remind_at TIMESTAMPTZ NOT NULL,
    deliver_after TIMESTAMPTZ NOT NULL,

    channel TEXT NOT NULL DEFAULT 'in_app'
        CHECK (channel IN ('in_app', 'email')),

    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN (
            'pending',
            'processing',
            'sent',
            'failed',
            'cancelled'
        )),

    attempts INTEGER NOT NULL DEFAULT 0,

    locked_at TIMESTAMPTZ,
    sent_at TIMESTAMPTZ,
    acknowledged_at TIMESTAMPTZ,
    last_error TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CHECK ((task_id IS NULL) <> (application_id IS NULL)),

    CONSTRAINT reminders_task_fk
        FOREIGN KEY (task_id, user_id)
        REFERENCES tasks (id, user_id)
        ON DELETE CASCADE,

    CONSTRAINT reminders_application_fk
        FOREIGN KEY (application_id, user_id)
        REFERENCES applications (id, user_id)
        ON DELETE CASCADE
);

CREATE INDEX reminders_due_idx
    ON reminders (deliver_after)
    WHERE status = 'pending';

CREATE INDEX reminders_stuck_idx
    ON reminders (locked_at)
    WHERE status = 'processing';

CREATE UNIQUE INDEX reminders_task_slot_idx
    ON reminders (task_id, remind_at, channel)
    WHERE task_id IS NOT NULL AND status <> 'cancelled';

CREATE UNIQUE INDEX reminders_application_slot_idx
    ON reminders (application_id, remind_at, channel)
    WHERE application_id IS NOT NULL AND status <> 'cancelled';


-- +goose Down

DROP TABLE IF EXISTS reminders;
