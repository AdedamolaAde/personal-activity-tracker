-- +goose Up

CREATE TABLE access_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,

    name TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,

    scopes TEXT[] NOT NULL DEFAULT '{}',

    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,

    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);


-- +goose Down

DROP TABLE IF EXISTS access_tokens;
