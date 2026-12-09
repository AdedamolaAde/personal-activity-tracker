-- name: GetUserByID :one
SELECT
    id,
    email,
    password_hash,
    display_name,
    timezone,
    email_reminders,
    reminder_offsets_minutes,
    created_at,
    updated_at
FROM users
WHERE id = $1
LIMIT 1;


-- name: GetUserByEmail :one
SELECT
    id,
    email,
    password_hash,
    display_name,
    timezone,
    email_reminders,
    reminder_offsets_minutes,
    created_at,
    updated_at
FROM users
WHERE lower(email) = lower(sqlc.arg(email))
LIMIT 1;



-- name: CreateUser :one
INSERT INTO users (
    email,
    password_hash,
    display_name
)
VALUES (
    $1,
    $2,
    $3
)
RETURNING
    id,
    email,
    password_hash,
    display_name,
    timezone,
    email_reminders,
    reminder_offsets_minutes,
    created_at,
    updated_at;


-- name: UpdateUserProfile :one
UPDATE users
SET display_name = COALESCE(sqlc.narg(display_name), display_name),
    timezone = COALESCE(sqlc.narg(timezone), timezone),
    email_reminders = COALESCE(sqlc.narg(email_reminders), email_reminders),
    reminder_offsets_minutes = COALESCE(
        sqlc.narg(reminder_offsets_minutes)::integer[],
        reminder_offsets_minutes
    ),
    updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING
    id,
    email,
    password_hash,
    display_name,
    timezone,
    email_reminders,
    reminder_offsets_minutes,
    created_at,
    updated_at;

