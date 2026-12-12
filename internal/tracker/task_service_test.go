package tracker

import (
	"context"
	"errors"
	"testing"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestTaskCreateSuccess(t *testing.T) {
	var received generateddb.CreateTaskParams

	repo := &taskRepoMock{
		createFn: func(_ context.Context, p generateddb.CreateTaskParams) (generateddb.Task, error) {
			received = p
			return generateddb.Task{Title: p.Title}, nil
		},
	}

	service := NewTaskService(repo)
	result, err := service.Create(context.Background(), pgtype.UUID{}, CreateTaskInput{
		Title:       "  Prepare application  ",
		Description: stringPtr("  Review the job description  "),
	})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Title != "Prepare application" {
		t.Fatalf("unexpected title: %q", result.Title)
	}
	if received.Description == nil || *received.Description != "Review the job description" {
		t.Fatalf("expected normalized description, got %v", received.Description)
	}
}

func TestTaskCreateRejectsInvalidStatus(t *testing.T) {
	called := false
	repo := &taskRepoMock{
		createFn: func(context.Context, generateddb.CreateTaskParams) (generateddb.Task, error) {
			called = true
			return generateddb.Task{}, nil
		},
	}

	service := NewTaskService(repo)
	_, err := service.Create(context.Background(), pgtype.UUID{}, CreateTaskInput{
		Title:  "Prepare application",
		Status: stringPtr("invalid"),
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if called {
		t.Fatal("repository should not be called for invalid status")
	}
}

func TestTaskGetNotFound(t *testing.T) {
	repo := &taskRepoMock{
		getFn: func(context.Context, generateddb.GetTaskByIDParams) (generateddb.Task, error) {
			return generateddb.Task{}, pgx.ErrNoRows
		},
	}

	service := NewTaskService(repo)
	_, err := service.Get(context.Background(), pgtype.UUID{}, pgtype.UUID{})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestTaskListDefaultsPageLimit(t *testing.T) {
	var received generateddb.ListTasksParams

	repo := &taskRepoMock{
		listFn: func(_ context.Context, p generateddb.ListTasksParams) ([]generateddb.Task, error) {
			received = p
			return []generateddb.Task{}, nil
		},
	}

	service := NewTaskService(repo)
	_, err := service.List(context.Background(), pgtype.UUID{}, ListTasksInput{})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if received.PageLimit != 20 {
		t.Fatalf("expected default limit 20, got %d", received.PageLimit)
	}
}

func TestTaskUpdateVersionConflict(t *testing.T) {
	repo := &taskRepoMock{
		updateFn: func(context.Context, generateddb.UpdateTaskParams) (generateddb.Task, error) {
			return generateddb.Task{}, pgx.ErrNoRows
		},
		getFn: func(context.Context, generateddb.GetTaskByIDParams) (generateddb.Task, error) {
			return generateddb.Task{Title: "Existing task"}, nil
		},
	}

	service := NewTaskService(repo)
	_, err := service.Update(context.Background(), pgtype.UUID{}, pgtype.UUID{}, UpdateTaskInput{
		Title:    patchValue("Prepare application"),
		Status:   patchValue("todo"),
		Priority: patchValue("medium"),
		Version:  1,
	})

	if !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected ErrVersionConflict, got %v", err)
	}
}

func TestTaskUpdateMissingRecord(t *testing.T) {
	repo := &taskRepoMock{
		updateFn: func(context.Context, generateddb.UpdateTaskParams) (generateddb.Task, error) {
			return generateddb.Task{}, pgx.ErrNoRows
		},
		getFn: func(context.Context, generateddb.GetTaskByIDParams) (generateddb.Task, error) {
			return generateddb.Task{}, pgx.ErrNoRows
		},
	}

	service := NewTaskService(repo)
	_, err := service.Update(context.Background(), pgtype.UUID{}, pgtype.UUID{}, UpdateTaskInput{
		Title:    patchValue("Prepare application"),
		Status:   patchValue("todo"),
		Priority: patchValue("medium"),
		Version:  1,
	})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestTaskArchiveNotFound(t *testing.T) {
	repo := &taskRepoMock{
		archiveFn: func(context.Context, generateddb.ArchiveTaskParams) (int64, error) {
			return 0, nil
		},
	}

	service := NewTaskService(repo)
	err := service.Archive(context.Background(), pgtype.UUID{}, pgtype.UUID{})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
