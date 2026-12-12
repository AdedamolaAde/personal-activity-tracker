package tracker

import (
	"context"
	"errors"
	"testing"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type projectRepoMock struct {
	createFn  func(context.Context, generateddb.CreateProjectParams) (generateddb.Project, error)
	getFn     func(context.Context, generateddb.GetProjectByIDParams) (generateddb.Project, error)
	listFn    func(context.Context, generateddb.ListProjectsParams) ([]generateddb.Project, error)
	countFn   func(context.Context, generateddb.CountProjectsParams) (int64, error)
	updateFn  func(context.Context, generateddb.UpdateProjectParams) (generateddb.Project, error)
	archiveFn func(context.Context, generateddb.ArchiveProjectParams) (int64, error)
}

func (m *projectRepoMock) CreateProject(
	ctx context.Context,
	p generateddb.CreateProjectParams,
) (generateddb.Project, error) {
	if m.createFn != nil {
		return m.createFn(ctx, p)
	}
	return generateddb.Project{}, nil
}

func (m *projectRepoMock) GetProjectByID(
	ctx context.Context,
	p generateddb.GetProjectByIDParams,
) (generateddb.Project, error) {
	if m.getFn != nil {
		return m.getFn(ctx, p)
	}
	return generateddb.Project{}, nil
}

func (m *projectRepoMock) ListProjects(
	ctx context.Context,
	p generateddb.ListProjectsParams,
) ([]generateddb.Project, error) {
	if m.listFn != nil {
		return m.listFn(ctx, p)
	}
	return []generateddb.Project{}, nil
}

func (m *projectRepoMock) CountProjects(
	ctx context.Context,
	p generateddb.CountProjectsParams,
) (int64, error) {
	if m.countFn != nil {
		return m.countFn(ctx, p)
	}
	return 0, nil
}

func (m *projectRepoMock) UpdateProject(
	ctx context.Context,
	p generateddb.UpdateProjectParams,
) (generateddb.Project, error) {
	if m.updateFn != nil {
		return m.updateFn(ctx, p)
	}
	return generateddb.Project{}, nil
}

func (m *projectRepoMock) ArchiveProject(
	ctx context.Context,
	p generateddb.ArchiveProjectParams,
) (int64, error) {
	if m.archiveFn != nil {
		return m.archiveFn(ctx, p)
	}
	return 1, nil
}

func TestProjectCreateSuccess(t *testing.T) {
	var received generateddb.CreateProjectParams

	repo := &projectRepoMock{
		createFn: func(_ context.Context, p generateddb.CreateProjectParams) (generateddb.Project, error) {
			received = p
			return generateddb.Project{
				Name:   p.Name,
				Status: *p.Status,
				Tags:   p.Tags,
			}, nil
		},
	}

	service := NewProjectService(repo)
	result, err := service.Create(context.Background(), pgtype.UUID{Valid: true}, CreateProjectInput{
		Name:          "  Personal Activity Tracker  ",
		Description:   stringPtr("  A project tracking application  "),
		RepositoryURL: stringPtr("  https://github.com/example/project  "),
		Tags:          []string{"go", "postgres"},
	})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Name != "Personal Activity Tracker" {
		t.Fatalf("unexpected project name: %q", result.Name)
	}
	if received.Status == nil || *received.Status != "active" {
		t.Fatalf("expected default planned status, got %v", received.Status)
	}
	if received.Description == nil || *received.Description != "A project tracking application" {
		t.Fatalf("expected normalized description, got %v", received.Description)
	}
	if received.RepositoryUrl == nil || *received.RepositoryUrl != "https://github.com/example/project" {
		t.Fatalf("expected normalized repository URL, got %v", received.RepositoryUrl)
	}
	if received.Tags == nil {
		t.Fatal("expected non-nil tags")
	}
}

func TestProjectCreateInvalidName(t *testing.T) {
	called := false
	repo := &projectRepoMock{
		createFn: func(context.Context, generateddb.CreateProjectParams) (generateddb.Project, error) {
			called = true
			return generateddb.Project{}, nil
		},
	}

	service := NewProjectService(repo)
	_, err := service.Create(context.Background(), pgtype.UUID{}, CreateProjectInput{
		Name: " ",
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if called {
		t.Fatal("repository should not be called for invalid input")
	}
}

func TestProjectCreateRejectsInvalidStatus(t *testing.T) {
	called := false
	repo := &projectRepoMock{
		createFn: func(context.Context, generateddb.CreateProjectParams) (generateddb.Project, error) {
			called = true
			return generateddb.Project{}, nil
		},
	}

	service := NewProjectService(repo)
	_, err := service.Create(context.Background(), pgtype.UUID{}, CreateProjectInput{
		Name:   "Project",
		Status: stringPtr("invalid"),
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if called {
		t.Fatal("repository should not be called for invalid status")
	}
}

func TestProjectGetNotFound(t *testing.T) {
	repo := &projectRepoMock{
		getFn: func(context.Context, generateddb.GetProjectByIDParams) (generateddb.Project, error) {
			return generateddb.Project{}, pgx.ErrNoRows
		},
	}

	service := NewProjectService(repo)
	_, err := service.Get(context.Background(), pgtype.UUID{}, pgtype.UUID{})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestProjectListDefaultsPageLimit(t *testing.T) {
	var received generateddb.ListProjectsParams

	repo := &projectRepoMock{
		listFn: func(_ context.Context, p generateddb.ListProjectsParams) ([]generateddb.Project, error) {
			received = p
			return []generateddb.Project{}, nil
		},
	}

	service := NewProjectService(repo)
	_, err := service.List(context.Background(), pgtype.UUID{}, ListProjectsInput{})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if received.PageLimit != 20 {
		t.Fatalf("expected default page limit 20, got %d", received.PageLimit)
	}
}

func TestProjectListRejectsInvalidStatus(t *testing.T) {
	called := false
	repo := &projectRepoMock{
		listFn: func(context.Context, generateddb.ListProjectsParams) ([]generateddb.Project, error) {
			called = true
			return nil, nil
		},
	}

	service := NewProjectService(repo)
	_, err := service.List(context.Background(), pgtype.UUID{}, ListProjectsInput{
		Status: stringPtr("invalid"),
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if called {
		t.Fatal("repository should not be called for invalid status")
	}
}

func TestProjectUpdateNormalizesInput(t *testing.T) {
	var received generateddb.UpdateProjectParams

	repo := &projectRepoMock{
		getFn: func(context.Context, generateddb.GetProjectByIDParams) (generateddb.Project, error) {
			return generateddb.Project{
				Name:          "Existing Project",
				Status:        "paused",
				RepositoryUrl: stringPtr("https://example.com/old"),
				Tags:          []string{"existing"},
				Version:       1,
			}, nil
		},
		updateFn: func(_ context.Context, p generateddb.UpdateProjectParams) (generateddb.Project, error) {
			received = p
			return generateddb.Project{Name: p.Name}, nil
		},
	}

	service := NewProjectService(repo)
	_, err := service.Update(context.Background(), pgtype.UUID{}, pgtype.UUID{}, UpdateProjectInput{
		Name:          patchValue("  Updated Project  "),
		Description:   patchValue("  Updated description  "),
		Status:        patchValue(" active "),
		RepositoryURL: patchValue(" https://github.com/example/project "),
		Version:       1,
	})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if received.Name != "Updated Project" {
		t.Fatalf("expected trimmed name, got %q", received.Name)
	}
	if received.Status != "active" {
		t.Fatalf("expected trimmed status, got %q", received.Status)
	}
	if received.Description == nil || *received.Description != "Updated description" {
		t.Fatalf("expected normalized description, got %v", received.Description)
	}
	if received.Tags == nil {
		t.Fatal("expected non-nil tags")
	}
}

func TestProjectUpdateRejectsInvalidVersion(t *testing.T) {
	called := false
	repo := &projectRepoMock{
		updateFn: func(context.Context, generateddb.UpdateProjectParams) (generateddb.Project, error) {
			called = true
			return generateddb.Project{}, nil
		},
	}

	service := NewProjectService(repo)
	_, err := service.Update(context.Background(), pgtype.UUID{}, pgtype.UUID{}, UpdateProjectInput{
		Name:    patchValue("Project"),
		Status:  patchValue("active"),
		Version: 0,
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if called {
		t.Fatal("repository should not be called for invalid version")
	}
}

func TestProjectUpdateVersionConflict(t *testing.T) {
	repo := &projectRepoMock{
		updateFn: func(context.Context, generateddb.UpdateProjectParams) (generateddb.Project, error) {
			return generateddb.Project{}, pgx.ErrNoRows
		},
		getFn: func(context.Context, generateddb.GetProjectByIDParams) (generateddb.Project, error) {
			return generateddb.Project{Name: "Existing project"}, nil
		},
	}

	service := NewProjectService(repo)
	_, err := service.Update(context.Background(), pgtype.UUID{}, pgtype.UUID{}, UpdateProjectInput{
		Name:    patchValue("Updated project"),
		Status:  patchValue("active"),
		Version: 1,
	})

	if !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected ErrVersionConflict, got %v", err)
	}
}

func TestProjectUpdateMissingRecord(t *testing.T) {
	repo := &projectRepoMock{
		updateFn: func(context.Context, generateddb.UpdateProjectParams) (generateddb.Project, error) {
			return generateddb.Project{}, pgx.ErrNoRows
		},
		getFn: func(context.Context, generateddb.GetProjectByIDParams) (generateddb.Project, error) {
			return generateddb.Project{}, pgx.ErrNoRows
		},
	}

	service := NewProjectService(repo)
	_, err := service.Update(context.Background(), pgtype.UUID{}, pgtype.UUID{}, UpdateProjectInput{
		Name:    patchValue("Updated project"),
		Status:  patchValue("active"),
		Version: 1,
	})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestProjectArchiveNotFound(t *testing.T) {
	repo := &projectRepoMock{
		archiveFn: func(context.Context, generateddb.ArchiveProjectParams) (int64, error) {
			return 0, nil
		},
	}

	service := NewProjectService(repo)
	err := service.Archive(context.Background(), pgtype.UUID{}, pgtype.UUID{})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestProjectArchiveSuccess(t *testing.T) {
	repo := &projectRepoMock{
		archiveFn: func(context.Context, generateddb.ArchiveProjectParams) (int64, error) {
			return 1, nil
		},
	}

	service := NewProjectService(repo)
	err := service.Archive(context.Background(), pgtype.UUID{}, pgtype.UUID{})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}
