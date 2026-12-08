package db_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/database"
	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openTrackerTestPool(t *testing.T) (context.Context, *pgxpool.Pool, *generateddb.Queries) {
	t.Helper()

	if os.Getenv("DATABASE_URL") == "" {
		t.Skip("DATABASE_URL not set; skipping integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)

	pool, err := database.NewPool(ctx)
	if err != nil {
		t.Fatalf("connect to database: %v", err)
	}
	t.Cleanup(pool.Close)

	return ctx, pool, generateddb.New(pool)
}

func createDisposableUser(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	queries *generateddb.Queries,
	label string,
) generateddb.User {
	t.Helper()

	email := fmt.Sprintf("tracker-db-test-%s-%d@example.invalid", label, time.Now().UnixNano())
	user, err := queries.CreateUser(ctx, generateddb.CreateUserParams{
		Email:        email,
		PasswordHash: "not-a-real-argon2-hash",
		DisplayName:  "Test " + label,
	})
	if err != nil {
		t.Fatalf("create disposable user %s: %v", label, err)
	}

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := pool.Exec(cleanupCtx, "DELETE FROM users WHERE id = $1", user.ID); err != nil {
			t.Errorf("cleanup disposable user %s: %v", label, err)
		}
	})

	return user
}

func assertPGErrorCode(t *testing.T, err error, expectedCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected PostgreSQL error code %s, got nil", expectedCode)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("expected *pgconn.PgError with code %s, got %T: %v", expectedCode, err, err)
	}
	if pgErr.Code != expectedCode {
		t.Fatalf("expected PostgreSQL error code %s, got %s (constraint=%q, detail=%q)", expectedCode, pgErr.Code, pgErr.ConstraintName, pgErr.Detail)
	}
}

func strPtr(value string) *string {
	return &value
}

func int32Ptr(value int32) *int32 {
	return &value
}

func countApplicationEvents(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	applicationID pgtype.UUID,
	eventType string,
) int {
	t.Helper()

	var count int
	err := pool.QueryRow(
		ctx,
		`SELECT count(*)
		 FROM application_events
		 WHERE application_id = $1 AND event_type = $2`,
		applicationID,
		eventType,
	).Scan(&count)
	if err != nil {
		t.Fatalf("count %s application events: %v", eventType, err)
	}

	return count
}

func reminderStatus(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	reminderID pgtype.UUID,
) string {
	t.Helper()

	var status string
	err := pool.QueryRow(
		ctx,
		`SELECT status FROM reminders WHERE id = $1`,
		reminderID,
	).Scan(&status)
	if err != nil {
		t.Fatalf("read reminder status: %v", err)
	}

	return status
}

func TestApplicationsQueriesIntegration(t *testing.T) {
	ctx, pool, queries := openTrackerTestPool(t)
	owner := createDisposableUser(t, ctx, pool, queries, "apps-owner")
	other := createDisposableUser(t, ctx, pool, queries, "apps-other")

	deadline := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Microsecond)
	jobURL := fmt.Sprintf("https://example.invalid/jobs/%d", time.Now().UnixNano())

	created, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:     owner.ID,
		RoleTitle:  "Backend Engineer",
		WorkMode:   strPtr("remote"),
		Location:   strPtr("Lagos"),
		JobUrl:     strPtr(jobURL),
		Notes:      strPtr("PostgreSQL and Go role"),
		Tags:       []string{"go", "postgres"},
		Metadata:   []byte(`{"draft":false}`),
		DeadlineAt: pgtype.Timestamptz{Time: deadline, Valid: true},
	})
	if err != nil {
		t.Fatalf("create application: %v", err)
	}

	if created.Status != "saved" || created.Priority != "medium" || created.Version != 1 {
		t.Fatalf("unexpected defaults: status=%q priority=%q version=%d", created.Status, created.Priority, created.Version)
	}

	if got := countApplicationEvents(t, ctx, pool, created.ID, "created"); got != 1 {
		t.Fatalf("expected 1 created event, got %d", got)
	}

	// Duplicate active job URL for the same user should fail unique index applications_job_url_idx (23505).
	_, err = queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:    owner.ID,
		RoleTitle: "Duplicate Job URL",
		JobUrl:    strPtr(jobURL),
	})
	assertPGErrorCode(t, err, "23505")

	// Same job URL for a different user should succeed.
	otherApp, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:    other.ID,
		RoleTitle: "Other User Role",
		JobUrl:    strPtr(jobURL),
	})
	if err != nil {
		t.Fatalf("create application for other user with same job URL: %v", err)
	}

	// Owner lookup succeeds; cross-user lookup returns ErrNoRows.
	fetched, err := queries.GetApplicationByID(ctx, generateddb.GetApplicationByIDParams{
		ID:     created.ID,
		UserID: owner.ID,
	})
	if err != nil {
		t.Fatalf("get application by ID: %v", err)
	}
	if fetched.ID != created.ID || fetched.RoleTitle != "Backend Engineer" {
		t.Fatalf("unexpected fetched application: %+v", fetched)
	}

	_, err = queries.GetApplicationByID(ctx, generateddb.GetApplicationByIDParams{
		ID:     created.ID,
		UserID: other.ID,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected pgx.ErrNoRows for cross-user get, got %v", err)
	}

	// ListApplications with status, deadline window, and full-text search query.
	listed, err := queries.ListApplications(ctx, generateddb.ListApplicationsParams{
		UserID:       owner.ID,
		Status:       strPtr("saved"),
		DeadlineFrom: pgtype.Timestamptz{Time: deadline.Add(-time.Hour), Valid: true},
		DeadlineTo:   pgtype.Timestamptz{Time: deadline.Add(time.Hour), Valid: true},
		SearchQuery:  strPtr("Lagos"),
		PageOffset:   0,
		PageLimit:    20,
	})
	if err != nil {
		t.Fatalf("list applications: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != created.ID {
		t.Fatalf("expected 1 matching application, got %d", len(listed))
	}

	// UpdateApplication increments version and checks optimistic lock + ownership.
	updated, err := queries.UpdateApplication(ctx, generateddb.UpdateApplicationParams{
		ID:        created.ID,
		UserID:    owner.ID,
		RoleTitle: "Senior Backend Engineer",
		WorkMode:  strPtr("hybrid"),
		Location:  strPtr("Lagos"),
		JobUrl:    strPtr(jobURL),
		Status:    "applied",
		Priority:  "high",
		Notes:     "Submitted CV",
		Tags:      []string{"go"},
		Metadata:  []byte(`{"submitted":true}`),
		Version:   created.Version,
	})
	if err != nil {
		t.Fatalf("update application: %v", err)
	}
	if updated.Version != 2 || updated.Status != "applied" {
		t.Fatalf("unexpected updated application: version=%d status=%q", updated.Version, updated.Status)
	}
	if !updated.AppliedAt.Valid {
		t.Fatal("expected applied_at to be set when status becomes applied")
	}

	if got := countApplicationEvents(t, ctx, pool, created.ID, "status_changed"); got != 1 {
		t.Fatalf("expected 1 status_changed event, got %d", got)
	}

	var fromStatus, toStatus string
	err = pool.QueryRow(
		ctx,
		`SELECT from_status, to_status
		 FROM application_events
		 WHERE application_id = $1 AND event_type = 'status_changed'
		 ORDER BY occurred_at DESC
		 LIMIT 1`,
		created.ID,
	).Scan(&fromStatus, &toStatus)
	if err != nil {
		t.Fatalf("read status change event: %v", err)
	}
	if fromStatus != "saved" || toStatus != "applied" {
		t.Fatalf("unexpected status event: %s -> %s", fromStatus, toStatus)
	}

	// Stale version fails with ErrNoRows.
	_, err = queries.UpdateApplication(ctx, generateddb.UpdateApplicationParams{
		ID:        created.ID,
		UserID:    owner.ID,
		RoleTitle: "Stale Update",
		Status:    "interview",
		Priority:  "high",
		Notes:     "",
		Tags:      []string{},
		Metadata:  []byte(`{}`),
		Version:   1,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected pgx.ErrNoRows on stale version, got %v", err)
	}

	// Pending reminders are cancelled when an application moves to a terminal status.
	var reminderID pgtype.UUID
	err = pool.QueryRow(
		ctx,
		`INSERT INTO reminders (user_id, application_id, remind_at, deliver_after)
		 VALUES ($1, $2, now() + interval '1 day', now())
		 RETURNING id`,
		owner.ID,
		created.ID,
	).Scan(&reminderID)
	if err != nil {
		t.Fatalf("create application reminder: %v", err)
	}

	_, err = queries.UpdateApplication(ctx, generateddb.UpdateApplicationParams{
		ID:        created.ID,
		UserID:    owner.ID,
		RoleTitle: "Senior Backend Engineer",
		Status:    "rejected",
		Priority:  "high",
		Notes:     "Not moving forward",
		Tags:      []string{},
		Metadata:  []byte(`{}`),
		Version:   2,
	})
	if err != nil {
		t.Fatalf("reject application: %v", err)
	}

	if got := reminderStatus(t, ctx, pool, reminderID); got != "cancelled" {
		t.Fatalf("expected reminder to be cancelled, got %q", got)
	}

	if got := countApplicationEvents(t, ctx, pool, created.ID, "status_changed"); got != 2 {
		t.Fatalf("expected 2 status_changed events, got %d", got)
	}

	// Cross-user archive affects 0 rows; owner archive affects 1 row.
	rows, err := queries.ArchiveApplication(ctx, generateddb.ArchiveApplicationParams{
		ID:     created.ID,
		UserID: other.ID,
	})
	if err != nil {
		t.Fatalf("cross-user archive application: %v", err)
	}
	if rows != 0 {
		t.Fatalf("expected 0 affected rows for cross-user archive, got %d", rows)
	}

	rows, err = queries.ArchiveApplication(ctx, generateddb.ArchiveApplicationParams{
		ID:     created.ID,
		UserID: owner.ID,
	})
	if err != nil {
		t.Fatalf("archive application: %v", err)
	}
	if rows != 1 {
		t.Fatalf("expected 1 affected row for archive, got %d", rows)
	}

	// Archived application is hidden from Get and List, and cannot be archived twice.
	_, err = queries.GetApplicationByID(ctx, generateddb.GetApplicationByIDParams{
		ID:     created.ID,
		UserID: owner.ID,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected pgx.ErrNoRows after archive, got %v", err)
	}

	rows, err = queries.ArchiveApplication(ctx, generateddb.ArchiveApplicationParams{
		ID:     created.ID,
		UserID: owner.ID,
	})
	if err != nil {
		t.Fatalf("second archive application: %v", err)
	}
	if rows != 0 {
		t.Fatalf("expected 0 affected rows on second archive, got %d", rows)
	}

	// Archiving frees the partial unique index so the same job URL can be saved again.
	recreated, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:    owner.ID,
		RoleTitle: "Reopened Backend Engineer",
		JobUrl:    strPtr(jobURL),
	})
	if err != nil {
		t.Fatalf("recreate application after archive: %v", err)
	}
	if recreated.ID == created.ID || otherApp.ID == created.ID {
		t.Fatal("expected distinct UUIDs for applications")
	}
}

func TestTasksQueriesIntegration(t *testing.T) {
	ctx, pool, queries := openTrackerTestPool(t)
	owner := createDisposableUser(t, ctx, pool, queries, "tasks-owner")
	other := createDisposableUser(t, ctx, pool, queries, "tasks-other")

	app, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:    owner.ID,
		RoleTitle: "Platform Engineer",
	})
	if err != nil {
		t.Fatalf("create owner application: %v", err)
	}

	dueAt := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Microsecond)
	task, err := queries.CreateTask(ctx, generateddb.CreateTaskParams{
		UserID:        owner.ID,
		ApplicationID: app.ID,
		Title:         "Follow up with recruiter",
		DueAt:         pgtype.Timestamptz{Time: dueAt, Valid: true},
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if task.Status != "todo" || task.Priority != "medium" || task.Version != 1 || task.Description != "" {
		t.Fatalf("unexpected task defaults: %+v", task)
	}

	// Composite foreign key tasks_application_fk prevents linking another user's application (23503).
	_, err = queries.CreateTask(ctx, generateddb.CreateTaskParams{
		UserID:        other.ID,
		ApplicationID: app.ID,
		Title:         "Cross-tenant link attempt",
	})
	assertPGErrorCode(t, err, "23503")

	// Owner get succeeds; cross-user get returns ErrNoRows.
	fetched, err := queries.GetTaskByID(ctx, generateddb.GetTaskByIDParams{
		ID:     task.ID,
		UserID: owner.ID,
	})
	if err != nil {
		t.Fatalf("get task by ID: %v", err)
	}
	if fetched.ID != task.ID {
		t.Fatalf("unexpected task ID: %v", fetched.ID)
	}

	_, err = queries.GetTaskByID(ctx, generateddb.GetTaskByIDParams{
		ID:     task.ID,
		UserID: other.ID,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected pgx.ErrNoRows for cross-user get task, got %v", err)
	}

	// ListTasks with application_id and due window filters.
	listed, err := queries.ListTasks(ctx, generateddb.ListTasksParams{
		UserID:        owner.ID,
		Status:        strPtr("todo"),
		ApplicationID: app.ID,
		DueFrom:       pgtype.Timestamptz{Time: dueAt.Add(-time.Hour), Valid: true},
		DueTo:         pgtype.Timestamptz{Time: dueAt.Add(time.Hour), Valid: true},
		PageOffset:    0,
		PageLimit:     20,
	})
	if err != nil {
		t.Fatalf("list tasks: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != task.ID {
		t.Fatalf("expected 1 matching task, got %d", len(listed))
	}

	// UpdateTask increments version; stale version returns ErrNoRows.
	startedAt := time.Now().UTC().Truncate(time.Microsecond)
	updated, err := queries.UpdateTask(ctx, generateddb.UpdateTaskParams{
		ID:            task.ID,
		UserID:        owner.ID,
		ApplicationID: app.ID,
		Title:         "Send follow-up email",
		Description:   "Include portfolio link",
		Status:        "in_progress",
		Priority:      "high",
		DueAt:         pgtype.Timestamptz{Time: dueAt, Valid: true},
		StartedAt:     pgtype.Timestamptz{Time: startedAt, Valid: true},
		Version:       task.Version,
	})
	if err != nil {
		t.Fatalf("update task: %v", err)
	}
	if updated.Version != 2 || updated.Status != "in_progress" {
		t.Fatalf("unexpected updated task: version=%d status=%q", updated.Version, updated.Status)
	}

	_, err = queries.UpdateTask(ctx, generateddb.UpdateTaskParams{
		ID:       task.ID,
		UserID:   owner.ID,
		Title:    "Stale task update",
		Status:   "done",
		Priority: "high",
		Version:  1,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected pgx.ErrNoRows on stale task version, got %v", err)
	}

	// ArchiveTask enforces ownership and hides archived tasks.
	rows, err := queries.ArchiveTask(ctx, generateddb.ArchiveTaskParams{
		ID:     task.ID,
		UserID: other.ID,
	})
	if err != nil {
		t.Fatalf("cross-user archive task: %v", err)
	}
	if rows != 0 {
		t.Fatalf("expected 0 affected rows on cross-user archive, got %d", rows)
	}

	rows, err = queries.ArchiveTask(ctx, generateddb.ArchiveTaskParams{
		ID:     task.ID,
		UserID: owner.ID,
	})
	if err != nil {
		t.Fatalf("archive task: %v", err)
	}
	if rows != 1 {
		t.Fatalf("expected 1 affected row on task archive, got %d", rows)
	}

	_, err = queries.GetTaskByID(ctx, generateddb.GetTaskByIDParams{
		ID:     task.ID,
		UserID: owner.ID,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected pgx.ErrNoRows after task archive, got %v", err)
	}

	// Completing a task records exactly one completion activity and cancels its
	// pending reminders in the same statement.
	completionTask, err := queries.CreateTask(ctx, generateddb.CreateTaskParams{
		UserID:      owner.ID,
		Title:       "Ship the milestone",
		Description: strPtr("Finish and document the release"),
	})
	if err != nil {
		t.Fatalf("create completion task: %v", err)
	}

	var taskReminderID pgtype.UUID
	err = pool.QueryRow(
		ctx,
		`INSERT INTO reminders (user_id, task_id, remind_at, deliver_after)
		 VALUES ($1, $2, now() + interval '1 day', now())
		 RETURNING id`,
		owner.ID,
		completionTask.ID,
	).Scan(&taskReminderID)
	if err != nil {
		t.Fatalf("create task reminder: %v", err)
	}

	completed, err := queries.UpdateTask(ctx, generateddb.UpdateTaskParams{
		ID:          completionTask.ID,
		UserID:      owner.ID,
		Title:       "Ship the milestone",
		Description: "Finish and document the release",
		Status:      "done",
		Priority:    "high",
		Version:     completionTask.Version,
	})
	if err != nil {
		t.Fatalf("complete task: %v", err)
	}
	if !completed.CompletedAt.Valid {
		t.Fatal("expected completed_at to be set when a task becomes done")
	}

	var activityCount int
	var activitySource string
	err = pool.QueryRow(
		ctx,
		`SELECT count(*), min(source)
		 FROM activities
		 WHERE task_id = $1`,
		completionTask.ID,
	).Scan(&activityCount, &activitySource)
	if err != nil {
		t.Fatalf("read task completion activity: %v", err)
	}
	if activityCount != 1 || activitySource != "task_completion" {
		t.Fatalf("expected one task_completion activity, got count=%d source=%q", activityCount, activitySource)
	}

	if got := reminderStatus(t, ctx, pool, taskReminderID); got != "cancelled" {
		t.Fatalf("expected task reminder to be cancelled, got %q", got)
	}

	// Updating an already completed task must not create a second activity.
	_, err = queries.UpdateTask(ctx, generateddb.UpdateTaskParams{
		ID:          completionTask.ID,
		UserID:      owner.ID,
		Title:       "Ship the milestone",
		Description: "Finish, document, and announce the release",
		Status:      "done",
		Priority:    "high",
		Version:     completed.Version,
	})
	if err != nil {
		t.Fatalf("update completed task: %v", err)
	}

	err = pool.QueryRow(
		ctx,
		`SELECT count(*)
		 FROM activities
		 WHERE task_id = $1 AND source = 'task_completion'`,
		completionTask.ID,
	).Scan(&activityCount)
	if err != nil {
		t.Fatalf("count task completion activities: %v", err)
	}
	if activityCount != 1 {
		t.Fatalf("expected exactly one task_completion activity, got %d", activityCount)
	}
}

func TestActivitiesQueriesIntegration(t *testing.T) {
	ctx, pool, queries := openTrackerTestPool(t)
	owner := createDisposableUser(t, ctx, pool, queries, "activities-owner")
	other := createDisposableUser(t, ctx, pool, queries, "activities-other")

	app, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:    owner.ID,
		RoleTitle: "Systems Engineer",
	})
	if err != nil {
		t.Fatalf("create owner application: %v", err)
	}

	task, err := queries.CreateTask(ctx, generateddb.CreateTaskParams{
		UserID:        owner.ID,
		ApplicationID: app.ID,
		Title:         "Prepare system design notes",
	})
	if err != nil {
		t.Fatalf("create owner task: %v", err)
	}

	// Negative duration violates check constraint (23514).
	_, err = queries.CreateActivity(ctx, generateddb.CreateActivityParams{
		UserID:          owner.ID,
		Title:           "Invalid negative duration",
		DurationMinutes: int32Ptr(-5),
	})
	assertPGErrorCode(t, err, "23514")

	// task_completion without task_id violates activities_task_completion_requires_task_check (23514).
	_, err = queries.CreateActivity(ctx, generateddb.CreateActivityParams{
		UserID: owner.ID,
		Title:  "Missing task ID",
		Source: strPtr("task_completion"),
	})
	assertPGErrorCode(t, err, "23514")

	// Cross-user task_id violates composite FK activities_task_fk (23503).
	_, err = queries.CreateActivity(ctx, generateddb.CreateActivityParams{
		UserID: other.ID,
		TaskID: task.ID,
		Title:  "Cross-tenant task link",
	})
	assertPGErrorCode(t, err, "23503")

	occurredAt := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Microsecond)
	manual, err := queries.CreateActivity(ctx, generateddb.CreateActivityParams{
		UserID:          owner.ID,
		ApplicationID:   app.ID,
		Title:           "Studied PostgreSQL indexing",
		Description:     strPtr("Reviewed partial unique indexes"),
		ActivityType:    strPtr("learning"),
		DurationMinutes: int32Ptr(45),
		Source:          strPtr("manual"),
		OccurredAt:      pgtype.Timestamptz{Time: occurredAt, Valid: true},
		Tags:            []string{"postgres"},
	})
	if err != nil {
		t.Fatalf("create manual activity: %v", err)
	}

	completion, err := queries.CreateActivity(ctx, generateddb.CreateActivityParams{
		UserID:        owner.ID,
		ApplicationID: app.ID,
		TaskID:        task.ID,
		Title:         "Completed task: Prepare system design notes",
		ActivityType:  strPtr("project_work"),
		Source:        strPtr("task_completion"),
	})
	if err != nil {
		t.Fatalf("create task_completion activity: %v", err)
	}

	// Second task_completion activity for the same task violates activities_one_per_task_idx (23505).
	_, err = queries.CreateActivity(ctx, generateddb.CreateActivityParams{
		UserID: owner.ID,
		TaskID: task.ID,
		Title:  "Duplicate task completion",
		Source: strPtr("task_completion"),
	})
	assertPGErrorCode(t, err, "23505")

	// Soft-archiving the task leaves the task_completion activity intact.
	archivedRows, err := queries.ArchiveTask(ctx, generateddb.ArchiveTaskParams{
		ID:     task.ID,
		UserID: owner.ID,
	})
	if err != nil || archivedRows != 1 {
		t.Fatalf("archive task with completion activity: rows=%d err=%v", archivedRows, err)
	}

	// GetActivityByID enforces ownership.
	fetched, err := queries.GetActivityByID(ctx, generateddb.GetActivityByIDParams{
		ID:     completion.ID,
		UserID: owner.ID,
	})
	if err != nil {
		t.Fatalf("get activity by ID: %v", err)
	}
	if fetched.ID != completion.ID {
		t.Fatalf("unexpected activity ID: %v", fetched.ID)
	}

	_, err = queries.GetActivityByID(ctx, generateddb.GetActivityByIDParams{
		ID:     manual.ID,
		UserID: other.ID,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected pgx.ErrNoRows for cross-user get activity, got %v", err)
	}

	// ListActivities supports filtering by source, task_id, and occurred window.
	listedManual, err := queries.ListActivities(ctx, generateddb.ListActivitiesParams{
		UserID:       owner.ID,
		ActivityType: strPtr("learning"),
		Source:       strPtr("manual"),
		OccurredFrom: pgtype.Timestamptz{Time: occurredAt.Add(-time.Minute), Valid: true},
		OccurredTo:   pgtype.Timestamptz{Time: occurredAt.Add(time.Minute), Valid: true},
		PageOffset:   0,
		PageLimit:    20,
	})
	if err != nil {
		t.Fatalf("list manual activities: %v", err)
	}
	if len(listedManual) != 1 || listedManual[0].ID != manual.ID {
		t.Fatalf("expected 1 manual activity, got %d", len(listedManual))
	}

	listedByTask, err := queries.ListActivities(ctx, generateddb.ListActivitiesParams{
		UserID:     owner.ID,
		TaskID:     task.ID,
		PageOffset: 0,
		PageLimit:  20,
	})
	if err != nil {
		t.Fatalf("list activities by task: %v", err)
	}
	if len(listedByTask) != 1 || listedByTask[0].ID != completion.ID {
		t.Fatalf("expected 1 task-linked activity, got %d", len(listedByTask))
	}
}
