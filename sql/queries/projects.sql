-- name: CreateProject :one
INSERT INTO projects (
    user_id,
    name,
    description,
    status,
    repository_url,
    live_url,
    started_at,
    target_date,
    completed_at,
    tags
)
VALUES (
    sqlc.arg(user_id),
    sqlc.arg(name),
    sqlc.narg(description),
    COALESCE(sqlc.narg(status)::text, 'active'),
    sqlc.narg(repository_url),
    sqlc.narg(live_url),
    sqlc.narg(started_at)::date,
    sqlc.narg(target_date)::date,
    sqlc.narg(completed_at)::timestamptz,
    COALESCE(sqlc.narg(tags)::text[], '{}'::text[])
)
RETURNING *;


-- name: GetProjectByID :one
SELECT *
FROM projects
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND archived_at IS NULL
LIMIT 1;


-- name: ListProjects :many
SELECT *
FROM projects
WHERE user_id = sqlc.arg(user_id)
  AND archived_at IS NULL
  AND (
      sqlc.narg(status)::text IS NULL
      OR status = sqlc.narg(status)::text
  )
  AND (
      sqlc.narg(search_query)::text IS NULL
      OR name ILIKE '%' || sqlc.narg(search_query)::text || '%'
      OR COALESCE(description, '') ILIKE '%' || sqlc.narg(search_query)::text || '%'
  )
ORDER BY updated_at DESC, created_at DESC
LIMIT LEAST(GREATEST(sqlc.arg(page_limit)::int, 1), 100)
OFFSET GREATEST(sqlc.arg(page_offset)::int, 0);


-- name: CountProjects :one
SELECT count(*)
FROM projects
WHERE user_id = sqlc.arg(user_id)
  AND archived_at IS NULL
  AND (
      sqlc.narg(status)::text IS NULL
      OR status = sqlc.narg(status)::text
  )
  AND (
      sqlc.narg(search_query)::text IS NULL
      OR name ILIKE '%' || sqlc.narg(search_query)::text || '%'
      OR COALESCE(description, '') ILIKE '%' || sqlc.narg(search_query)::text || '%'
  );


-- name: UpdateProject :one
UPDATE projects
SET
    name = sqlc.arg(name),
    description = sqlc.narg(description),
    status = sqlc.arg(status),
    repository_url = sqlc.narg(repository_url),
    live_url = sqlc.narg(live_url),
    started_at = sqlc.narg(started_at)::date,
    target_date = sqlc.narg(target_date)::date,
    completed_at = CASE
        WHEN sqlc.arg(status)::text = 'completed'
            THEN COALESCE(
                sqlc.narg(completed_at)::timestamptz,
                completed_at,
                now()
            )
        ELSE sqlc.narg(completed_at)::timestamptz
    END,
    tags = sqlc.arg(tags),
    version = version + 1,
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND version = sqlc.arg(version)
  AND archived_at IS NULL
RETURNING *;


-- name: ArchiveProject :execrows
UPDATE projects
SET
    archived_at = now(),
    updated_at = now(),
    version = version + 1
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND archived_at IS NULL;
