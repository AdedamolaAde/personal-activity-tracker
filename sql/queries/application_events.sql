-- name: ListApplicationEvents :many
SELECT *
FROM application_events
WHERE application_id = sqlc.arg(application_id)
  AND user_id = sqlc.arg(user_id)
ORDER BY occurred_at ASC, created_at ASC, id ASC;

-- name: CreateApplicationEvent :one
INSERT INTO application_events (
    user_id,
    application_id,
    event_type,
    description,
    occurred_at
)
SELECT
    sqlc.arg(user_id),
    application.id,
    sqlc.arg(event_type),
    sqlc.narg(description),
    COALESCE(sqlc.narg(occurred_at)::timestamptz, now())
FROM applications AS application
WHERE application.id = sqlc.arg(application_id)
  AND application.user_id = sqlc.arg(user_id)
  AND application.archived_at IS NULL
RETURNING *;
