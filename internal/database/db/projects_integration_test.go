package db_test

import (
	"errors"
	"testing"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestProjectsQueriesIntegration(t *testing.T) {
	ctx, pool, queries := openTrackerTestPool(t)
	owner := createDisposableUser(t, ctx, pool, queries, "projects-owner")
	other := createDisposableUser(t, ctx, pool, queries, "projects-other")

	startedAt := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	targetDate := time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC)
	completedAt := time.Now().UTC().Add(-24 * time.Hour).Truncate(time.Microsecond)

	project, err := queries.CreateProject(ctx, generateddb.CreateProjectParams{
		UserID:        owner.ID,
		Name:          "Portfolio site",
		Description:   strPtr("Personal site rebuild"),
		Status:        strPtr("active"),
		RepositoryUrl: strPtr("https://example.invalid/portfolio"),
		LiveUrl:       strPtr("https://portfolio.example.invalid"),
		StartedAt:     pgtype.Date{Time: startedAt, Valid: true},
		TargetDate:    pgtype.Date{Time: targetDate, Valid: true},
		CompletedAt:   timestamp(completedAt),
		Tags:          []string{"web", "go"},
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	if project.Version != 1 || project.Status != "active" {
		t.Fatalf("unexpected project defaults: version=%d status=%q", project.Version, project.Status)
	}
	if len(project.Tags) != 2 || project.Tags[0] != "web" {
		t.Fatalf("unexpected project tags: %v", project.Tags)
	}
	if !project.StartedAt.Valid || !project.TargetDate.Valid || !project.CompletedAt.Valid {
		t.Fatal("expected project dates to persist")
	}

	minimal, err := queries.CreateProject(ctx, generateddb.CreateProjectParams{
		UserID: owner.ID,
		Name:   "Minimal project",
	})
	if err != nil {
		t.Fatalf("create minimal project: %v", err)
	}
	if minimal.Status != "active" || minimal.Version != 1 || len(minimal.Tags) != 0 {
		t.Fatalf("unexpected minimal project defaults: %+v", minimal)
	}
	if minimal.StartedAt.Valid || minimal.TargetDate.Valid || minimal.CompletedAt.Valid {
		t.Fatal("expected optional project dates to stay null")
	}

	// Owner get succeeds; cross-user get returns ErrNoRows.
	fetched, err := queries.GetProjectByID(ctx, generateddb.GetProjectByIDParams{
		ID:     project.ID,
		UserID: owner.ID,
	})
	if err != nil {
		t.Fatalf("get project by ID: %v", err)
	}
	if fetched.ID != project.ID || fetched.Name != project.Name {
		t.Fatalf("unexpected fetched project: %+v", fetched)
	}

	_, err = queries.GetProjectByID(ctx, generateddb.GetProjectByIDParams{
		ID:     project.ID,
		UserID: other.ID,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected pgx.ErrNoRows for cross-user get project, got %v", err)
	}

	// Search matches name and description, and status filters narrow results.
	searchResults, err := queries.ListProjects(ctx, generateddb.ListProjectsParams{
		UserID:      owner.ID,
		SearchQuery: strPtr("personal site"),
		PageOffset:  0,
		PageLimit:   20,
	})
	if err != nil {
		t.Fatalf("search projects: %v", err)
	}
	if len(searchResults) != 1 || searchResults[0].ID != project.ID {
		t.Fatalf("expected 1 description match, got %d", len(searchResults))
	}

	activeResults, err := queries.ListProjects(ctx, generateddb.ListProjectsParams{
		UserID:     owner.ID,
		Status:     strPtr("active"),
		PageOffset: 0,
		PageLimit:  20,
	})
	if err != nil {
		t.Fatalf("list active projects: %v", err)
	}
	if len(activeResults) != 2 {
		t.Fatalf("expected 2 active projects, got %d", len(activeResults))
	}

	otherResults, err := queries.ListProjects(ctx, generateddb.ListProjectsParams{
		UserID:     other.ID,
		PageOffset: 0,
		PageLimit:  20,
	})
	if err != nil {
		t.Fatalf("list other projects: %v", err)
	}
	if len(otherResults) != 0 {
		t.Fatalf("expected no projects for other user, got %d", len(otherResults))
	}

	// Updating with the current version bumps it and completes the project.
	updated, err := queries.UpdateProject(ctx, generateddb.UpdateProjectParams{
		Name:          "Portfolio site v2",
		Description:   strPtr("Rebuilt with a Go API"),
		Status:        "completed",
		RepositoryUrl: strPtr("https://example.invalid/portfolio-v2"),
		LiveUrl:       strPtr("https://portfolio.example.invalid"),
		StartedAt:     pgtype.Date{Time: startedAt, Valid: true},
		TargetDate:    pgtype.Date{Time: targetDate, Valid: true},
		Tags:          []string{"web"},
		ID:            project.ID,
		UserID:        owner.ID,
		Version:       project.Version,
	})
	if err != nil {
		t.Fatalf("update project: %v", err)
	}
	if updated.Version != 2 || updated.Status != "completed" || updated.Name != "Portfolio site v2" {
		t.Fatalf("unexpected updated project: %+v", updated)
	}
	if !updated.CompletedAt.Valid {
		t.Fatal("expected completed_at to be set when status is completed")
	}

	// Stale version is rejected without changing the row.
	_, err = queries.UpdateProject(ctx, generateddb.UpdateProjectParams{
		Name:    "Stale write",
		Status:  "active",
		Tags:    []string{},
		ID:      project.ID,
		UserID:  owner.ID,
		Version: project.Version,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected pgx.ErrNoRows for stale update, got %v", err)
	}

	// Tasks and activities can link to the owner's project.
	task, err := queries.CreateTask(ctx, generateddb.CreateTaskParams{
		UserID:    owner.ID,
		ProjectID: minimal.ID,
		Title:     "Write project README",
	})
	if err != nil {
		t.Fatalf("create task linked to project: %v", err)
	}
	if !task.ProjectID.Valid || task.ProjectID != minimal.ID {
		t.Fatalf("expected task to link to project, got %v", task.ProjectID)
	}

	tasks, err := queries.ListTasks(ctx, generateddb.ListTasksParams{
		UserID:     owner.ID,
		ProjectID:  minimal.ID,
		PageOffset: 0,
		PageLimit:  20,
	})
	if err != nil {
		t.Fatalf("list tasks by project: %v", err)
	}
	if len(tasks) != 1 || tasks[0].ID != task.ID {
		t.Fatalf("expected 1 task for project, got %d", len(tasks))
	}

	// Composite foreign keys prevent another user from linking the project.
	_, err = queries.CreateTask(ctx, generateddb.CreateTaskParams{
		UserID:    other.ID,
		ProjectID: minimal.ID,
		Title:     "Cross-tenant project link",
	})
	assertPGErrorCode(t, err, "23503")

	activity, err := queries.CreateActivity(ctx, generateddb.CreateActivityParams{
		UserID:       owner.ID,
		ProjectID:    minimal.ID,
		TaskID:       task.ID,
		Title:        "Wrote project README",
		ActivityType: strPtr("project_work"),
	})
	if err != nil {
		t.Fatalf("create activity linked to project: %v", err)
	}
	if !activity.ProjectID.Valid || activity.ProjectID != minimal.ID {
		t.Fatalf("expected activity to link to project, got %v", activity.ProjectID)
	}

	_, err = queries.CreateActivity(ctx, generateddb.CreateActivityParams{
		UserID:    other.ID,
		ProjectID: minimal.ID,
		Title:     "Cross-tenant project activity",
	})
	assertPGErrorCode(t, err, "23503")

	// Archiving hides the project from reads and is idempotent.
	rows, err := queries.ArchiveProject(ctx, generateddb.ArchiveProjectParams{
		ID:     minimal.ID,
		UserID: owner.ID,
	})
	if err != nil {
		t.Fatalf("archive project: %v", err)
	}
	if rows != 1 {
		t.Fatalf("expected 1 archived project, got %d", rows)
	}

	_, err = queries.GetProjectByID(ctx, generateddb.GetProjectByIDParams{
		ID:     minimal.ID,
		UserID: owner.ID,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected archived project to be hidden, got %v", err)
	}

	rows, err = queries.ArchiveProject(ctx, generateddb.ArchiveProjectParams{
		ID:     minimal.ID,
		UserID: owner.ID,
	})
	if err != nil {
		t.Fatalf("archive project twice: %v", err)
	}
	if rows != 0 {
		t.Fatalf("expected second archive to affect 0 rows, got %d", rows)
	}
}
