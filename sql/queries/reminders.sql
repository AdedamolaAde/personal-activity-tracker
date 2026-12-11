-- name: CreateReminder :one
INSERT INTO reminders (
    user_id,
    task_id,
    application_id,
    remind_at,
    deliver_after,
    channel
)
VALUES (
    sqlc.arg(user_id),
    sqlc.narg(task_id),
    sqlc.narg(application_id),
    sqlc.arg(remind_at),
    sqlc.arg(deliver_after),
    COALESCE(sqlc.narg(channel)::text, 'in_app')
)
RETURNING *;


-- name: GetReminderByID :one
SELECT *
FROM reminders
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
LIMIT 1;


-- name: ListReminders :many
SELECT *
FROM reminders
WHERE user_id = sqlc.arg(user_id)
  AND (
      sqlc.narg(status)::text IS NULL
      OR status = sqlc.narg(status)::text
  )
  AND (
      sqlc.narg(channel)::text IS NULL
      OR channel = sqlc.narg(channel)::text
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
      sqlc.narg(unread)::boolean IS NULL
      OR (
          sqlc.narg(unread)::boolean = true
          AND status = 'sent'
          AND acknowledged_at IS NULL
      )
      OR (
          sqlc.narg(unread)::boolean = false
          AND (status <> 'sent' OR acknowledged_at IS NOT NULL)
      )
  )
  AND (
      sqlc.narg(remind_from)::timestamptz IS NULL
      OR remind_at >= sqlc.narg(remind_from)::timestamptz
  )
  AND (
      sqlc.narg(remind_to)::timestamptz IS NULL
      OR remind_at <= sqlc.narg(remind_to)::timestamptz
  )
ORDER BY remind_at ASC, created_at ASC
LIMIT LEAST(GREATEST(sqlc.arg(page_limit)::int, 1), 100)
OFFSET GREATEST(sqlc.arg(page_offset)::int, 0);


-- name: CountReminders :one
SELECT count(*)
FROM reminders
WHERE user_id = sqlc.arg(user_id)
  AND (
      sqlc.narg(status)::text IS NULL
      OR status = sqlc.narg(status)::text
  )
  AND (
      sqlc.narg(channel)::text IS NULL
      OR channel = sqlc.narg(channel)::text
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
      sqlc.narg(unread)::boolean IS NULL
      OR (
          sqlc.narg(unread)::boolean = true
          AND status = 'sent'
          AND acknowledged_at IS NULL
      )
      OR (
          sqlc.narg(unread)::boolean = false
          AND (status <> 'sent' OR acknowledged_at IS NOT NULL)
      )
  )
  AND (
      sqlc.narg(remind_from)::timestamptz IS NULL
      OR remind_at >= sqlc.narg(remind_from)::timestamptz
  )
  AND (
      sqlc.narg(remind_to)::timestamptz IS NULL
      OR remind_at <= sqlc.narg(remind_to)::timestamptz
  );


-- name: AcknowledgeReminder :one
UPDATE reminders
SET acknowledged_at = COALESCE(acknowledged_at, now())
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND status = 'sent'
RETURNING *;


-- name: CancelReminder :one
UPDATE reminders
SET status = 'cancelled',
    locked_at = NULL
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND status IN ('pending', 'processing')
RETURNING *;


-- name: ClaimDueReminders :many
UPDATE reminders
SET status = 'processing',
    locked_at = now(),
    attempts = attempts + 1
WHERE id IN (
    SELECT id
    FROM reminders
    WHERE status = 'pending'
      AND deliver_after <= now()
    ORDER BY deliver_after
    LIMIT sqlc.arg(batch_size)
    FOR UPDATE SKIP LOCKED
)
RETURNING *;


-- name: MarkReminderSent :execrows
UPDATE reminders
SET status = 'sent',
    sent_at = now(),
    locked_at = NULL,
    last_error = NULL
WHERE id = sqlc.arg(id)
  AND status = 'processing';


-- name: MarkReminderFailed :one
UPDATE reminders
SET status = CASE
        WHEN attempts >= 5 THEN 'failed'
        ELSE 'pending'
    END,
    deliver_after = CASE
        WHEN attempts >= 5 THEN deliver_after
        ELSE now() + (interval '1 minute' * power(2, attempts))
    END,
    locked_at = NULL,
    last_error = sqlc.arg(last_error)
WHERE id = sqlc.arg(id)
  AND status = 'processing'
RETURNING *;


-- name: RecoverStuckReminders :execrows
UPDATE reminders
SET status = 'pending',
    locked_at = NULL
WHERE status = 'processing'
  AND locked_at < now() - interval '10 minutes';


-- name: GetReminderQueueStats :one
SELECT
    count(*) FILTER (WHERE status = 'pending')::bigint AS pending_count,
    count(*) FILTER (WHERE status = 'processing')::bigint AS processing_count,
    COALESCE(
        EXTRACT(
            EPOCH FROM now() - min(deliver_after) FILTER (
                WHERE status = 'pending'
                  AND deliver_after <= now()
            )
        ),
        0
    )::double precision AS oldest_due_age_seconds
FROM reminders;

