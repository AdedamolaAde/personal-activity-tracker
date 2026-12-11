-- name: CreateApplication :one
WITH new_application AS (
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
    RETURNING *
), new_event AS (
    INSERT INTO application_events (
        user_id,
        application_id,
        event_type,
        to_status
    )
    SELECT
        user_id,
        id,
        'created',
        status
    FROM new_application
    RETURNING id
), new_reminders AS (
    INSERT INTO reminders (
        user_id,
        application_id,
        remind_at,
        deliver_after,
        channel
    )
    SELECT
        application.user_id,
        application.id,
        application.deadline_at - make_interval(mins => offsets.offset_minutes),
        application.deadline_at - make_interval(mins => offsets.offset_minutes),
        CASE
            WHEN owner.email_reminders
                AND sqlc.arg(email_delivery_enabled)::boolean
                THEN 'email'
            ELSE 'in_app'
        END
    FROM new_application AS application
    JOIN users AS owner ON owner.id = application.user_id
    CROSS JOIN LATERAL unnest(owner.reminder_offsets_minutes)
        AS offsets(offset_minutes)
    WHERE application.deadline_at IS NOT NULL
      AND application.deadline_at - make_interval(mins => offsets.offset_minutes) > now()
    ON CONFLICT DO NOTHING
    RETURNING id
)
SELECT * FROM new_application;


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


-- name: CountApplications :one
SELECT count(*)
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
  );


-- name: UpdateApplication :one
WITH previous AS (
    SELECT status, deadline_at
    FROM applications
    WHERE applications.id = sqlc.arg(id)
      AND applications.user_id = sqlc.arg(user_id)
      AND applications.version = sqlc.arg(version)
      AND applications.archived_at IS NULL
), updated AS (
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
        applied_at = COALESCE(
            sqlc.narg(applied_at)::timestamptz,
            CASE
                WHEN sqlc.arg(status)::text = 'applied' AND applied_at IS NULL
                THEN now()
                ELSE applied_at
            END
        ),
        next_follow_up_at = sqlc.narg(next_follow_up_at),
        contact_name = sqlc.narg(contact_name),
        contact_email = sqlc.narg(contact_email),
        notes = sqlc.arg(notes),
        tags = sqlc.arg(tags),
        metadata = sqlc.arg(metadata),
        version = version + 1,
        updated_at = now()
    WHERE applications.id = sqlc.arg(id)
      AND applications.user_id = sqlc.arg(user_id)
      AND applications.version = sqlc.arg(version)
      AND applications.archived_at IS NULL
    RETURNING *
), status_event AS (
    INSERT INTO application_events (
        user_id,
        application_id,
        event_type,
        from_status,
        to_status
    )
    SELECT
        updated.user_id,
        updated.id,
        'status_changed',
        previous.status,
        updated.status
    FROM updated
    CROSS JOIN previous
    WHERE previous.status IS DISTINCT FROM updated.status
    RETURNING id
), cancelled_reminders AS (
    UPDATE reminders
    SET status = 'cancelled',
        locked_at = NULL
    FROM updated
    WHERE reminders.application_id = updated.id
      AND reminders.user_id = updated.user_id
      AND reminders.status = 'pending'
      AND (
          updated.status IN ('rejected', 'withdrawn', 'archived')
          OR updated.deadline_at IS NULL
          OR NOT EXISTS (
              SELECT 1
              FROM users AS owner
              CROSS JOIN LATERAL unnest(owner.reminder_offsets_minutes)
                  AS offsets(offset_minutes)
              WHERE owner.id = updated.user_id
                AND updated.deadline_at - make_interval(mins => offsets.offset_minutes) > now()
                AND reminders.remind_at = updated.deadline_at - make_interval(mins => offsets.offset_minutes)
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
        application_id,
        remind_at,
        deliver_after,
        channel
    )
    SELECT
        application.user_id,
        application.id,
        application.deadline_at - make_interval(mins => offsets.offset_minutes),
        application.deadline_at - make_interval(mins => offsets.offset_minutes),
        CASE
            WHEN owner.email_reminders
                AND sqlc.arg(email_delivery_enabled)::boolean
                THEN 'email'
            ELSE 'in_app'
        END
    FROM updated AS application
    JOIN users AS owner ON owner.id = application.user_id
    CROSS JOIN LATERAL unnest(owner.reminder_offsets_minutes)
        AS offsets(offset_minutes)
    WHERE application.deadline_at IS NOT NULL
      AND application.status NOT IN ('rejected', 'withdrawn', 'archived')
      AND application.deadline_at - make_interval(mins => offsets.offset_minutes) > now()
    ON CONFLICT DO NOTHING
    RETURNING id
)
SELECT * FROM updated;


-- name: ArchiveApplication :one
WITH archived AS (
    UPDATE applications
    SET
        archived_at = now(),
        updated_at = now(),
        version = version + 1
    WHERE applications.id = sqlc.arg(id)
      AND applications.user_id = sqlc.arg(user_id)
      AND applications.archived_at IS NULL
    RETURNING *
), cancelled_reminders AS (
    UPDATE reminders
    SET status = 'cancelled',
        locked_at = NULL
    FROM archived
    WHERE reminders.application_id = archived.id
      AND reminders.user_id = archived.user_id
      AND reminders.status = 'pending'
    RETURNING reminders.id
)
SELECT count(*)::bigint FROM archived;
