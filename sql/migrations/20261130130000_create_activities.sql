-- +goose Up

CREATE TABLE activities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,

    application_id UUID,
    company_id UUID,
    project_id UUID,
    task_id UUID,

    title TEXT NOT NULL,
    description TEXT,

    activity_type TEXT NOT NULL DEFAULT 'other'
        CHECK (activity_type IN (
            'application_submitted',
            'research',
            'outreach',
            'interview',
            'assessment',
            'learning',
            'project_work',
            'meeting',
            'admin',
            'other'
        )),

    duration_minutes INTEGER
        CHECK (duration_minutes IS NULL OR duration_minutes >= 0),

    source TEXT NOT NULL DEFAULT 'manual'
        CHECK (source IN ('manual', 'task_completion')),

    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    tags TEXT[] NOT NULL DEFAULT '{}',

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (id, user_id),

    CONSTRAINT activities_application_fk
        FOREIGN KEY (application_id, user_id)
        REFERENCES applications (id, user_id)
        ON DELETE SET NULL (application_id),

    CONSTRAINT activities_company_fk
        FOREIGN KEY (company_id, user_id)
        REFERENCES companies (id, user_id)
        ON DELETE SET NULL (company_id),

    CONSTRAINT activities_project_fk
        FOREIGN KEY (project_id, user_id)
        REFERENCES projects (id, user_id)
        ON DELETE SET NULL (project_id),

    CONSTRAINT activities_task_fk
        FOREIGN KEY (task_id, user_id)
        REFERENCES tasks (id, user_id)
        ON DELETE SET NULL (task_id)
);

CREATE INDEX activities_timeline_idx
    ON activities (user_id, occurred_at DESC);

CREATE UNIQUE INDEX activities_one_per_task_idx
    ON activities (task_id)
    WHERE source = 'task_completion';


-- +goose Down

DROP TABLE IF EXISTS activities;
