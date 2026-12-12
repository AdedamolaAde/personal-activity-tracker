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

var taskStatuses = []string{"todo", "in_progress", "done", "cancelled"}

type TaskRepository interface {
	CreateTask(context.Context, generateddb.CreateTaskParams) (generateddb.Task, error)
	GetTaskByID(context.Context, generateddb.GetTaskByIDParams) (generateddb.Task, error)
	ListTasks(context.Context, generateddb.ListTasksParams) ([]generateddb.Task, error)
	CountTasks(context.Context, generateddb.CountTasksParams) (int64, error)
	UpdateTask(context.Context, generateddb.UpdateTaskParams) (generateddb.Task, error)
	ArchiveTask(context.Context, generateddb.ArchiveTaskParams) (int64, error)
}

type TaskService struct {
	tasks                TaskRepository
	emailDeliveryEnabled bool
}

func NewTaskService(
	repo TaskRepository,
	options ...ServiceOption,
) *TaskService {
	return &TaskService{
		tasks:                repo,
		emailDeliveryEnabled: newServiceOptions(options).emailDeliveryEnabled,
	}
}

type CreateTaskInput struct {
	ProjectID     pgtype.UUID
	ApplicationID pgtype.UUID
	Title         string
	Description   *string
	Status        *string
	Priority      *string
	DueAt         pgtype.Timestamptz
}

type ListTasksInput struct {
	Status        *string
	Priority      *string
	ProjectID     pgtype.UUID
	ApplicationID pgtype.UUID
	DueFrom       pgtype.Timestamptz
	DueTo         pgtype.Timestamptz
	PageOffset    int32
	PageLimit     int32
}

type UpdateTaskInput struct {
	ProjectID     patchField[pgtype.UUID]
	ApplicationID patchField[pgtype.UUID]
	Title         patchField[string]
	Description   patchField[string]
	Status        patchField[string]
	Priority      patchField[string]
	DueAt         patchField[pgtype.Timestamptz]
	StartedAt     patchField[pgtype.Timestamptz]
	CompletedAt   patchField[pgtype.Timestamptz]
	Version       int32
}

func (s *TaskService) Create(
	ctx context.Context,
	userID pgtype.UUID,
	input CreateTaskInput,
) (generateddb.Task, error) {
	input.Title = strings.TrimSpace(input.Title)

	if err := validateRequiredText("title", input.Title); err != nil {
		return generateddb.Task{}, err
	}
	if err := validateOptionalEnum("status", input.Status, taskStatuses...); err != nil {
		return generateddb.Task{}, err
	}
	if err := validateOptionalEnum("priority", input.Priority, priorities...); err != nil {
		return generateddb.Task{}, err
	}

	result, err := s.tasks.CreateTask(ctx, generateddb.CreateTaskParams{
		UserID:               userID,
		ProjectID:            optionalUUID(input.ProjectID),
		ApplicationID:        optionalUUID(input.ApplicationID),
		Title:                input.Title,
		Description:          optionalString(input.Description),
		Status:               optionalString(input.Status),
		Priority:             optionalString(input.Priority),
		DueAt:                input.DueAt,
		EmailDeliveryEnabled: s.emailDeliveryEnabled,
	})
	if err != nil {
		return generateddb.Task{}, mapDatabaseError(fmt.Errorf("create task: %w", err))
	}

	return result, nil
}

func (s *TaskService) Get(
	ctx context.Context,
	id, userID pgtype.UUID,
) (generateddb.Task, error) {
	result, err := s.tasks.GetTaskByID(ctx, generateddb.GetTaskByIDParams{
		ID: id, UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return generateddb.Task{}, ErrNotFound
	}
	if err != nil {
		return generateddb.Task{}, fmt.Errorf("get task: %w", err)
	}

	return result, nil
}

func (s *TaskService) List(
	ctx context.Context,
	userID pgtype.UUID,
	input ListTasksInput,
) ([]generateddb.Task, error) {
	if err := validatePagination(input.PageLimit, input.PageOffset); err != nil {
		return nil, err
	}
	if err := validateOptionalEnum("status", input.Status, taskStatuses...); err != nil {
		return nil, err
	}
	if err := validateOptionalEnum("priority", input.Priority, priorities...); err != nil {
		return nil, err
	}

	if input.PageLimit == 0 {
		input.PageLimit = 20
	}

	result, err := s.tasks.ListTasks(ctx, generateddb.ListTasksParams{
		UserID:        userID,
		Status:        optionalString(input.Status),
		Priority:      optionalString(input.Priority),
		ProjectID:     optionalUUID(input.ProjectID),
		ApplicationID: optionalUUID(input.ApplicationID),
		DueFrom:       input.DueFrom,
		DueTo:         input.DueTo,
		PageOffset:    input.PageOffset,
		PageLimit:     input.PageLimit,
	})
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}

	return result, nil
}

func (s *TaskService) Count(
	ctx context.Context,
	userID pgtype.UUID,
	input ListTasksInput,
) (int64, error) {
	if err := validatePagination(input.PageLimit, input.PageOffset); err != nil {
		return 0, err
	}
	if err := validateOptionalEnum("status", input.Status, taskStatuses...); err != nil {
		return 0, err
	}
	if err := validateOptionalEnum("priority", input.Priority, priorities...); err != nil {
		return 0, err
	}

	result, err := s.tasks.CountTasks(ctx, generateddb.CountTasksParams{
		UserID:        userID,
		Status:        optionalString(input.Status),
		Priority:      optionalString(input.Priority),
		ProjectID:     optionalUUID(input.ProjectID),
		ApplicationID: optionalUUID(input.ApplicationID),
		DueFrom:       input.DueFrom,
		DueTo:         input.DueTo,
	})
	if err != nil {
		return 0, fmt.Errorf("count tasks: %w", err)
	}

	return result, nil
}

func (s *TaskService) Update(
	ctx context.Context,
	id, userID pgtype.UUID,
	input UpdateTaskInput,
) (generateddb.Task, error) {
	if input.Version < 1 {
		return generateddb.Task{}, &ValidationError{Field: "version", Message: "version must be positive"}
	}

	existing, err := s.Get(ctx, id, userID)
	if err != nil {
		return generateddb.Task{}, err
	}

	if existing.Version != input.Version {
		return generateddb.Task{}, ErrVersionConflict
	}

	projectID := mergeUUID(input.ProjectID, existing.ProjectID)
	applicationID := mergeUUID(input.ApplicationID, existing.ApplicationID)
	title := strings.TrimSpace(mergeString(input.Title, existing.Title))
	description := mergeString(input.Description, existing.Description)
	status := strings.TrimSpace(mergeString(input.Status, existing.Status))
	priority := strings.TrimSpace(mergeString(input.Priority, existing.Priority))
	dueAt := mergeTimestamp(input.DueAt, existing.DueAt)
	startedAt := mergeTimestamp(input.StartedAt, existing.StartedAt)
	completedAt := mergeTimestamp(input.CompletedAt, existing.CompletedAt)

	if err := validateRequiredText("title", title); err != nil {
		return generateddb.Task{}, err
	}
	if err := validateEnum("status", status, taskStatuses...); err != nil {
		return generateddb.Task{}, err
	}
	if err := validateEnum("priority", priority, priorities...); err != nil {
		return generateddb.Task{}, err
	}

	result, err := s.tasks.UpdateTask(ctx, generateddb.UpdateTaskParams{
		ProjectID:            optionalUUID(projectID),
		ApplicationID:        optionalUUID(applicationID),
		Title:                title,
		Description:          description,
		Status:               status,
		Priority:             priority,
		DueAt:                dueAt,
		StartedAt:            startedAt,
		CompletedAt:          completedAt,
		ID:                   id,
		UserID:               userID,
		Version:              input.Version,
		EmailDeliveryEnabled: s.emailDeliveryEnabled,
	})

	if errors.Is(err, pgx.ErrNoRows) {
		_, lookupErr := s.tasks.GetTaskByID(
			ctx,
			generateddb.GetTaskByIDParams{
				ID:     id,
				UserID: userID,
			},
		)

		if errors.Is(lookupErr, pgx.ErrNoRows) {
			return generateddb.Task{}, ErrNotFound
		}
		if lookupErr != nil {
			return generateddb.Task{}, fmt.Errorf(
				"check task after update: %w",
				lookupErr,
			)
		}

		return generateddb.Task{}, ErrVersionConflict
	}

	if err != nil {
		return generateddb.Task{}, mapDatabaseError(fmt.Errorf("update task: %w", err))
	}

	return result, nil
}

func (s *TaskService) Archive(
	ctx context.Context,
	id, userID pgtype.UUID,
) error {
	rows, err := s.tasks.ArchiveTask(ctx, generateddb.ArchiveTaskParams{
		ID: id, UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("archive task: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}

	return nil
}
