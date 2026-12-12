package tracker

import (
	"context"
	"errors"
	"fmt"
	"strings"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var projectStatuses = []string{
	"planned",
	"active",
	"paused",
	"completed",
	"archived",
}

type ProjectRepository interface {
	CreateProject(context.Context, generateddb.CreateProjectParams) (generateddb.Project, error)
	GetProjectByID(context.Context, generateddb.GetProjectByIDParams) (generateddb.Project, error)
	ListProjects(context.Context, generateddb.ListProjectsParams) ([]generateddb.Project, error)
	CountProjects(context.Context, generateddb.CountProjectsParams) (int64, error)
	UpdateProject(context.Context, generateddb.UpdateProjectParams) (generateddb.Project, error)
	ArchiveProject(context.Context, generateddb.ArchiveProjectParams) (int64, error)
}

type ProjectService struct {
	projects ProjectRepository
}

func NewProjectService(repo ProjectRepository) *ProjectService {
	return &ProjectService{projects: repo}
}

type CreateProjectInput struct {
	Name          string
	Description   *string
	Status        *string
	RepositoryURL *string
	LiveURL       *string
	StartedAt     pgtype.Date
	TargetDate    pgtype.Date
	CompletedAt   pgtype.Timestamptz
	Tags          []string
}

type ListProjectsInput struct {
	Status      *string
	SearchQuery *string
	PageOffset  int32
	PageLimit   int32
}

type UpdateProjectInput struct {
	Name          patchField[string]
	Description   patchField[string]
	Status        patchField[string]
	RepositoryURL patchField[string]
	LiveURL       patchField[string]
	StartedAt     patchField[pgtype.Date]
	TargetDate    patchField[pgtype.Date]
	CompletedAt   patchField[pgtype.Timestamptz]
	Tags          patchField[[]string]
	Version       int32
}

func (s *ProjectService) Create(
	ctx context.Context,
	userID pgtype.UUID,
	input CreateProjectInput,
) (generateddb.Project, error) {
	input.Name = strings.TrimSpace(input.Name)

	if err := validateRequiredText("name", input.Name); err != nil {
		return generateddb.Project{}, err
	}
	if err := validateOptionalEnum("status", input.Status, projectStatuses...); err != nil {
		return generateddb.Project{}, err
	}

	if input.Status == nil {
		input.Status = projectStatusDefault()
	}
	if input.Tags == nil {
		input.Tags = []string{}
	}

	result, err := s.projects.CreateProject(ctx, generateddb.CreateProjectParams{
		UserID:        userID,
		Name:          input.Name,
		Description:   optionalString(input.Description),
		Status:        optionalString(input.Status),
		RepositoryUrl: optionalString(input.RepositoryURL),
		LiveUrl:       optionalString(input.LiveURL),
		StartedAt:     input.StartedAt,
		TargetDate:    input.TargetDate,
		CompletedAt:   input.CompletedAt,
		Tags:          input.Tags,
	})
	if err != nil {
		return generateddb.Project{}, mapDatabaseError(fmt.Errorf("create project: %w", err))
	}

	return result, nil
}

func (s *ProjectService) Get(
	ctx context.Context,
	id, userID pgtype.UUID,
) (generateddb.Project, error) {
	result, err := s.projects.GetProjectByID(ctx, generateddb.GetProjectByIDParams{
		ID:     id,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return generateddb.Project{}, ErrNotFound
	}
	if err != nil {
		return generateddb.Project{}, fmt.Errorf("get project: %w", err)
	}

	return result, nil
}

func (s *ProjectService) List(
	ctx context.Context,
	userID pgtype.UUID,
	input ListProjectsInput,
) ([]generateddb.Project, error) {
	if err := validatePagination(input.PageLimit, input.PageOffset); err != nil {
		return nil, err
	}
	if err := validateOptionalEnum("status", input.Status, projectStatuses...); err != nil {
		return nil, err
	}

	if input.PageLimit == 0 {
		input.PageLimit = 20
	}

	result, err := s.projects.ListProjects(ctx, generateddb.ListProjectsParams{
		UserID:      userID,
		Status:      optionalString(input.Status),
		SearchQuery: optionalString(input.SearchQuery),
		PageOffset:  input.PageOffset,
		PageLimit:   input.PageLimit,
	})
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}

	return result, nil
}

func (s *ProjectService) Count(
	ctx context.Context,
	userID pgtype.UUID,
	input ListProjectsInput,
) (int64, error) {
	if err := validatePagination(input.PageLimit, input.PageOffset); err != nil {
		return 0, err
	}
	if err := validateOptionalEnum("status", input.Status, projectStatuses...); err != nil {
		return 0, err
	}

	result, err := s.projects.CountProjects(ctx, generateddb.CountProjectsParams{
		UserID:      userID,
		Status:      optionalString(input.Status),
		SearchQuery: optionalString(input.SearchQuery),
	})
	if err != nil {
		return 0, fmt.Errorf("count projects: %w", err)
	}

	return result, nil
}

func (s *ProjectService) Update(
	ctx context.Context,
	id, userID pgtype.UUID,
	input UpdateProjectInput,
) (generateddb.Project, error) {
	if input.Version < 1 {
		return generateddb.Project{}, &ValidationError{Field: "version", Message: "version must be positive"}
	}

	existing, err := s.Get(ctx, id, userID)
	if err != nil {
		return generateddb.Project{}, err
	}

	if existing.Version != input.Version {
		return generateddb.Project{}, ErrVersionConflict
	}

	name := strings.TrimSpace(mergeString(input.Name, existing.Name))
	description := mergeOptionalString(input.Description, existing.Description)
	status := strings.TrimSpace(mergeString(input.Status, existing.Status))
	repositoryURL := mergeOptionalString(input.RepositoryURL, existing.RepositoryUrl)
	liveURL := mergeOptionalString(input.LiveURL, existing.LiveUrl)
	startedAt := mergeDate(input.StartedAt, existing.StartedAt)
	targetDate := mergeDate(input.TargetDate, existing.TargetDate)
	completedAt := mergeTimestamp(input.CompletedAt, existing.CompletedAt)
	tags := mergeTags(input.Tags, existing.Tags)

	if err := validateRequiredText("name", name); err != nil {
		return generateddb.Project{}, err
	}
	if err := validateEnum("status", status, projectStatuses...); err != nil {
		return generateddb.Project{}, err
	}

	result, err := s.projects.UpdateProject(ctx, generateddb.UpdateProjectParams{
		Name:          name,
		Description:   optionalString(description),
		Status:        status,
		RepositoryUrl: optionalString(repositoryURL),
		LiveUrl:       optionalString(liveURL),
		StartedAt:     startedAt,
		TargetDate:    targetDate,
		CompletedAt:   completedAt,
		Tags:          tags,
		ID:            id,
		UserID:        userID,
		Version:       input.Version,
	})

	if errors.Is(err, pgx.ErrNoRows) {
		_, lookupErr := s.projects.GetProjectByID(
			ctx,
			generateddb.GetProjectByIDParams{
				ID:     id,
				UserID: userID,
			},
		)

		if errors.Is(lookupErr, pgx.ErrNoRows) {
			return generateddb.Project{}, ErrNotFound
		}
		if lookupErr != nil {
			return generateddb.Project{}, fmt.Errorf(
				"check project after update: %w",
				lookupErr,
			)
		}

		return generateddb.Project{}, ErrVersionConflict
	}

	if err != nil {
		return generateddb.Project{}, mapDatabaseError(fmt.Errorf("update project: %w", err))
	}

	return result, nil
}

func (s *ProjectService) Archive(
	ctx context.Context,
	id, userID pgtype.UUID,
) error {
	rows, err := s.projects.ArchiveProject(ctx, generateddb.ArchiveProjectParams{
		ID:     id,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("archive project: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}

	return nil
}

func projectStatusDefault() *string {
	status := "active"
	return &status
}
