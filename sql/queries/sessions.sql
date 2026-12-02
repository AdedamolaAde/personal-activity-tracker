-- name: CreateSession :one
INSERT INTO sessions (
    user_id,
    token_hash,
    expires_at
)
VALUES (
    $1,
    $2,
    $3
)
RETURNING
    id,
    user_id,
    token_hash,
    expires_at,
    created_at,
    last_used_at;


-- name: GetSessionByTokenHash :one
SELECT
    id,
    user_id,
    token_hash,
    expires_at,
    created_at,
    last_used_at
FROM sessions
WHERE token_hash = $1
LIMIT 1;


-- name: DeleteSession :exec
DELETE FROM sessions
WHERE id = $1;


-- name: UpdateSessionLastUsed :exec
UPDATE sessions
SET last_used_at = now()
WHERE id = $1;
