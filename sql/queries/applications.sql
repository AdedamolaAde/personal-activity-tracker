-- name: CreateApplication :one
INSERT INTO applications (
    user_id,
    company_id,
    role_title,
    employment_type,
    work_mode,
    location,
    job_url,
    source,
    status,
    priority,
    deadline_at,
    applied_at,
    next_follow_up_at,
    contact_name,
    contact_email,
    notes,
    tags,
    metadata
)
VALUES (
    sqlc.arg(user_id),
    sqlc.narg(company_id),
    sqlc.arg(role_title),
    sqlc.narg(employment_type),
    sqlc.narg(work_mode),
    sqlc.narg(location),
    sqlc.narg(job_url),
    sqlc.narg(source),
    COALESCE(sqlc.narg(status)::text, 'saved'),
    COALESCE(sqlc.narg(priority)::text, 'medium'),
    sqlc.narg(deadline_at),
    sqlc.narg(applied_at),
    sqlc.narg(next_follow_up_at),
    sqlc.narg(contact_name),
    sqlc.narg(contact_email),
    COALESCE(sqlc.narg(notes)::text, ''),
    COALESCE(sqlc.narg(tags)::text[], '{}'::text[]),
    COALESCE(sqlc.narg(metadata)::jsonb, '{}'::jsonb)
)
RETURNING *;


-- name: GetApplicationByID :one
SELECT *
FROM applications
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND archived_at IS NULL
LIMIT 1;


-- name: ListApplications :many
SELECT *
FROM applications
WHERE user_id = sqlc.arg(user_id)
  AND archived_at IS NULL
  AND (
      sqlc.narg(status)::text IS NULL
      OR status = sqlc.narg(status)::text
  )
  AND (
      sqlc.narg(priority)::text IS NULL
      OR priority = sqlc.narg(priority)::text
  )
  AND (
      sqlc.narg(company_id)::uuid IS NULL
      OR company_id = sqlc.narg(company_id)::uuid
  )
  AND (
      sqlc.narg(deadline_from)::timestamptz IS NULL
      OR deadline_at >= sqlc.narg(deadline_from)::timestamptz
  )
  AND (
      sqlc.narg(deadline_to)::timestamptz IS NULL
      OR deadline_at <= sqlc.narg(deadline_to)::timestamptz
  )
  AND (
      sqlc.narg(search_query)::text IS NULL
      OR search @@ plainto_tsquery('simple', sqlc.narg(search_query)::text)
  )
ORDER BY date_saved DESC, created_at DESC
LIMIT LEAST(GREATEST(sqlc.arg(page_limit)::int, 1), 100)
OFFSET GREATEST(sqlc.arg(page_offset)::int, 0);


-- name: UpdateApplication :one
UPDATE applications
SET
    company_id = sqlc.narg(company_id),
    role_title = sqlc.arg(role_title),
    employment_type = sqlc.narg(employment_type),
    work_mode = sqlc.narg(work_mode),
    location = sqlc.narg(location),
    job_url = sqlc.narg(job_url),
    source = sqlc.narg(source),
    status = sqlc.arg(status),
    priority = sqlc.arg(priority),
    deadline_at = sqlc.narg(deadline_at),
    applied_at = sqlc.narg(applied_at),
    next_follow_up_at = sqlc.narg(next_follow_up_at),
    contact_name = sqlc.narg(contact_name),
    contact_email = sqlc.narg(contact_email),
    notes = sqlc.arg(notes),
    tags = sqlc.arg(tags),
    metadata = sqlc.arg(metadata),
    version = version + 1,
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND version = sqlc.arg(version)
  AND archived_at IS NULL
RETURNING *;


-- name: ArchiveApplication :execrows
UPDATE applications
SET
    archived_at = now(),
    updated_at = now(),
    version = version + 1
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND archived_at IS NULL;
