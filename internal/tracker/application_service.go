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

var manualApplicationEventTypes = []string{
	"note_added", "follow_up", "interview", "assessment", "other",
}

type ApplicationRepository interface {
	CreateApplication(context.Context, generateddb.CreateApplicationParams) (generateddb.Application, error)
	GetApplicationByID(context.Context, generateddb.GetApplicationByIDParams) (generateddb.Application, error)
	ListApplications(context.Context, generateddb.ListApplicationsParams) ([]generateddb.Application, error)
	CountApplications(context.Context, generateddb.CountApplicationsParams) (int64, error)
	UpdateApplication(context.Context, generateddb.UpdateApplicationParams) (generateddb.Application, error)
	ArchiveApplication(context.Context, generateddb.ArchiveApplicationParams) (int64, error)
	ListApplicationEvents(context.Context, generateddb.ListApplicationEventsParams) ([]generateddb.ApplicationEvent, error)
	CreateApplicationEvent(context.Context, generateddb.CreateApplicationEventParams) (generateddb.ApplicationEvent, error)
}

// CompanyLookup resolves a company scoped to an owner. It lets related
// services reject company IDs that belong to another user before writing.
type CompanyLookup interface {
	GetCompanyByID(context.Context, generateddb.GetCompanyByIDParams) (generateddb.Company, error)
}

type ApplicationService struct {
	applications         ApplicationRepository
	companies            CompanyLookup
	emailDeliveryEnabled bool
}

func NewApplicationService(
	repo ApplicationRepository,
	options ...ServiceOption,
) *ApplicationService {
	config := newServiceOptions(options)

	return &ApplicationService{
		applications:         repo,
		companies:            config.companies,
		emailDeliveryEnabled: config.emailDeliveryEnabled,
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

type CreateApplicationEventInput struct {
	EventType   string
	Description *string
	OccurredAt  pgtype.Timestamptz
}

type UpdateApplicationInput struct {
	CompanyID      patchField[pgtype.UUID]
	RoleTitle      patchField[string]
	EmploymentType patchField[string]
	WorkMode       patchField[string]
	Location       patchField[string]
	JobURL         patchField[string]
	Source         patchField[string]
	Status         patchField[string]
	Priority       patchField[string]
	DeadlineAt     patchField[pgtype.Timestamptz]
	AppliedAt      patchField[pgtype.Timestamptz]
	NextFollowUpAt patchField[pgtype.Timestamptz]
	ContactName    patchField[string]
	ContactEmail   patchField[string]
	Notes          patchField[string]
	Tags           patchField[[]string]
	Metadata       patchField[json.RawMessage]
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

	if err := s.validateCompanyOwnership(ctx, userID, input.CompanyID); err != nil {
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

// GetDetail returns the application together with its chronological event
// history. Ownership is checked before listing so a foreign application ID is
// reported as not found instead of an empty timeline.
func (s *ApplicationService) GetDetail(
	ctx context.Context,
	id, userID pgtype.UUID,
) (generateddb.Application, []generateddb.ApplicationEvent, error) {
	application, err := s.Get(ctx, id, userID)
	if err != nil {
		return generateddb.Application{}, nil, err
	}

	events, err := s.applications.ListApplicationEvents(
		ctx,
		generateddb.ListApplicationEventsParams{
			ApplicationID: id,
			UserID:        userID,
		},
	)
	if err != nil {
		return generateddb.Application{}, nil, fmt.Errorf("list application events: %w", err)
	}

	return application, events, nil
}

func (s *ApplicationService) CreateEvent(
	ctx context.Context,
	applicationID, userID pgtype.UUID,
	input CreateApplicationEventInput,
) (generateddb.ApplicationEvent, error) {
	eventType := strings.TrimSpace(input.EventType)
	if err := validateEnum("event_type", eventType, manualApplicationEventTypes...); err != nil {
		return generateddb.ApplicationEvent{}, err
	}

	description := ""
	if input.Description != nil {
		description = strings.TrimSpace(*input.Description)
	}
	if err := validateRequiredText("description", description); err != nil {
		return generateddb.ApplicationEvent{}, err
	}

	result, err := s.applications.CreateApplicationEvent(
		ctx,
		generateddb.CreateApplicationEventParams{
			UserID:        userID,
			ApplicationID: applicationID,
			EventType:     eventType,
			Description:   optionalString(&description),
			OccurredAt:    input.OccurredAt,
		},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return generateddb.ApplicationEvent{}, ErrNotFound
	}
	if err != nil {
		return generateddb.ApplicationEvent{}, fmt.Errorf("create application event: %w", err)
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
	if input.Version < 1 {
		return generateddb.Application{}, &ValidationError{Field: "version", Message: "version must be positive"}
	}

	existing, err := s.Get(ctx, id, userID)
	if err != nil {
		return generateddb.Application{}, err
	}

	if existing.Version != input.Version {
		return generateddb.Application{}, ErrVersionConflict
	}

	companyID := mergeUUID(input.CompanyID, existing.CompanyID)
	roleTitle := strings.TrimSpace(mergeString(input.RoleTitle, existing.RoleTitle))
	employmentType := mergeOptionalString(input.EmploymentType, existing.EmploymentType)
	workMode := mergeOptionalString(input.WorkMode, existing.WorkMode)
	location := mergeOptionalString(input.Location, existing.Location)
	jobURL := mergeOptionalString(input.JobURL, existing.JobUrl)
	source := mergeOptionalString(input.Source, existing.Source)
	status := strings.TrimSpace(mergeString(input.Status, existing.Status))
	priority := strings.TrimSpace(mergeString(input.Priority, existing.Priority))
	deadlineAt := mergeTimestamp(input.DeadlineAt, existing.DeadlineAt)
	appliedAt := mergeTimestamp(input.AppliedAt, existing.AppliedAt)
	nextFollowUpAt := mergeTimestamp(input.NextFollowUpAt, existing.NextFollowUpAt)
	contactName := mergeOptionalString(input.ContactName, existing.ContactName)
	contactEmail := mergeOptionalString(input.ContactEmail, existing.ContactEmail)
	notes := mergeString(input.Notes, existing.Notes)
	tags := mergeTags(input.Tags, existing.Tags)
	metadata := mergeMetadata(input.Metadata, existing.Metadata)

	if err := validateRequiredText("role_title", roleTitle); err != nil {
		return generateddb.Application{}, err
	}
	if err := validateEnum("status", status, applicationStatuses...); err != nil {
		return generateddb.Application{}, err
	}
	if err := validateEnum("priority", priority, priorities...); err != nil {
		return generateddb.Application{}, err
	}
	if err := validateOptionalEnum("work_mode", workMode, workModes...); err != nil {
		return generateddb.Application{}, err
	}

	if len(metadata) == 0 {
		metadata = []byte("{}")
	} else if !json.Valid(metadata) {
		return generateddb.Application{}, fmt.Errorf(
			"%w: metadata must contain valid JSON",
			ErrInvalidInput,
		)
	}

	if input.CompanyID.Present {
		if err := s.validateCompanyOwnership(ctx, userID, companyID); err != nil {
			return generateddb.Application{}, err
		}
	}

	result, err := s.applications.UpdateApplication(ctx, generateddb.UpdateApplicationParams{
		CompanyID:            optionalUUID(companyID),
		RoleTitle:            roleTitle,
		EmploymentType:       optionalString(employmentType),
		WorkMode:             optionalString(workMode),
		Location:             optionalString(location),
		JobUrl:               optionalString(jobURL),
		Source:               optionalString(source),
		Status:               status,
		Priority:             priority,
		DeadlineAt:           deadlineAt,
		AppliedAt:            appliedAt,
		NextFollowUpAt:       nextFollowUpAt,
		ContactName:          optionalString(contactName),
		ContactEmail:         optionalString(contactEmail),
		Notes:                notes,
		Tags:                 tags,
		Metadata:             metadata,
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

// validateCompanyOwnership returns ErrNotFound when the company is missing,
// archived, or owned by another user. Composite foreign keys enforce the same
// rule at the database layer, but checking first keeps the API response
// deterministic (404 rather than a constraint error).
func (s *ApplicationService) validateCompanyOwnership(
	ctx context.Context,
	userID, companyID pgtype.UUID,
) error {
	if s.companies == nil || !companyID.Valid {
		return nil
	}

	_, err := s.companies.GetCompanyByID(ctx, generateddb.GetCompanyByIDParams{
		ID:     companyID,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: company does not exist", ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("validate company ownership: %w", err)
	}

	return nil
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
