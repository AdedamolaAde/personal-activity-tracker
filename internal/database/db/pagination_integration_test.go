package db_test

import (
	"context"
	"testing"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
)

// TestPaginationCountsIntegration verifies every Count query matches its
// matching List query, including filters and tenant isolation.
func TestPaginationCountsIntegration(t *testing.T) {
	ctx, pool, queries := openTrackerTestPool(t)
	owner := createDisposableUser(t, ctx, pool, queries, "pagination-owner")
	other := createDisposableUser(t, ctx, pool, queries, "pagination-other")

	// Applications: three for the owner, one for another user.
	for _, input := range []struct {
		status   string
		priority string
	}{
		{"saved", "high"},
		{"saved", "medium"},
		{"applied", "low"},
	} {
		_, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
			UserID:    owner.ID,
			RoleTitle: "Pagination Role",
			Status:    strPtr(input.status),
			Priority:  strPtr(input.priority),
		})
		if err != nil {
			t.Fatalf("create application: %v", err)
		}
	}
	if _, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:    other.ID,
		RoleTitle: "Other User Role",
	}); err != nil {
		t.Fatalf("create other application: %v", err)
	}

	assertCount(t, "applications", 3, listApplicationsCount(t, ctx, queries, owner, nil))
	assertCount(t, "applications saved", 2, listApplicationsCount(t, ctx, queries, owner, strPtr("saved")))
	assertCount(t, "applications other user", 1, listApplicationsCount(t, ctx, queries, other, nil))

	// Tasks: two for the owner, one for another user.
	for _, status := range []string{"todo", "done"} {
		if _, err := queries.CreateTask(ctx, generateddb.CreateTaskParams{
			UserID: owner.ID,
			Title:  "Pagination Task",
			Status: strPtr(status),
		}); err != nil {
			t.Fatalf("create task: %v", err)
		}
	}
	if _, err := queries.CreateTask(ctx, generateddb.CreateTaskParams{
		UserID: other.ID,
		Title:  "Other User Task",
	}); err != nil {
		t.Fatalf("create other task: %v", err)
	}

	assertCount(t, "tasks", 2, listTasksCount(t, ctx, queries, owner, nil))
	assertCount(t, "tasks todo", 1, listTasksCount(t, ctx, queries, owner, strPtr("todo")))
	assertCount(t, "tasks other user", 1, listTasksCount(t, ctx, queries, other, nil))

	// Activities: three for the owner, one for another user.
	for _, activityType := range []string{"learning", "learning", "research"} {
		if _, err := queries.CreateActivity(ctx, generateddb.CreateActivityParams{
			UserID:       owner.ID,
			Title:        "Pagination Activity",
			ActivityType: strPtr(activityType),
		}); err != nil {
			t.Fatalf("create activity: %v", err)
		}
	}
	if _, err := queries.CreateActivity(ctx, generateddb.CreateActivityParams{
		UserID: other.ID,
		Title:  "Other User Activity",
	}); err != nil {
		t.Fatalf("create other activity: %v", err)
	}

	assertCount(t, "activities", 3, listActivitiesCount(t, ctx, queries, owner, nil))
	assertCount(t, "activities learning", 2, listActivitiesCount(t, ctx, queries, owner, strPtr("learning")))
	assertCount(t, "activities other user", 1, listActivitiesCount(t, ctx, queries, other, nil))

	// Projects: three for the owner, one for another user.
	for _, status := range []string{"active", "active", "completed"} {
		if _, err := queries.CreateProject(ctx, generateddb.CreateProjectParams{
			UserID: owner.ID,
			Name:   "Pagination Project",
			Status: strPtr(status),
		}); err != nil {
			t.Fatalf("create project: %v", err)
		}
	}
	if _, err := queries.CreateProject(ctx, generateddb.CreateProjectParams{
		UserID: other.ID,
		Name:   "Other User Project",
	}); err != nil {
		t.Fatalf("create other project: %v", err)
	}

	assertCount(t, "projects", 3, listProjectsCount(t, ctx, queries, owner, nil))
	assertCount(t, "projects active", 2, listProjectsCount(t, ctx, queries, owner, strPtr("active")))
	assertCount(t, "projects other user", 1, listProjectsCount(t, ctx, queries, other, nil))

	// Reminders: two for the owner, one for another user.
	application, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:    owner.ID,
		RoleTitle: "Reminder Owner",
	})
	if err != nil {
		t.Fatalf("create reminder application: %v", err)
	}
	for range 2 {
		if _, err := queries.CreateReminder(ctx, generateddb.CreateReminderParams{
			UserID:        owner.ID,
			ApplicationID: application.ID,
			RemindAt:      timestamp(time.Now().Add(time.Hour)),
			DeliverAfter:  timestamp(time.Now()),
			Channel:       strPtr("in_app"),
		}); err != nil {
			t.Fatalf("create reminder: %v", err)
		}
	}
	if _, err := queries.CreateReminder(ctx, generateddb.CreateReminderParams{
		UserID:        other.ID,
		ApplicationID: application.ID,
		RemindAt:      timestamp(time.Now().Add(time.Hour)),
		DeliverAfter:  timestamp(time.Now()),
		Channel:       strPtr("in_app"),
	}); err == nil {
		t.Fatal("expected cross-tenant reminder creation to fail")
	}

	assertCount(t, "reminders", 2, listRemindersCount(t, ctx, queries, owner, nil))
	assertCount(t, "reminders in_app", 2, listRemindersCount(t, ctx, queries, owner, strPtr("in_app")))
}

func assertCount(t *testing.T, label string, expected int, actual int64) {
	t.Helper()

	if actual != int64(expected) {
		t.Fatalf("%s: expected count %d, got %d", label, expected, actual)
	}
}

func listApplicationsCount(
	t *testing.T,
	ctx context.Context,
	queries *generateddb.Queries,
	user generateddb.User,
	status *string,
) int64 {
	t.Helper()

	params := generateddb.CountApplicationsParams{UserID: user.ID, Status: status}
	count, err := queries.CountApplications(ctx, params)
	if err != nil {
		t.Fatalf("count applications: %v", err)
	}

	list, err := queries.ListApplications(ctx, generateddb.ListApplicationsParams{
		UserID:    user.ID,
		Status:    status,
		PageLimit: 100,
	})
	if err != nil {
		t.Fatalf("list applications: %v", err)
	}
	if count != int64(len(list)) {
		t.Fatalf("applications: count %d does not match list %d", count, len(list))
	}

	return count
}

func listTasksCount(
	t *testing.T,
	ctx context.Context,
	queries *generateddb.Queries,
	user generateddb.User,
	status *string,
) int64 {
	t.Helper()

	count, err := queries.CountTasks(ctx, generateddb.CountTasksParams{UserID: user.ID, Status: status})
	if err != nil {
		t.Fatalf("count tasks: %v", err)
	}

	list, err := queries.ListTasks(ctx, generateddb.ListTasksParams{
		UserID:    user.ID,
		Status:    status,
		PageLimit: 100,
	})
	if err != nil {
		t.Fatalf("list tasks: %v", err)
	}
	if count != int64(len(list)) {
		t.Fatalf("tasks: count %d does not match list %d", count, len(list))
	}

	return count
}

func listActivitiesCount(
	t *testing.T,
	ctx context.Context,
	queries *generateddb.Queries,
	user generateddb.User,
	activityType *string,
) int64 {
	t.Helper()

	count, err := queries.CountActivities(ctx, generateddb.CountActivitiesParams{
		UserID:       user.ID,
		ActivityType: activityType,
	})
	if err != nil {
		t.Fatalf("count activities: %v", err)
	}

	list, err := queries.ListActivities(ctx, generateddb.ListActivitiesParams{
		UserID:       user.ID,
		ActivityType: activityType,
		PageLimit:    100,
	})
	if err != nil {
		t.Fatalf("list activities: %v", err)
	}
	if count != int64(len(list)) {
		t.Fatalf("activities: count %d does not match list %d", count, len(list))
	}

	return count
}

func listProjectsCount(
	t *testing.T,
	ctx context.Context,
	queries *generateddb.Queries,
	user generateddb.User,
	status *string,
) int64 {
	t.Helper()

	count, err := queries.CountProjects(ctx, generateddb.CountProjectsParams{UserID: user.ID, Status: status})
	if err != nil {
		t.Fatalf("count projects: %v", err)
	}

	list, err := queries.ListProjects(ctx, generateddb.ListProjectsParams{
		UserID:    user.ID,
		Status:    status,
		PageLimit: 100,
	})
	if err != nil {
		t.Fatalf("list projects: %v", err)
	}
	if count != int64(len(list)) {
		t.Fatalf("projects: count %d does not match list %d", count, len(list))
	}

	return count
}

func listRemindersCount(
	t *testing.T,
	ctx context.Context,
	queries *generateddb.Queries,
	user generateddb.User,
	channel *string,
) int64 {
	t.Helper()

	count, err := queries.CountReminders(ctx, generateddb.CountRemindersParams{UserID: user.ID, Channel: channel})
	if err != nil {
		t.Fatalf("count reminders: %v", err)
	}

	list, err := queries.ListReminders(ctx, generateddb.ListRemindersParams{
		UserID:    user.ID,
		Channel:   channel,
		PageLimit: 100,
	})
	if err != nil {
		t.Fatalf("list reminders: %v", err)
	}
	if count != int64(len(list)) {
		t.Fatalf("reminders: count %d does not match list %d", count, len(list))
	}

	return count
}
