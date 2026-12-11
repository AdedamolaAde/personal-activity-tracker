package db_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func timestamp(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: true}
}

func remindersForApplication(
	t *testing.T,
	ctx context.Context,
	queries *generateddb.Queries,
	userID, applicationID pgtype.UUID,
) []generateddb.Reminder {
	t.Helper()

	reminders, err := queries.ListReminders(ctx, generateddb.ListRemindersParams{
		UserID:        userID,
		ApplicationID: applicationID,
		PageLimit:     100,
	})
	if err != nil {
		t.Fatalf("list application reminders: %v", err)
	}

	return reminders
}

func remindersForTask(
	t *testing.T,
	ctx context.Context,
	queries *generateddb.Queries,
	userID, taskID pgtype.UUID,
) []generateddb.Reminder {
	t.Helper()

	reminders, err := queries.ListReminders(ctx, generateddb.ListRemindersParams{
		UserID:    userID,
		TaskID:    taskID,
		PageLimit: 100,
	})
	if err != nil {
		t.Fatalf("list task reminders: %v", err)
	}

	return reminders
}

func TestReminderGenerationIntegration(t *testing.T) {
	ctx, pool, queries := openTrackerTestPool(t)
	owner := createDisposableUser(t, ctx, pool, queries, "reminder-generation")

	deadline := time.Now().Add(10 * 24 * time.Hour).UTC().Truncate(time.Second)
	created, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:     owner.ID,
		RoleTitle:  "Platform Engineer",
		DeadlineAt: timestamp(deadline),
	})
	if err != nil {
		t.Fatalf("create application: %v", err)
	}

	reminders := remindersForApplication(t, ctx, queries, owner.ID, created.ID)
	if len(reminders) != 3 {
		t.Fatalf("expected 3 default reminders, got %d", len(reminders))
	}

	expectedOffsets := []time.Duration{7 * 24 * time.Hour, 48 * time.Hour, 24 * time.Hour}
	for index, reminder := range reminders {
		if reminder.Channel != "in_app" {
			t.Fatalf("expected in_app channel, got %q", reminder.Channel)
		}
		if reminder.Status != "pending" {
			t.Fatalf("expected pending status, got %q", reminder.Status)
		}
		if !reminder.RemindAt.Time.Equal(deadline.Add(-expectedOffsets[index])) {
			t.Fatalf(
				"unexpected reminder time: got %s, want %s",
				reminder.RemindAt.Time,
				deadline.Add(-expectedOffsets[index]),
			)
		}
		if !reminder.DeliverAfter.Time.Equal(reminder.RemindAt.Time) {
			t.Fatalf("expected deliver_after to equal remind_at")
		}
	}

	// Moving the deadline cancels pending reminders and regenerates the slots
	// that are still in the future.
	movedDeadline := time.Now().Add(5 * 24 * time.Hour).UTC().Truncate(time.Second)
	updated, err := queries.UpdateApplication(ctx, generateddb.UpdateApplicationParams{
		ID:         created.ID,
		UserID:     owner.ID,
		RoleTitle:  "Platform Engineer",
		Status:     "preparing",
		Priority:   "medium",
		DeadlineAt: timestamp(movedDeadline),
		Notes:      "",
		Tags:       []string{},
		Metadata:   []byte(`{}`),
		Version:    1,
	})
	if err != nil {
		t.Fatalf("move application deadline: %v", err)
	}

	pending := remindersForApplication(t, ctx, queries, owner.ID, created.ID)
	pendingCount := 0
	for _, reminder := range pending {
		if reminder.Status == "pending" {
			pendingCount++
		}
	}
	if pendingCount != 2 {
		t.Fatalf("expected 2 regenerated future reminders, got %d", pendingCount)
	}

	// A terminal status cancels the remaining pending reminders.
	_, err = queries.UpdateApplication(ctx, generateddb.UpdateApplicationParams{
		ID:         created.ID,
		UserID:     owner.ID,
		RoleTitle:  "Platform Engineer",
		Status:     "withdrawn",
		Priority:   "medium",
		DeadlineAt: timestamp(movedDeadline),
		Notes:      "",
		Tags:       []string{},
		Metadata:   []byte(`{}`),
		Version:    updated.Version,
	})
	if err != nil {
		t.Fatalf("withdraw application: %v", err)
	}

	for _, reminder := range remindersForApplication(t, ctx, queries, owner.ID, created.ID) {
		if reminder.Status == "pending" {
			t.Fatalf("expected no pending reminders after terminal status")
		}
	}

	// Archiving cancels pending reminders too.
	archivedDeadline := time.Now().Add(9 * 24 * time.Hour).UTC().Truncate(time.Second)
	archived, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:     owner.ID,
		RoleTitle:  "Archived Role",
		DeadlineAt: timestamp(archivedDeadline),
	})
	if err != nil {
		t.Fatalf("create archive application: %v", err)
	}

	rows, err := queries.ArchiveApplication(ctx, generateddb.ArchiveApplicationParams{
		ID:     archived.ID,
		UserID: owner.ID,
	})
	if err != nil {
		t.Fatalf("archive application: %v", err)
	}
	if rows != 1 {
		t.Fatalf("expected 1 archived application, got %d", rows)
	}
	for _, reminder := range remindersForApplication(t, ctx, queries, owner.ID, archived.ID) {
		if reminder.Status == "pending" {
			t.Fatalf("expected no pending reminders after archive")
		}
	}

	// Accounts with email reminders enabled get email-channel defaults only
	// when email delivery is configured.
	emailOwner := createDisposableUser(t, ctx, pool, queries, "reminder-email")
	if _, err := pool.Exec(
		ctx,
		`UPDATE users SET email_reminders = true WHERE id = $1`,
		emailOwner.ID,
	); err != nil {
		t.Fatalf("enable email reminders: %v", err)
	}

	emailDeadline := time.Now().Add(8 * 24 * time.Hour).UTC().Truncate(time.Second)
	emailApplication, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:               emailOwner.ID,
		RoleTitle:            "Email Reminder Role",
		DeadlineAt:           timestamp(emailDeadline),
		EmailDeliveryEnabled: true,
	})
	if err != nil {
		t.Fatalf("create email application: %v", err)
	}

	emailReminders := remindersForApplication(t, ctx, queries, emailOwner.ID, emailApplication.ID)
	if len(emailReminders) == 0 {
		t.Fatal("expected email reminders to be generated")
	}
	for _, reminder := range emailReminders {
		if reminder.Channel != "email" {
			t.Fatalf("expected email channel, got %q", reminder.Channel)
		}
	}

	disabledOwner := createDisposableUser(t, ctx, pool, queries, "reminder-email-disabled")
	if _, err := pool.Exec(
		ctx,
		`UPDATE users SET email_reminders = true WHERE id = $1`,
		disabledOwner.ID,
	); err != nil {
		t.Fatalf("enable email reminders for disabled owner: %v", err)
	}

	disabledApplication, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:     disabledOwner.ID,
		RoleTitle:  "Disabled Email Reminder Role",
		DeadlineAt: timestamp(time.Now().Add(8 * 24 * time.Hour).UTC().Truncate(time.Second)),
	})
	if err != nil {
		t.Fatalf("create disabled email application: %v", err)
	}

	disabledReminders := remindersForApplication(
		t,
		ctx,
		queries,
		disabledOwner.ID,
		disabledApplication.ID,
	)
	if len(disabledReminders) == 0 {
		t.Fatal("expected in-app reminders to be generated")
	}
	for _, reminder := range disabledReminders {
		if reminder.Channel != "in_app" {
			t.Fatalf("expected in_app channel while delivery is disabled, got %q", reminder.Channel)
		}
	}
}

func TestTaskReminderGenerationAndCompletionIntegration(t *testing.T) {
	ctx, pool, queries := openTrackerTestPool(t)
	owner := createDisposableUser(t, ctx, pool, queries, "task-reminders")

	dueAt := time.Now().Add(3 * 24 * time.Hour).UTC().Truncate(time.Second)
	task, err := queries.CreateTask(ctx, generateddb.CreateTaskParams{
		UserID: owner.ID,
		Title:  "Prepare interview",
		DueAt:  timestamp(dueAt),
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}

	reminders := remindersForTask(t, ctx, queries, owner.ID, task.ID)
	if len(reminders) != 2 {
		t.Fatalf("expected 2 future reminders, got %d", len(reminders))
	}

	completed, err := queries.UpdateTask(ctx, generateddb.UpdateTaskParams{
		ID:          task.ID,
		UserID:      owner.ID,
		Title:       task.Title,
		Description: task.Description,
		Status:      "done",
		Priority:    "medium",
		DueAt:       task.DueAt,
		Version:     task.Version,
	})
	if err != nil {
		t.Fatalf("complete task: %v", err)
	}
	if !completed.CompletedAt.Valid {
		t.Fatal("expected completed_at to be set")
	}

	for _, reminder := range remindersForTask(t, ctx, queries, owner.ID, task.ID) {
		if reminder.Status == "pending" {
			t.Fatalf("expected completed task reminders to be cancelled")
		}
	}

	// Reopening the task with a future due date regenerates reminders.
	_, err = queries.UpdateTask(ctx, generateddb.UpdateTaskParams{
		ID:          task.ID,
		UserID:      owner.ID,
		Title:       task.Title,
		Description: task.Description,
		Status:      "in_progress",
		Priority:    "medium",
		DueAt:       timestamp(time.Now().Add(4 * 24 * time.Hour)),
		Version:     completed.Version,
	})
	if err != nil {
		t.Fatalf("reopen task: %v", err)
	}

	pending := 0
	for _, reminder := range remindersForTask(t, ctx, queries, owner.ID, task.ID) {
		if reminder.Status == "pending" {
			pending++
		}
	}
	if pending != 2 {
		t.Fatalf("expected 2 regenerated reminders after reopening, got %d", pending)
	}

	rows, err := queries.ArchiveTask(ctx, generateddb.ArchiveTaskParams{
		ID:     task.ID,
		UserID: owner.ID,
	})
	if err != nil {
		t.Fatalf("archive task: %v", err)
	}
	if rows != 1 {
		t.Fatalf("expected 1 archived task, got %d", rows)
	}
	for _, reminder := range remindersForTask(t, ctx, queries, owner.ID, task.ID) {
		if reminder.Status == "pending" {
			t.Fatalf("expected no pending reminders after task archive")
		}
	}
}

func TestReminderClaimIsExclusiveIntegration(t *testing.T) {
	ctx, pool, queries := openTrackerTestPool(t)
	owner := createDisposableUser(t, ctx, pool, queries, "reminder-claim")

	application, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:    owner.ID,
		RoleTitle: "Claim Test Role",
	})
	if err != nil {
		t.Fatalf("create application: %v", err)
	}

	const reminderCount = 8
	for index := 0; index < reminderCount; index++ {
		_, err := queries.CreateReminder(ctx, generateddb.CreateReminderParams{
			UserID:        owner.ID,
			ApplicationID: application.ID,
			RemindAt:      timestamp(time.Now().Add(time.Duration(index) * time.Minute)),
			DeliverAfter:  timestamp(time.Now().Add(-time.Minute)),
			Channel:       strPtr("in_app"),
		})
		if err != nil {
			t.Fatalf("create reminder %d: %v", index, err)
		}
	}

	var (
		waitGroup sync.WaitGroup
		mu        sync.Mutex
		claimed   = map[pgtype.UUID]int{}
	)

	for worker := 0; worker < 2; worker++ {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()

			reminders, err := queries.ClaimDueReminders(ctx, reminderCount)
			if err != nil {
				t.Errorf("claim reminders: %v", err)
				return
			}

			mu.Lock()
			defer mu.Unlock()
			for _, reminder := range reminders {
				claimed[reminder.ID]++
				if reminder.Attempts != 1 {
					t.Errorf("expected attempts=1 after claim, got %d", reminder.Attempts)
				}
			}
		}()
	}
	waitGroup.Wait()

	if len(claimed) != reminderCount {
		t.Fatalf("expected %d unique claimed reminders, got %d", reminderCount, len(claimed))
	}
	for id, count := range claimed {
		if count != 1 {
			t.Fatalf("reminder %s was claimed %d times", id.String(), count)
		}
	}

	// A single claimed reminder becomes sent, then visible in the unread inbox.
	first := firstClaimed(claimed)
	if _, err := queries.MarkReminderSent(ctx, first); err != nil {
		t.Fatalf("mark reminder sent: %v", err)
	}

	sent, err := queries.GetReminderByID(ctx, generateddb.GetReminderByIDParams{
		ID:     first,
		UserID: owner.ID,
	})
	if err != nil {
		t.Fatalf("get sent reminder: %v", err)
	}
	if sent.Status != "sent" || !sent.SentAt.Valid {
		t.Fatalf("expected sent reminder with sent_at, got status=%q", sent.Status)
	}

	unread := true
	inbox, err := queries.ListReminders(ctx, generateddb.ListRemindersParams{
		UserID:    owner.ID,
		Unread:    &unread,
		PageLimit: 100,
	})
	if err != nil {
		t.Fatalf("list unread reminders: %v", err)
	}
	if len(inbox) != 1 || inbox[0].ID != first {
		t.Fatalf("expected the sent reminder in the unread inbox, got %d rows", len(inbox))
	}

	acknowledged, err := queries.AcknowledgeReminder(ctx, generateddb.AcknowledgeReminderParams{
		ID:     first,
		UserID: owner.ID,
	})
	if err != nil {
		t.Fatalf("acknowledge reminder: %v", err)
	}
	if !acknowledged.AcknowledgedAt.Valid {
		t.Fatal("expected acknowledged_at to be set")
	}

	inbox, err = queries.ListReminders(ctx, generateddb.ListRemindersParams{
		UserID:    owner.ID,
		Unread:    &unread,
		PageLimit: 100,
	})
	if err != nil {
		t.Fatalf("list unread reminders after acknowledgement: %v", err)
	}
	if len(inbox) != 0 {
		t.Fatalf("expected an empty inbox after acknowledgement, got %d rows", len(inbox))
	}
}

func firstClaimed(claimed map[pgtype.UUID]int) pgtype.UUID {
	for id := range claimed {
		return id
	}

	return pgtype.UUID{}
}

func TestReminderFailureAndRecoveryIntegration(t *testing.T) {
	ctx, pool, queries := openTrackerTestPool(t)
	owner := createDisposableUser(t, ctx, pool, queries, "reminder-failure")

	application, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:    owner.ID,
		RoleTitle: "Failure Test Role",
	})
	if err != nil {
		t.Fatalf("create application: %v", err)
	}

	reminder, err := queries.CreateReminder(ctx, generateddb.CreateReminderParams{
		UserID:        owner.ID,
		ApplicationID: application.ID,
		RemindAt:      timestamp(time.Now()),
		DeliverAfter:  timestamp(time.Now().Add(-time.Minute)),
		Channel:       strPtr("in_app"),
	})
	if err != nil {
		t.Fatalf("create reminder: %v", err)
	}

	claimed, err := queries.ClaimDueReminders(ctx, 10)
	if err != nil {
		t.Fatalf("claim reminder: %v", err)
	}
	if len(claimed) != 1 {
		t.Fatalf("expected 1 claimed reminder, got %d", len(claimed))
	}

	failed, err := queries.MarkReminderFailed(ctx, generateddb.MarkReminderFailedParams{
		ID:        reminder.ID,
		LastError: strPtr("provider unavailable"),
	})
	if err != nil {
		t.Fatalf("mark reminder failed: %v", err)
	}
	if failed.Status != "pending" {
		t.Fatalf("expected retry to return reminder to pending, got %q", failed.Status)
	}
	if failed.LastError == nil || *failed.LastError != "provider unavailable" {
		t.Fatalf("expected last_error to be recorded, got %v", failed.LastError)
	}
	if !failed.DeliverAfter.Time.After(time.Now()) {
		t.Fatalf("expected retry delay in the future, got %s", failed.DeliverAfter.Time)
	}

	// After five attempts the reminder is terminal instead of retried.
	if _, err := pool.Exec(ctx, `UPDATE reminders SET attempts = 5 WHERE id = $1`, reminder.ID); err != nil {
		t.Fatalf("set attempts: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE reminders SET status = 'processing' WHERE id = $1`, reminder.ID); err != nil {
		t.Fatalf("reset processing status: %v", err)
	}
	exhausted, err := queries.MarkReminderFailed(ctx, generateddb.MarkReminderFailedParams{
		ID:        reminder.ID,
		LastError: strPtr("too many failures"),
	})
	if err != nil {
		t.Fatalf("mark reminder failed after attempts: %v", err)
	}
	if exhausted.Status != "failed" {
		t.Fatalf("expected failed status after five attempts, got %q", exhausted.Status)
	}

	// A reminder held by a crashed worker is returned to the queue.
	crashed, err := queries.CreateReminder(ctx, generateddb.CreateReminderParams{
		UserID:        owner.ID,
		ApplicationID: application.ID,
		RemindAt:      timestamp(time.Now().Add(time.Hour)),
		DeliverAfter:  timestamp(time.Now().Add(-time.Minute)),
		Channel:       strPtr("in_app"),
	})
	if err != nil {
		t.Fatalf("create crashed reminder: %v", err)
	}

	if _, err := queries.ClaimDueReminders(ctx, 10); err != nil {
		t.Fatalf("claim crashed reminder: %v", err)
	}
	if _, err := pool.Exec(
		ctx,
		`UPDATE reminders SET locked_at = now() - interval '11 minutes' WHERE id = $1`,
		crashed.ID,
	); err != nil {
		t.Fatalf("age crashed lock: %v", err)
	}

	recovered, err := queries.RecoverStuckReminders(ctx)
	if err != nil {
		t.Fatalf("recover stuck reminders: %v", err)
	}
	if recovered != 1 {
		t.Fatalf("expected 1 recovered reminder, got %d", recovered)
	}

	status := reminderStatus(t, ctx, pool, crashed.ID)
	if status != "pending" {
		t.Fatalf("expected recovered reminder to be pending, got %q", status)
	}

	// Cancelling a pending reminder removes it from the queue.
	cancelled, err := queries.CancelReminder(ctx, generateddb.CancelReminderParams{
		ID:     crashed.ID,
		UserID: owner.ID,
	})
	if err != nil {
		t.Fatalf("cancel reminder: %v", err)
	}
	if cancelled.Status != "cancelled" {
		t.Fatalf("expected cancelled status, got %q", cancelled.Status)
	}

	_, err = queries.AcknowledgeReminder(ctx, generateddb.AcknowledgeReminderParams{
		ID:     crashed.ID,
		UserID: owner.ID,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected acknowledge of cancelled reminder to affect no rows, got %v", err)
	}
}

func TestReminderQueueStatsIntegration(t *testing.T) {
	ctx, pool, queries := openTrackerTestPool(t)
	owner := createDisposableUser(t, ctx, pool, queries, "reminder-queue-stats")

	deadline := time.Now().Add(10 * 24 * time.Hour).UTC().Truncate(time.Second)
	application, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:     owner.ID,
		RoleTitle:  "Site Reliability Engineer",
		DeadlineAt: timestamp(deadline),
	})
	if err != nil {
		t.Fatalf("create application: %v", err)
	}

	before, err := queries.GetReminderQueueStats(ctx)
	if err != nil {
		t.Fatalf("read queue stats: %v", err)
	}

	due := time.Now().Add(-2 * time.Minute).UTC()
	channel := "in_app"
	if _, err := queries.CreateReminder(ctx, generateddb.CreateReminderParams{
		UserID:        owner.ID,
		ApplicationID: application.ID,
		RemindAt:      timestamp(due),
		DeliverAfter:  timestamp(due),
		Channel:       &channel,
	}); err != nil {
		t.Fatalf("create due reminder: %v", err)
	}

	after, err := queries.GetReminderQueueStats(ctx)
	if err != nil {
		t.Fatalf("read queue stats after insert: %v", err)
	}

	if after.PendingCount != before.PendingCount+1 {
		t.Fatalf(
			"expected pending count to grow by one: before=%d after=%d",
			before.PendingCount,
			after.PendingCount,
		)
	}
	if after.OldestDueAgeSeconds <= 0 {
		t.Fatalf(
			"expected a positive oldest due age, got %f",
			after.OldestDueAgeSeconds,
		)
	}
}

func TestUpdateUserProfileDrivesGeneratedRemindersIntegration(t *testing.T) {
	ctx, pool, queries := openTrackerTestPool(t)
	owner := createDisposableUser(t, ctx, pool, queries, "profile-reminders")

	emailReminders := true
	timezone := "Europe/London"
	displayName := "Updated Owner"
	offsets := []int32{4320, 60}

	updated, err := queries.UpdateUserProfile(ctx, generateddb.UpdateUserProfileParams{
		ID:                     owner.ID,
		DisplayName:            &displayName,
		Timezone:               &timezone,
		EmailReminders:         &emailReminders,
		ReminderOffsetsMinutes: offsets,
	})
	if err != nil {
		t.Fatalf("update user profile: %v", err)
	}

	if updated.DisplayName != displayName || updated.Timezone != timezone {
		t.Fatalf("unexpected updated profile: %+v", updated)
	}
	if !updated.EmailReminders {
		t.Fatal("expected email reminders to be enabled")
	}
	if len(updated.ReminderOffsetsMinutes) != 2 {
		t.Fatalf("unexpected offsets: %v", updated.ReminderOffsetsMinutes)
	}

	deadline := time.Now().Add(10 * 24 * time.Hour).UTC().Truncate(time.Second)
	application, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:               owner.ID,
		RoleTitle:            "Settings Aware Engineer",
		DeadlineAt:           timestamp(deadline),
		EmailDeliveryEnabled: true,
	})
	if err != nil {
		t.Fatalf("create application: %v", err)
	}

	reminders := remindersForApplication(t, ctx, queries, owner.ID, application.ID)
	if len(reminders) != 2 {
		t.Fatalf("expected 2 reminders from updated offsets, got %d", len(reminders))
	}

	expectedOffsets := []time.Duration{3 * 24 * time.Hour, time.Hour}
	for index, reminder := range reminders {
		if reminder.Channel != "email" {
			t.Fatalf("expected email channel, got %q", reminder.Channel)
		}
		if !reminder.RemindAt.Time.Equal(deadline.Add(-expectedOffsets[index])) {
			t.Fatalf(
				"unexpected reminder time: got %s, want %s",
				reminder.RemindAt.Time,
				deadline.Add(-expectedOffsets[index]),
			)
		}
	}
}
