
-- +goose Up

CREATE TABLE applications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    company_id UUID,
    role_title TEXT NOT NULL,
    employment_type TEXT,
    work_mode TEXT CHECK (work_mode IN ('remote', 'hybrid', 'onsite', 'unknown')),
    location TEXT,
    job_url TEXT,
    source TEXT,
    status TEXT NOT NULL DEFAULT 'saved'
        CHECK (status IN (
            'saved', 'preparing', 'applied', 'assessment',
            'interview', 'offer', 'rejected', 'withdrawn', 'archived'
        )),
    priority TEXT NOT NULL DEFAULT 'medium'
        CHECK (priority IN ('low', 'medium', 'high', 'urgent')),
    date_saved TIMESTAMPTZ NOT NULL DEFAULT now(),
    deadline_at TIMESTAMPTZ,
    applied_at TIMESTAMPTZ,
    next_follow_up_at TIMESTAMPTZ,
    contact_name TEXT,
    contact_email TEXT,
    notes TEXT NOT NULL DEFAULT '',
    tags TEXT[] NOT NULL DEFAULT '{}',
    metadata JSONB NOT NULL DEFAULT '{}',
    search TSVECTOR GENERATED ALWAYS AS (
        to_tsvector(
            'simple',
            coalesce(role_title, '') || ' ' ||
            coalesce(location, '') || ' ' ||
            coalesce(notes, '')
        )
    ) STORED,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    archived_at TIMESTAMPTZ,
    UNIQUE (id, user_id),
    CONSTRAINT applications_company_fk
        FOREIGN KEY (company_id, user_id)
        REFERENCES companies (id, user_id)
        ON DELETE SET NULL (company_id)
);

CREATE INDEX applications_status_idx
    ON applications (user_id, status)
    WHERE archived_at IS NULL;

CREATE INDEX applications_deadline_idx
    ON applications (user_id, deadline_at)
    WHERE deadline_at IS NOT NULL AND archived_at IS NULL;

CREATE INDEX applications_search_idx
    ON applications USING GIN (search);

CREATE INDEX applications_tags_idx
    ON applications USING GIN (tags);

CREATE UNIQUE INDEX applications_job_url_idx
    ON applications (user_id, job_url)
    WHERE job_url IS NOT NULL AND archived_at IS NULL;


-- +goose Down

DROP TABLE IF EXISTS applications;
