-- name: CreateCompany :one
INSERT INTO companies (
    user_id,
    name,
    website_url,
    careers_url,
    linkedin_url,
    industry,
    location,
    notes,
    tags,
    watch_status
)
VALUES (
    sqlc.arg(user_id),
    sqlc.arg(name),
    sqlc.narg(website_url),
    sqlc.narg(careers_url),
    sqlc.narg(linkedin_url),
    sqlc.narg(industry),
    sqlc.narg(location),
    COALESCE(sqlc.narg(notes)::text, ''),
    COALESCE(sqlc.narg(tags)::text[], '{}'::text[]),
    COALESCE(sqlc.narg(watch_status)::text, 'watching')
)
RETURNING *;


-- name: GetCompanyByID :one
SELECT *
FROM companies
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND archived_at IS NULL
LIMIT 1;


-- name: ListCompanies :many
SELECT *
FROM companies
WHERE user_id = sqlc.arg(user_id)
  AND archived_at IS NULL
  AND (
      sqlc.narg(watch_status)::text IS NULL
      OR watch_status = sqlc.narg(watch_status)::text
  )
  AND (
      sqlc.narg(tag)::text IS NULL
      OR sqlc.narg(tag)::text = ANY(tags)
  )
  AND (
      sqlc.narg(search_query)::text IS NULL
      OR name ILIKE '%' || sqlc.narg(search_query)::text || '%'
  )
ORDER BY lower(name), created_at DESC
LIMIT LEAST(GREATEST(sqlc.arg(page_limit)::int, 1), 100)
OFFSET GREATEST(sqlc.arg(page_offset)::int, 0);


-- name: CountCompanies :one
SELECT count(*)
FROM companies
WHERE user_id = sqlc.arg(user_id)
  AND archived_at IS NULL
  AND (
      sqlc.narg(watch_status)::text IS NULL
      OR watch_status = sqlc.narg(watch_status)::text
  )
  AND (
      sqlc.narg(tag)::text IS NULL
      OR sqlc.narg(tag)::text = ANY(tags)
  )
  AND (
      sqlc.narg(search_query)::text IS NULL
      OR name ILIKE '%' || sqlc.narg(search_query)::text || '%'
  );


-- name: UpdateCompany :one
UPDATE companies
SET
    name = sqlc.arg(name),
    website_url = sqlc.narg(website_url),
    careers_url = sqlc.narg(careers_url),
    linkedin_url = sqlc.narg(linkedin_url),
    industry = sqlc.narg(industry),
    location = sqlc.narg(location),
    notes = sqlc.arg(notes),
    tags = sqlc.arg(tags),
    watch_status = sqlc.arg(watch_status),
    version = version + 1,
    updated_at = now()
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND version = sqlc.arg(version)
  AND archived_at IS NULL
RETURNING *;


-- name: ArchiveCompany :execrows
UPDATE companies
SET
    archived_at = now(),
    watch_status = 'archived',
    updated_at = now(),
    version = version + 1
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND archived_at IS NULL;
