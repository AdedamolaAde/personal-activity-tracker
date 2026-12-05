-- name: CreateAccessToken :one
INSERT INTO access_tokens (
    user_id,
    name,
    token_hash,
    scopes,
    expires_at
)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;


-- name: GetAccessTokenByHash :one
SELECT *
FROM access_tokens
WHERE token_hash = $1
LIMIT 1;


-- name: ListAccessTokensForUser :many
SELECT
    id,
    user_id,
    name,
    scopes,
    expires_at,
    revoked_at,
    last_used_at,
    created_at
FROM access_tokens
WHERE user_id = $1
ORDER BY created_at DESC;


-- name: RevokeAccessTokenForUser :execrows
UPDATE access_tokens
SET revoked_at = now()
WHERE id = $1
  AND user_id = $2
  AND revoked_at IS NULL;


-- name: UpdateAccessTokenLastUsed :exec
UPDATE access_tokens
SET last_used_at = now()
WHERE id = $1;