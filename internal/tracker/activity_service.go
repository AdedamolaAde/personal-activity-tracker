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

var activityTypes = []string{
	"application_submitted", "research", "outreach", "interview",
	"assessment", "learning", "project_work", "meeting", "admin", "other",
}

var activitySources = []string{"manual", "task_completion"}

type ActivityRepository interface {
	CreateActivity(context.Context, generateddb.CreateActivityParams) (generateddb.Activity, error)
	GetActivityByID(context.Context, generateddb.GetActivityByIDParams) (generateddb.Activity, error)
	ListActivities(context.Context, generateddb.ListActivitiesParams) ([]generateddb.Activity, error)
	CountActivities(context.Context, generateddb.CountActivitiesParams) (int64, error)
}

type ActivityService struct {
	activities ActivityRepository
}

func NewActivityService(repo ActivityRepository) *ActivityService {
	return &ActivityService{activities: repo}
}

type CreateActivityInput struct {
	ApplicationID   pgtype.UUID
	CompanyID       pgtype.UUID
	ProjectID       pgtype.UUID
	TaskID          pgtype.UUID
	Title           string
	Description     *string
	ActivityType    *string
	DurationMinutes *int32
	Source          *string
	OccurredAt      pgtype.Timestamptz
	Tags            []string
}

type ListActivitiesInput struct {
	ActivityType  *string
	Source        *string
	ApplicationID pgtype.UUID
	TaskID        pgtype.UUID
	OccurredFrom  pgtype.Timestamptz
	OccurredTo    pgtype.Timestamptz
	PageOffset    int32
	PageLimit     int32
}

func (s *ActivityService) Create(
	ctx context.Context,
	userID pgtype.UUID,
	input CreateActivityInput,
) (generateddb.Activity, error) {
	input.Title = strings.TrimSpace(input.Title)

	if err := validateRequiredText("title", input.Title); err != nil {
		return generateddb.Activity{}, err
	}
	if err := validateOptionalEnum("activity_type", input.ActivityType, activityTypes...); err != nil {
		return generateddb.Activity{}, err
	}
	if err := validateOptionalEnum("source", input.Source, activitySources...); err != nil {
		return generateddb.Activity{}, err
	}
	if input.Source != nil &&
		strings.TrimSpace(*input.Source) == "task_completion" &&
		!input.TaskID.Valid {
		return generateddb.Activity{}, fmt.Errorf(
			"%w: task_id is required for task_completion activities",
			ErrInvalidInput,
		)
	}
	if input.DurationMinutes != nil && *input.DurationMinutes < 0 {
		return generateddb.Activity{}, fmt.Errorf(
			"%w: duration_minutes cannot be negative",
			ErrInvalidInput,
		)
	}

	result, err := s.activities.CreateActivity(ctx, generateddb.CreateActivityParams{
		UserID:          userID,
		ApplicationID:   optionalUUID(input.ApplicationID),
		CompanyID:       optionalUUID(input.CompanyID),
		ProjectID:       optionalUUID(input.ProjectID),
		TaskID:          optionalUUID(input.TaskID),
		Title:           input.Title,
		Description:     optionalString(input.Description),
		ActivityType:    optionalString(input.ActivityType),
		DurationMinutes: input.DurationMinutes,
		Source:          optionalString(input.Source),
		OccurredAt:      input.OccurredAt,
		Tags:            input.Tags,
	})
	if err != nil {
		return generateddb.Activity{}, mapDatabaseError(fmt.Errorf("create activity: %w", err))
	}

	return result, nil
}

func (s *ActivityService) Get(
	ctx context.Context,
	id, userID pgtype.UUID,
) (generateddb.Activity, error) {
	result, err := s.activities.GetActivityByID(ctx, generateddb.GetActivityByIDParams{
		ID: id, UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return generateddb.Activity{}, ErrNotFound
	}
	if err != nil {
		return generateddb.Activity{}, fmt.Errorf("get activity: %w", err)
	}

	return result, nil
}

func (s *ActivityService) List(
	ctx context.Context,
	userID pgtype.UUID,
	input ListActivitiesInput,
) ([]generateddb.Activity, error) {
	if err := validatePagination(input.PageLimit, input.PageOffset); err != nil {
		return nil, err
	}
	if err := validateOptionalEnum("activity_type", input.ActivityType, activityTypes...); err != nil {
		return nil, err
	}
	if err := validateOptionalEnum("source", input.Source, activitySources...); err != nil {
		return nil, err
	}

	if input.PageLimit == 0 {
		input.PageLimit = 20
	}

	result, err := s.activities.ListActivities(ctx, generateddb.ListActivitiesParams{
		UserID:        userID,
		ActivityType:  optionalString(input.ActivityType),
		Source:        optionalString(input.Source),
		ApplicationID: optionalUUID(input.ApplicationID),
		TaskID:        optionalUUID(input.TaskID),
		OccurredFrom:  input.OccurredFrom,
		OccurredTo:    input.OccurredTo,
		PageOffset:    input.PageOffset,
		PageLimit:     input.PageLimit,
	})
	if err != nil {
		return nil, fmt.Errorf("list activities: %w", err)
	}

	return result, nil
}

func (s *ActivityService) Count(
	ctx context.Context,
	userID pgtype.UUID,
	input ListActivitiesInput,
) (int64, error) {
	if err := validatePagination(input.PageLimit, input.PageOffset); err != nil {
		return 0, err
	}
	if err := validateOptionalEnum("activity_type", input.ActivityType, activityTypes...); err != nil {
		return 0, err
	}
	if err := validateOptionalEnum("source", input.Source, activitySources...); err != nil {
		return 0, err
	}

	result, err := s.activities.CountActivities(ctx, generateddb.CountActivitiesParams{
		UserID:        userID,
		ActivityType:  optionalString(input.ActivityType),
		Source:        optionalString(input.Source),
		ApplicationID: optionalUUID(input.ApplicationID),
		TaskID:        optionalUUID(input.TaskID),
		OccurredFrom:  input.OccurredFrom,
		OccurredTo:    input.OccurredTo,
	})
	if err != nil {
		return 0, fmt.Errorf("count activities: %w", err)
	}

	return result, nil
}
