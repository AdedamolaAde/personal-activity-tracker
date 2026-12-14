-- name: GetIdempotencyKey :one
SELECT *
FROM idempotency_keys
WHERE user_id = sqlc.arg(user_id)
  AND key = sqlc.arg(key)
LIMIT 1;

-- name: CreateIdempotencyKey :exec
INSERT INTO idempotency_keys (
    user_id,
    key,
    request_hash,
    response_status,
    response_body,
    created_at
)
VALUES (
    sqlc.arg(user_id),
    sqlc.arg(key),
    sqlc.arg(request_hash),
    sqlc.narg(response_status),
    sqlc.narg(response_body)::jsonb,
    sqlc.arg(created_at)
);

-- name: DeleteExpiredIdempotencyKeys :exec
DELETE FROM idempotency_keys
WHERE created_at < sqlc.arg(cutoff);
