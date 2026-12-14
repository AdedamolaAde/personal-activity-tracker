-- name: GetFunnel :many
SELECT
    status,
    count(*)::bigint AS count
FROM applications
WHERE user_id = sqlc.arg(user_id)
  AND archived_at IS NULL
GROUP BY status
ORDER BY count DESC, status ASC;


-- name: GetHeatmap :many
SELECT
    date_trunc('day', occurred_at)::date AS day,
    count(*)::bigint AS activity_count
FROM activities
WHERE user_id = sqlc.arg(user_id)
  AND occurred_at >= sqlc.narg(from_date)
  AND occurred_at < sqlc.narg(to_date)::timestamptz + interval '1 day'
GROUP BY date_trunc('day', occurred_at)
ORDER BY day ASC;


-- name: GetTimeInStage :many
WITH transitions AS (
    SELECT
        to_status AS status,
        occurred_at AS entered_at,
        LEAD(occurred_at) OVER (
            PARTITION BY application_id
            ORDER BY occurred_at ASC, created_at ASC, id ASC
        ) AS exited_at
    FROM application_events
    WHERE user_id = sqlc.arg(user_id)
      AND event_type = 'status_changed'
      AND to_status IS NOT NULL
)
SELECT
    status,
    count(*)::bigint AS transitions,
    COALESCE(
        round(avg(EXTRACT(EPOCH FROM (exited_at - entered_at))) / 86400.0, 2),
        0
    )::float8 AS avg_days
FROM transitions
WHERE exited_at IS NOT NULL
GROUP BY status
ORDER BY avg_days DESC, status ASC;


-- name: GetStreaks :many
WITH all_activity_days AS (
    SELECT DISTINCT date_trunc('day', occurred_at)::date AS day
    FROM activities
    WHERE activities.user_id = sqlc.arg(user_id)
    UNION
    SELECT DISTINCT date_trunc('day', occurred_at)::date AS day
    FROM application_events
    WHERE application_events.user_id = sqlc.arg(user_id)
),
numbered_days AS (
    SELECT
        day,
        ROW_NUMBER() OVER (ORDER BY day ASC) AS rn
    FROM all_activity_days
),
grouped AS (
    SELECT
        day,
        rn,
        (day - rn::int) AS grp
    FROM numbered_days
),
streaks AS (
    SELECT
        count(*)::bigint AS length,
        min(day)::date AS start_date,
        max(day)::date AS end_date
    FROM grouped
    GROUP BY grp
)
SELECT length, start_date, end_date
FROM streaks
ORDER BY length DESC, start_date DESC
LIMIT 10;
