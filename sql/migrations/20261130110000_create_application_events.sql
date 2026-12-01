-- +goose Up

CREATE TABLE application_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    application_id UUID NOT NULL,
    event_type TEXT NOT NULL
        CHECK (event_type IN (
            'created',
            'status_changed',
            'note_added',
            'follow_up',
            'interview',
            'assessment',
            'other'
        )),
    from_status TEXT,
    to_status TEXT,
    description TEXT,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT events_application_fk
        FOREIGN KEY (application_id, user_id)
        REFERENCES applications (id, user_id)
        ON DELETE CASCADE
);

CREATE INDEX events_application_idx
    ON application_events (application_id, occurred_at DESC);

CREATE INDEX events_status_idx
    ON application_events (user_id, to_status, occurred_at);


-- +goose Down

DROP TABLE IF EXISTS application_events;
