-- +goose Up

CREATE TABLE companies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    website_url TEXT,
    careers_url TEXT,
    linkedin_url TEXT,
    industry TEXT,
    location TEXT,
    notes TEXT NOT NULL DEFAULT '',
    tags TEXT[] NOT NULL DEFAULT '{}',
    watch_status TEXT NOT NULL DEFAULT 'watching'
        CHECK (watch_status IN ('watching', 'interested', 'not_interested', 'archived')),
    version INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    archived_at TIMESTAMPTZ,
    UNIQUE (id, user_id)
);

CREATE INDEX companies_user_name_idx
    ON companies (user_id, lower(name));


CREATE TABLE projects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT,
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('planned', 'active', 'paused', 'completed', 'archived')),
    repository_url TEXT,
    live_url TEXT,
    started_at DATE,
    target_date DATE,
    completed_at TIMESTAMPTZ,
    tags TEXT[] NOT NULL DEFAULT '{}',
    version INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    archived_at TIMESTAMPTZ,
    UNIQUE (id, user_id)
);


-- +goose Down

DROP TABLE IF EXISTS projects;

DROP INDEX IF EXISTS companies_user_name_idx;
DROP TABLE IF EXISTS companies;
