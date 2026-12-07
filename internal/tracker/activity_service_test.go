package tracker

import (
	"context"
	"errors"
	"testing"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestActivityCreateSuccess(t *testing.T) {
	var received generateddb.CreateActivityParams

	repo := &activityRepoMock{
		createFn: func(_ context.Context, p generateddb.CreateActivityParams) (generateddb.Activity, error) {
			received = p
			return generateddb.Activity{Title: p.Title}, nil
		},
	}

	service := NewActivityService(repo)
	result, err := service.Create(context.Background(), pgtype.UUID{}, CreateActivityInput{
		Title:        "  Interview preparation  ",
		ActivityType: stringPtr("research"),
	})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Title != "Interview preparation" {
		t.Fatalf("unexpected title: %q", result.Title)
	}
	if received.ActivityType == nil || *received.ActivityType != "research" {
		t.Fatalf("unexpected activity type: %v", received.ActivityType)
	}
}

func TestActivityCreateRejectsNegativeDuration(t *testing.T) {
	called := false
	repo := &activityRepoMock{
		createFn: func(context.Context, generateddb.CreateActivityParams) (generateddb.Activity, error) {
			called = true
			return generateddb.Activity{}, nil
		},
	}

	service := NewActivityService(repo)
	duration := int32(-5)

	_, err := service.Create(context.Background(), pgtype.UUID{}, CreateActivityInput{
		Title:           "Research",
		DurationMinutes: &duration,
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if called {
		t.Fatal("repository should not be called for negative duration")
	}
}

func TestActivityCreateRequiresTaskForTaskCompletion(t *testing.T) {
	called := false
	repo := &activityRepoMock{
		createFn: func(context.Context, generateddb.CreateActivityParams) (generateddb.Activity, error) {
			called = true
			return generateddb.Activity{}, nil
		},
	}

	service := NewActivityService(repo)
	_, err := service.Create(context.Background(), pgtype.UUID{}, CreateActivityInput{
		Title:  "Completed task",
		Source: stringPtr("task_completion"),
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if called {
		t.Fatal("repository should not be called without a task ID")
	}
}

func TestActivityGetNotFound(t *testing.T) {
	repo := &activityRepoMock{
		getFn: func(context.Context, generateddb.GetActivityByIDParams) (generateddb.Activity, error) {
			return generateddb.Activity{}, pgx.ErrNoRows
		},
	}

	service := NewActivityService(repo)
	_, err := service.Get(context.Background(), pgtype.UUID{}, pgtype.UUID{})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestActivityListDefaultsPageLimit(t *testing.T) {
	var received generateddb.ListActivitiesParams

	repo := &activityRepoMock{
		listFn: func(_ context.Context, p generateddb.ListActivitiesParams) ([]generateddb.Activity, error) {
			received = p
			return []generateddb.Activity{}, nil
		},
	}

	service := NewActivityService(repo)
	_, err := service.List(context.Background(), pgtype.UUID{}, ListActivitiesInput{})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if received.PageLimit != 20 {
		t.Fatalf("expected default limit 20, got %d", received.PageLimit)
	}
}
