
-- +goose Up

CREATE TABLE tasks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    project_id UUID,
    application_id UUID,

    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',

    status TEXT NOT NULL DEFAULT 'todo'
        CHECK (status IN ('todo', 'in_progress', 'done', 'cancelled')),

    priority TEXT NOT NULL DEFAULT 'medium'
        CHECK (priority IN ('low', 'medium', 'high', 'urgent')),

    due_at TIMESTAMPTZ,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,

    version INTEGER NOT NULL DEFAULT 1,

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    archived_at TIMESTAMPTZ,

    UNIQUE (id, user_id),

    CONSTRAINT tasks_project_fk
        FOREIGN KEY (project_id, user_id)
        REFERENCES projects (id, user_id)
        ON DELETE SET NULL (project_id),

    CONSTRAINT tasks_application_fk
        FOREIGN KEY (application_id, user_id)
        REFERENCES applications (id, user_id)
        ON DELETE SET NULL (application_id)
);

CREATE INDEX tasks_user_status_idx
    ON tasks (user_id, status)
    WHERE archived_at IS NULL;

CREATE INDEX tasks_project_idx
    ON tasks (project_id)
    WHERE project_id IS NOT NULL;

CREATE INDEX tasks_application_idx
    ON tasks (application_id)
    WHERE application_id IS NOT NULL;

CREATE INDEX tasks_due_idx
    ON tasks (user_id, due_at)
    WHERE due_at IS NOT NULL AND archived_at IS NULL;


-- +goose Down

DROP TABLE IF EXISTS tasks;
