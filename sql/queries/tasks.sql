-- name: CreateTask :one
WITH new_task AS (
    INSERT INTO tasks (
        user_id,
        project_id,
        application_id,
        title,
        description,
        status,
        priority,
        due_at
    )
    VALUES (
        sqlc.arg(user_id),
        sqlc.narg(project_id),
        sqlc.narg(application_id),
        sqlc.arg(title),
        COALESCE(sqlc.narg(description)::text, ''),
        COALESCE(sqlc.narg(status)::text, 'todo'),
        COALESCE(sqlc.narg(priority)::text, 'medium'),
        sqlc.narg(due_at)
    )
    RETURNING *
), new_reminders AS (
    INSERT INTO reminders (
        user_id,
        task_id,
        remind_at,
        deliver_after,
        channel
    )
    SELECT
        task.user_id,
        task.id,
        task.due_at - make_interval(mins => offsets.offset_minutes),
        task.due_at - make_interval(mins => offsets.offset_minutes),
        CASE
            WHEN owner.email_reminders
                AND sqlc.arg(email_delivery_enabled)::boolean
                THEN 'email'
            ELSE 'in_app'
        END
    FROM new_task AS task
    JOIN users AS owner ON owner.id = task.user_id
    CROSS JOIN LATERAL unnest(owner.reminder_offsets_minutes)
        AS offsets(offset_minutes)
    WHERE task.due_at IS NOT NULL
      AND task.due_at - make_interval(mins => offsets.offset_minutes) > now()
    ON CONFLICT DO NOTHING
    RETURNING id
)
SELECT * FROM new_task;


-- name: GetTaskByID :one
SELECT *
FROM tasks
WHERE id = sqlc.arg(id)
  AND user_id = sqlc.arg(user_id)
  AND archived_at IS NULL
LIMIT 1;


-- name: ListTasks :many
SELECT *
FROM tasks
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
      sqlc.narg(project_id)::uuid IS NULL
      OR project_id = sqlc.narg(project_id)::uuid
  )
  AND (
      sqlc.narg(application_id)::uuid IS NULL
      OR application_id = sqlc.narg(application_id)::uuid
  )
  AND (
      sqlc.narg(due_from)::timestamptz IS NULL
      OR due_at >= sqlc.narg(due_from)::timestamptz
  )
  AND (
      sqlc.narg(due_to)::timestamptz IS NULL
      OR due_at <= sqlc.narg(due_to)::timestamptz
  )
ORDER BY
    due_at ASC NULLS LAST,
    created_at DESC
LIMIT LEAST(GREATEST(sqlc.arg(page_limit)::int, 1), 100)
OFFSET GREATEST(sqlc.arg(page_offset)::int, 0);


-- name: CountTasks :one
SELECT count(*)
FROM tasks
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
      sqlc.narg(project_id)::uuid IS NULL
      OR project_id = sqlc.narg(project_id)::uuid
  )
  AND (
      sqlc.narg(application_id)::uuid IS NULL
      OR application_id = sqlc.narg(application_id)::uuid
  )
  AND (
      sqlc.narg(due_from)::timestamptz IS NULL
      OR due_at >= sqlc.narg(due_from)::timestamptz
  )
  AND (
      sqlc.narg(due_to)::timestamptz IS NULL
      OR due_at <= sqlc.narg(due_to)::timestamptz
  );


-- name: UpdateTask :one
WITH updated AS (
    UPDATE tasks
    SET
        project_id = sqlc.narg(project_id),
        application_id = sqlc.narg(application_id),
        title = sqlc.arg(title),
        description = sqlc.arg(description),
        status = sqlc.arg(status),
        priority = sqlc.arg(priority),
        due_at = sqlc.narg(due_at),
        started_at = sqlc.narg(started_at),
        completed_at = CASE
            WHEN sqlc.narg(completed_at)::timestamptz IS NOT NULL
                THEN sqlc.narg(completed_at)::timestamptz
            WHEN sqlc.arg(status)::text = 'done'
                THEN COALESCE(completed_at, now())
            ELSE NULL
        END,
        version = version + 1,
        updated_at = now()
    WHERE tasks.id = sqlc.arg(id)
      AND tasks.user_id = sqlc.arg(user_id)
      AND tasks.version = sqlc.arg(version)
      AND tasks.archived_at IS NULL
    RETURNING *
), completion_activity AS (
    INSERT INTO activities (
        user_id,
        application_id,
        project_id,
        task_id,
        title,
        description,
        activity_type,
        source,
        occurred_at
    )
    SELECT
        user_id,
        application_id,
        project_id,
        id,
        'Completed task: ' || title,
        NULLIF(description, ''),
        'project_work',
        'task_completion',
        COALESCE(completed_at, now())
    FROM updated
    WHERE status = 'done'
    ON CONFLICT DO NOTHING
    RETURNING id
), cancelled_reminders AS (
    UPDATE reminders
    SET status = 'cancelled',
        locked_at = NULL
    FROM updated
    WHERE reminders.task_id = updated.id
      AND reminders.user_id = updated.user_id
      AND reminders.status = 'pending'
      AND (
          updated.status IN ('done', 'cancelled')
          OR updated.due_at IS NULL
          OR NOT EXISTS (
              SELECT 1
              FROM users AS owner
              CROSS JOIN LATERAL unnest(owner.reminder_offsets_minutes)
                  AS offsets(offset_minutes)
              WHERE owner.id = updated.user_id
                AND updated.due_at - make_interval(mins => offsets.offset_minutes) > now()
                AND reminders.remind_at = updated.due_at - make_interval(mins => offsets.offset_minutes)
                AND reminders.channel = CASE
                    WHEN owner.email_reminders
                        AND sqlc.arg(email_delivery_enabled)::boolean
                        THEN 'email'
                    ELSE 'in_app'
                END
          )
      )
    RETURNING reminders.id
), new_reminders AS (
    INSERT INTO reminders (
        user_id,
        task_id,
        remind_at,
        deliver_after,
        channel
    )
    SELECT
        task.user_id,
        task.id,
        task.due_at - make_interval(mins => offsets.offset_minutes),
        task.due_at - make_interval(mins => offsets.offset_minutes),
        CASE
            WHEN owner.email_reminders
                AND sqlc.arg(email_delivery_enabled)::boolean
                THEN 'email'
            ELSE 'in_app'
        END
    FROM updated AS task
    JOIN users AS owner ON owner.id = task.user_id
    CROSS JOIN LATERAL unnest(owner.reminder_offsets_minutes)
        AS offsets(offset_minutes)
    WHERE task.due_at IS NOT NULL
      AND task.status NOT IN ('done', 'cancelled')
      AND task.due_at - make_interval(mins => offsets.offset_minutes) > now()
    ON CONFLICT DO NOTHING
    RETURNING id
)
SELECT * FROM updated;


-- name: ArchiveTask :one
WITH archived AS (
    UPDATE tasks
    SET
        archived_at = now(),
        updated_at = now(),
        version = version + 1
    WHERE tasks.id = sqlc.arg(id)
      AND tasks.user_id = sqlc.arg(user_id)
      AND tasks.archived_at IS NULL
    RETURNING *
), cancelled_reminders AS (
    UPDATE reminders
    SET status = 'cancelled',
        locked_at = NULL
    FROM archived
    WHERE reminders.task_id = archived.id
      AND reminders.user_id = archived.user_id
      AND reminders.status = 'pending'
    RETURNING reminders.id
)
SELECT count(*)::bigint FROM archived;
