
-- name: GetDashboardSummary :one
SELECT
    (
        SELECT count(*)
        FROM applications
        WHERE user_id = owner.id
          AND archived_at IS NULL
    )::bigint AS total_applications,

    (
        SELECT count(*) FILTER (WHERE status = 'saved')
        FROM applications
        WHERE user_id = owner.id
          AND archived_at IS NULL
    )::bigint AS applications_saved,

    (
        SELECT count(*) FILTER (WHERE status = 'preparing')
        FROM applications
        WHERE user_id = owner.id
          AND archived_at IS NULL
    )::bigint AS applications_preparing,

    (
        SELECT count(*) FILTER (WHERE status = 'applied')
        FROM applications
        WHERE user_id = owner.id
          AND archived_at IS NULL
    )::bigint AS applications_applied,

    (
        SELECT count(*) FILTER (WHERE status = 'assessment')
        FROM applications
        WHERE user_id = owner.id
          AND archived_at IS NULL
    )::bigint AS applications_assessment,

    (
        SELECT count(*) FILTER (WHERE status = 'interview')
        FROM applications
        WHERE user_id = owner.id
          AND archived_at IS NULL
    )::bigint AS applications_interview,

    (
        SELECT count(*) FILTER (WHERE status = 'offer')
        FROM applications
        WHERE user_id = owner.id
          AND archived_at IS NULL
    )::bigint AS applications_offer,

    (
        SELECT count(*) FILTER (WHERE status = 'rejected')
        FROM applications
        WHERE user_id = owner.id
          AND archived_at IS NULL
    )::bigint AS applications_rejected,

    (
        SELECT count(*) FILTER (WHERE status = 'withdrawn')
        FROM applications
        WHERE user_id = owner.id
          AND archived_at IS NULL
    )::bigint AS applications_withdrawn,

    (
        SELECT count(*)
        FROM tasks
        WHERE user_id = owner.id
          AND archived_at IS NULL
          AND status IN ('todo', 'in_progress')
    )::bigint AS open_tasks,

    (
        SELECT count(*)
        FROM tasks
        WHERE user_id = owner.id
          AND archived_at IS NULL
          AND status IN ('todo', 'in_progress')
          AND due_at < now()
    )::bigint AS overdue_tasks,

    (
        SELECT count(*)
        FROM tasks
        WHERE user_id = owner.id
          AND archived_at IS NULL
          AND status IN ('todo', 'in_progress')
          AND due_at >= (
              date_trunc('day', now() AT TIME ZONE owner.timezone)
              AT TIME ZONE owner.timezone
          )
          AND due_at < (
              (date_trunc('day', now() AT TIME ZONE owner.timezone) + interval '1 day')
              AT TIME ZONE owner.timezone
          )
    )::bigint AS tasks_due_today,

    (
        SELECT count(*)
        FROM tasks
        WHERE user_id = owner.id
          AND archived_at IS NULL
          AND status = 'done'
          AND completed_at >= (
              date_trunc('week', now() AT TIME ZONE owner.timezone)
              AT TIME ZONE owner.timezone
          )
          AND completed_at < now()
    )::bigint AS tasks_completed_this_week,

    (
        SELECT count(*)
        FROM projects
        WHERE user_id = owner.id
          AND archived_at IS NULL
          AND status = 'active'
    )::bigint AS active_projects,

    (
        SELECT count(*)
        FROM activities
        WHERE user_id = owner.id
          AND occurred_at >= (
              date_trunc('week', now() AT TIME ZONE owner.timezone)
              AT TIME ZONE owner.timezone
          )
          AND occurred_at < now()
    )::bigint AS activities_this_week,

    (
        SELECT COALESCE(sum(duration_minutes), 0)
        FROM activities
        WHERE user_id = owner.id
          AND occurred_at >= (
              date_trunc('week', now() AT TIME ZONE owner.timezone)
              AT TIME ZONE owner.timezone
          )
          AND occurred_at < now()
    )::bigint AS activity_minutes_this_week,

    (
        SELECT count(*)
        FROM reminders
        WHERE user_id = owner.id
          AND status IN ('pending', 'processing')
          AND remind_at >= now()
    )::bigint AS upcoming_reminders

FROM users AS owner
WHERE owner.id = sqlc.arg(user_id);


-- name: ListDashboardUpcomingReminders :many
SELECT
    reminder.id,
    reminder.task_id,
    reminder.application_id,
    reminder.remind_at,
    reminder.channel,
    reminder.status,
    COALESCE(task.title, application.role_title, 'Reminder')::text AS title
FROM reminders AS reminder
LEFT JOIN tasks AS task
    ON task.id = reminder.task_id
   AND task.user_id = reminder.user_id
LEFT JOIN applications AS application
    ON application.id = reminder.application_id
   AND application.user_id = reminder.user_id
WHERE reminder.user_id = sqlc.arg(user_id)
  AND reminder.status IN ('pending', 'processing')
  AND reminder.remind_at >= now()
ORDER BY reminder.remind_at ASC, reminder.created_at ASC
LIMIT LEAST(GREATEST(sqlc.arg(page_limit)::int, 1), 20);


-- name: ListDashboardRecentActivities :many
SELECT *
FROM activities
WHERE user_id = sqlc.arg(user_id)
ORDER BY occurred_at DESC, created_at DESC
LIMIT LEAST(GREATEST(sqlc.arg(page_limit)::int, 1), 20);


-- name: ListAgendaItems :many
WITH agenda_items AS (
    SELECT
        'task'::text AS item_type,
        task.id,
        task.title,
        COALESCE(NULLIF(task.description, ''), '')::text AS description,
        task.due_at AS scheduled_at,
        task.status::text AS status,
        task.application_id,
        task.id AS task_id,
        task.project_id,
        NULL::text AS event_type,
        NULL::text AS reminder_channel
    FROM tasks AS task
    WHERE task.user_id = sqlc.arg(user_id)
      AND task.archived_at IS NULL
      AND task.due_at IS NOT NULL
      AND task.status NOT IN ('done', 'cancelled')

    UNION ALL

    SELECT
        'reminder'::text AS item_type,
        reminder.id,
        COALESCE(task.title, application.role_title, 'Reminder')::text AS title,
        ''::text AS description,
        reminder.remind_at AS scheduled_at,
        reminder.status::text AS status,
        reminder.application_id,
        reminder.task_id,
        task.project_id,
        NULL::text AS event_type,
        reminder.channel::text AS reminder_channel
    FROM reminders AS reminder
    LEFT JOIN tasks AS task
        ON task.id = reminder.task_id
       AND task.user_id = reminder.user_id
       AND task.archived_at IS NULL
    LEFT JOIN applications AS application
        ON application.id = reminder.application_id
       AND application.user_id = reminder.user_id
       AND application.archived_at IS NULL
    WHERE reminder.user_id = sqlc.arg(user_id)
      AND reminder.status IN ('pending', 'processing')

    UNION ALL

    SELECT
        'application_event'::text AS item_type,
        event.id,
        application.role_title::text AS title,
        COALESCE(event.description, '')::text AS description,
        event.occurred_at AS scheduled_at,
        COALESCE(event.to_status::text, '')::text AS status,
        event.occurred_at AS scheduled_at,
        event.to_status::text AS status,
        event.application_id,
        NULL::uuid AS task_id,
        NULL::uuid AS project_id,
        event.event_type::text AS event_type,
        NULL::text AS reminder_channel
    FROM application_events AS event
    JOIN applications AS application
        ON application.id = event.application_id
       AND application.user_id = event.user_id
       AND application.archived_at IS NULL
    WHERE event.user_id = sqlc.arg(user_id)
)
SELECT *
FROM agenda_items
WHERE (
    sqlc.narg(from_time)::timestamptz IS NULL
    OR scheduled_at >= sqlc.narg(from_time)::timestamptz
)
AND (
    sqlc.narg(to_time)::timestamptz IS NULL
    OR scheduled_at <= sqlc.narg(to_time)::timestamptz
)
ORDER BY scheduled_at ASC, item_type ASC, id ASC
LIMIT LEAST(GREATEST(sqlc.arg(page_limit)::int, 1), 100)
OFFSET GREATEST(sqlc.arg(page_offset)::int, 0);


-- name: CountAgendaItems :one
WITH agenda_items AS (
    SELECT task.due_at AS scheduled_at
    FROM tasks AS task
    WHERE task.user_id = sqlc.arg(user_id)
      AND task.archived_at IS NULL
      AND task.due_at IS NOT NULL
      AND task.status NOT IN ('done', 'cancelled')

    UNION ALL

    SELECT reminder.remind_at AS scheduled_at
    FROM reminders AS reminder
    WHERE reminder.user_id = sqlc.arg(user_id)
      AND reminder.status IN ('pending', 'processing')

    UNION ALL

    SELECT event.occurred_at AS scheduled_at
    FROM application_events AS event
    JOIN applications AS application
        ON application.id = event.application_id
       AND application.user_id = event.user_id
       AND application.archived_at IS NULL
    WHERE event.user_id = sqlc.arg(user_id)
)
SELECT count(*)::bigint
FROM agenda_items
WHERE (
    sqlc.narg(from_time)::timestamptz IS NULL
    OR scheduled_at >= sqlc.narg(from_time)::timestamptz
)
AND (
    sqlc.narg(to_time)::timestamptz IS NULL
    OR scheduled_at <= sqlc.narg(to_time)::timestamptz
);
