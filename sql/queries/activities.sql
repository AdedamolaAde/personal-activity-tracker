-- name: CreateActivity :one
INSERT INTO activities (
    user_id,
    application_id,
    company_id,
    project_id,
    task_id,
    title,
    description,
    activity_type,
    duration_minutes,
    source,
    occurred_at,
    tags
)
VALUES (
    sqlc.arg(user_id),
    sqlc.narg(application_id),
    sqlc.narg(company_id),
    sqlc.narg(project_id),
    sqlc.narg(task_id),
    sqlc.arg(title),
    sqlc.narg(description),
    COALESCE(sqlc.narg(activity_type)::text, 'other'),
    sqlc.narg(duration_minutes),
    COALESCE(sqlc.narg(source)::text, 'manual'),
    COALESCE(sqlc.narg(occurred_at)::timestamptz, now()),
    COALESCE(sqlc.narg(tags)::text[], '{}'::text[])
)
RETURNING *;


-- name: CountActivities :one
SELECT count(*)
FROM activities
WHERE user_id = sqlc.arg(user_id)
  AND (
      sqlc.narg(activity_type)::text IS NULL
      OR activity_type = sqlc.narg(activity_type)::text
  )
  AND (
      sqlc.narg(source)::text IS NULL
      OR source = sqlc.narg(source)::text
  )
  AND (
      sqlc.narg(application_id)::uuid IS NULL
      OR application_id = sqlc.narg(application_id)::uuid
  )
  AND (
      sqlc.narg(task_id)::uuid IS NULL
      OR task_id = sqlc.narg(task_id)::uuid
  )
  AND (
      sqlc.narg(occurred_from)::timestamptz IS NULL
      OR occurred_at >= sqlc.narg(occurred_from)::timestamptz
  )
  AND (
      sqlc.narg(occurred_to)::timestamptz IS NULL
      OR occurred_at <= sqlc.narg(occurred_to)::timestamptz
  );


-- name: GetActivityByID :one
SELECT *
FROM activities
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
LIMIT 1;


-- name: ListActivities :many
SELECT *
FROM activities
WHERE user_id = sqlc.arg(user_id)
  AND (
      sqlc.narg(activity_type)::text IS NULL
      OR activity_type = sqlc.narg(activity_type)::text
  )
  AND (
      sqlc.narg(source)::text IS NULL
      OR source = sqlc.narg(source)::text
  )
  AND (
      sqlc.narg(application_id)::uuid IS NULL
      OR application_id = sqlc.narg(application_id)::uuid
  )
  AND (
      sqlc.narg(task_id)::uuid IS NULL
      OR task_id = sqlc.narg(task_id)::uuid
  )
  AND (
      sqlc.narg(occurred_from)::timestamptz IS NULL
      OR occurred_at >= sqlc.narg(occurred_from)::timestamptz
  )
  AND (
      sqlc.narg(occurred_to)::timestamptz IS NULL
      OR occurred_at <= sqlc.narg(occurred_to)::timestamptz
  )
ORDER BY occurred_at DESC
LIMIT LEAST(GREATEST(sqlc.arg(page_limit)::int, 1), 100)
OFFSET GREATEST(sqlc.arg(page_offset)::int, 0);
