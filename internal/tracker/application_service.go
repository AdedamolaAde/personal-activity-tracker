package tracker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var applicationStatuses = []string{
	"saved", "preparing", "applied", "assessment",
	"interview", "offer", "rejected", "withdrawn", "archived",
}

var priorities = []string{"low", "medium", "high", "urgent"}

var workModes = []string{"remote", "hybrid", "onsite", "unknown"}

type ApplicationRepository interface {
	CreateApplication(context.Context, generateddb.CreateApplicationParams) (generateddb.Application, error)
	GetApplicationByID(context.Context, generateddb.GetApplicationByIDParams) (generateddb.Application, error)
	ListApplications(context.Context, generateddb.ListApplicationsParams) ([]generateddb.Application, error)
	CountApplications(context.Context, generateddb.CountApplicationsParams) (int64, error)
	UpdateApplication(context.Context, generateddb.UpdateApplicationParams) (generateddb.Application, error)
	ArchiveApplication(context.Context, generateddb.ArchiveApplicationParams) (int64, error)
}

type ApplicationService struct {
	applications         ApplicationRepository
	emailDeliveryEnabled bool
}

func NewApplicationService(
	repo ApplicationRepository,
	options ...ServiceOption,
) *ApplicationService {
	return &ApplicationService{
		applications:         repo,
		emailDeliveryEnabled: newServiceOptions(options).emailDeliveryEnabled,
	}
}

type CreateApplicationInput struct {
	CompanyID      pgtype.UUID
	RoleTitle      string
	EmploymentType *string
	WorkMode       *string
	Location       *string
	JobURL         *string
	Source         *string
	Status         *string
	Priority       *string
	DeadlineAt     pgtype.Timestamptz
	AppliedAt      pgtype.Timestamptz
	NextFollowUpAt pgtype.Timestamptz
	ContactName    *string
	ContactEmail   *string
	Notes          *string
	Tags           []string
	Metadata       []byte
}

type ListApplicationsInput struct {
	Status       *string
	Priority     *string
	CompanyID    pgtype.UUID
	DeadlineFrom pgtype.Timestamptz
	DeadlineTo   pgtype.Timestamptz
	SearchQuery  *string
	PageOffset   int32
	PageLimit    int32
}

type UpdateApplicationInput struct {
	CompanyID      pgtype.UUID
	RoleTitle      string
	EmploymentType *string
	WorkMode       *string
	Location       *string
	JobURL         *string
	Source         *string
	Status         string
	Priority       string
	DeadlineAt     pgtype.Timestamptz
	AppliedAt      pgtype.Timestamptz
	NextFollowUpAt pgtype.Timestamptz
	ContactName    *string
	ContactEmail   *string
	Notes          string
	Tags           []string
	Metadata       []byte
	Version        int32
}

func (s *ApplicationService) Create(
	ctx context.Context,
	userID pgtype.UUID,
	input CreateApplicationInput,
) (generateddb.Application, error) {
	input.RoleTitle = strings.TrimSpace(input.RoleTitle)

	if err := validateRequiredText("role_title", input.RoleTitle); err != nil {
		return generateddb.Application{}, err
	}

	if err := validateOptionalEnum("work_mode", input.WorkMode, workModes...); err != nil {
		return generateddb.Application{}, err
	}
	if err := validateOptionalEnum("status", input.Status, applicationStatuses...); err != nil {
		return generateddb.Application{}, err
	}
	if err := validateOptionalEnum("priority", input.Priority, priorities...); err != nil {
		return generateddb.Application{}, err
	}

	result, err := s.applications.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:               userID,
		CompanyID:            optionalUUID(input.CompanyID),
		RoleTitle:            input.RoleTitle,
		EmploymentType:       optionalString(input.EmploymentType),
		WorkMode:             optionalString(input.WorkMode),
		Location:             optionalString(input.Location),
		JobUrl:               optionalString(input.JobURL),
		Source:               optionalString(input.Source),
		Status:               optionalString(input.Status),
		Priority:             optionalString(input.Priority),
		DeadlineAt:           input.DeadlineAt,
		AppliedAt:            input.AppliedAt,
		NextFollowUpAt:       input.NextFollowUpAt,
		ContactName:          optionalString(input.ContactName),
		ContactEmail:         optionalString(input.ContactEmail),
		Notes:                optionalString(input.Notes),
		Tags:                 input.Tags,
		Metadata:             input.Metadata,
		EmailDeliveryEnabled: s.emailDeliveryEnabled,
	})
	if err != nil {
		return generateddb.Application{}, mapDatabaseError(fmt.Errorf("create application: %w", err))
	}

	return result, nil
}

func (s *ApplicationService) Get(
	ctx context.Context,
	id, userID pgtype.UUID,
) (generateddb.Application, error) {
	result, err := s.applications.GetApplicationByID(ctx, generateddb.GetApplicationByIDParams{
		ID: id, UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return generateddb.Application{}, ErrNotFound
	}
	if err != nil {
		return generateddb.Application{}, fmt.Errorf("get application: %w", err)
	}

	return result, nil
}

func (s *ApplicationService) List(
	ctx context.Context,
	userID pgtype.UUID,
	input ListApplicationsInput,
) ([]generateddb.Application, error) {
	if err := validatePagination(input.PageLimit, input.PageOffset); err != nil {
		return nil, err
	}
	if err := validateOptionalEnum("status", input.Status, applicationStatuses...); err != nil {
		return nil, err
	}
	if err := validateOptionalEnum("priority", input.Priority, priorities...); err != nil {
		return nil, err
	}

	if input.PageLimit == 0 {
		input.PageLimit = 20
	}

	result, err := s.applications.ListApplications(ctx, generateddb.ListApplicationsParams{
		UserID:       userID,
		Status:       optionalString(input.Status),
		Priority:     optionalString(input.Priority),
		CompanyID:    optionalUUID(input.CompanyID),
		DeadlineFrom: input.DeadlineFrom,
		DeadlineTo:   input.DeadlineTo,
		SearchQuery:  optionalString(input.SearchQuery),
		PageOffset:   input.PageOffset,
		PageLimit:    input.PageLimit,
	})
	if err != nil {
		return nil, fmt.Errorf("list applications: %w", err)
	}

	return result, nil
}

func (s *ApplicationService) Count(
	ctx context.Context,
	userID pgtype.UUID,
	input ListApplicationsInput,
) (int64, error) {
	if err := validatePagination(input.PageLimit, input.PageOffset); err != nil {
		return 0, err
	}
	if err := validateOptionalEnum("status", input.Status, applicationStatuses...); err != nil {
		return 0, err
	}
	if err := validateOptionalEnum("priority", input.Priority, priorities...); err != nil {
		return 0, err
	}

	result, err := s.applications.CountApplications(ctx, generateddb.CountApplicationsParams{
		UserID:       userID,
		Status:       optionalString(input.Status),
		Priority:     optionalString(input.Priority),
		CompanyID:    optionalUUID(input.CompanyID),
		DeadlineFrom: input.DeadlineFrom,
		DeadlineTo:   input.DeadlineTo,
		SearchQuery:  optionalString(input.SearchQuery),
	})
	if err != nil {
		return 0, fmt.Errorf("count applications: %w", err)
	}

	return result, nil
}

func (s *ApplicationService) Update(
	ctx context.Context,
	id, userID pgtype.UUID,
	input UpdateApplicationInput,
) (generateddb.Application, error) {
	input.RoleTitle = strings.TrimSpace(input.RoleTitle)
	input.Status = strings.TrimSpace(input.Status)
	input.Priority = strings.TrimSpace(input.Priority)

	if err := validateRequiredText("role_title", input.RoleTitle); err != nil {
		return generateddb.Application{}, err
	}
	if err := validateEnum("status", input.Status, applicationStatuses...); err != nil {
		return generateddb.Application{}, err
	}
	if err := validateEnum("priority", input.Priority, priorities...); err != nil {
		return generateddb.Application{}, err
	}
	if err := validateOptionalEnum("work_mode", input.WorkMode, workModes...); err != nil {
		return generateddb.Application{}, err
	}
	if input.Version < 1 {
		return generateddb.Application{}, &ValidationError{Field: "version", Message: "version must be positive"}
	}

	if len(input.Metadata) == 0 {
		input.Metadata = []byte("{}")
	} else if !json.Valid(input.Metadata) {
		return generateddb.Application{}, fmt.Errorf(
			"%w: metadata must contain valid JSON",
			ErrInvalidInput,
		)
	}

	if input.Tags == nil {
		input.Tags = []string{}
	}

	result, err := s.applications.UpdateApplication(ctx, generateddb.UpdateApplicationParams{
		CompanyID:            optionalUUID(input.CompanyID),
		RoleTitle:            input.RoleTitle,
		EmploymentType:       optionalString(input.EmploymentType),
		WorkMode:             optionalString(input.WorkMode),
		Location:             optionalString(input.Location),
		JobUrl:               optionalString(input.JobURL),
		Source:               optionalString(input.Source),
		Status:               input.Status,
		Priority:             input.Priority,
		DeadlineAt:           input.DeadlineAt,
		AppliedAt:            input.AppliedAt,
		NextFollowUpAt:       input.NextFollowUpAt,
		ContactName:          optionalString(input.ContactName),
		ContactEmail:         optionalString(input.ContactEmail),
		Notes:                input.Notes,
		Tags:                 input.Tags,
		Metadata:             input.Metadata,
		ID:                   id,
		UserID:               userID,
		Version:              input.Version,
		EmailDeliveryEnabled: s.emailDeliveryEnabled,
	})

	if errors.Is(err, pgx.ErrNoRows) {
		_, lookupErr := s.applications.GetApplicationByID(
			ctx,
			generateddb.GetApplicationByIDParams{
				ID:     id,
				UserID: userID,
			},
		)

		if errors.Is(lookupErr, pgx.ErrNoRows) {
			return generateddb.Application{}, ErrNotFound
		}
		if lookupErr != nil {
			return generateddb.Application{}, fmt.Errorf(
				"check application after update: %w",
				lookupErr,
			)
		}

		return generateddb.Application{}, ErrVersionConflict
	}

	if err != nil {
		return generateddb.Application{}, mapDatabaseError(fmt.Errorf("update application: %w", err))
	}

	return result, nil
}

func (s *ApplicationService) Archive(
	ctx context.Context,
	id, userID pgtype.UUID,
) error {
	rows, err := s.applications.ArchiveApplication(ctx, generateddb.ArchiveApplicationParams{
		ID: id, UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("archive application: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}

	return nil
}
