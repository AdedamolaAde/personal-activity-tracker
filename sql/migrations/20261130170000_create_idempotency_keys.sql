-- +goose Up

CREATE TABLE idempotency_keys (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,

    key TEXT NOT NULL,
    request_hash TEXT NOT NULL,

    response_status INTEGER,
    response_body JSONB,

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    PRIMARY KEY (user_id, key)
);


-- +goose Down

DROP TABLE IF EXISTS idempotency_keys;
