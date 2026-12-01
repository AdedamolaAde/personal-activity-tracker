-- +goose Up

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    display_name TEXT NOT NULL,
    timezone TEXT NOT NULL DEFAULT 'Africa/Lagos',
    email_reminders BOOLEAN NOT NULL DEFAULT false,
    reminder_offsets_minutes INTEGER[] NOT NULL DEFAULT '{10080,2880,1440}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX users_email_idx ON users (lower(email));


-- +goose Down

DROP INDEX IF EXISTS users_email_idx;

DROP TABLE IF EXISTS users;