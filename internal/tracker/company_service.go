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

var companyWatchStatuses = []string{
	"watching",
	"interested",
	"not_interested",
	"archived",
}

type CompanyRepository interface {
	CreateCompany(context.Context, generateddb.CreateCompanyParams) (generateddb.Company, error)
	GetCompanyByID(context.Context, generateddb.GetCompanyByIDParams) (generateddb.Company, error)
	ListCompanies(context.Context, generateddb.ListCompaniesParams) ([]generateddb.Company, error)
	CountCompanies(context.Context, generateddb.CountCompaniesParams) (int64, error)
	UpdateCompany(context.Context, generateddb.UpdateCompanyParams) (generateddb.Company, error)
	ArchiveCompany(context.Context, generateddb.ArchiveCompanyParams) (int64, error)
}

type CompanyService struct {
	companies CompanyRepository
}

func NewCompanyService(repo CompanyRepository) *CompanyService {
	return &CompanyService{companies: repo}
}

type CreateCompanyInput struct {
	Name        string
	WebsiteURL  *string
	CareersURL  *string
	LinkedInURL *string
	Industry    *string
	Location    *string
	Notes       *string
	Tags        []string
	WatchStatus *string
}

type ListCompaniesInput struct {
	WatchStatus *string
	Tag         *string
	SearchQuery *string
	PageOffset  int32
	PageLimit   int32
}

type UpdateCompanyInput struct {
	Name        patchField[string]
	WebsiteURL  patchField[string]
	CareersURL  patchField[string]
	LinkedInURL patchField[string]
	Industry    patchField[string]
	Location    patchField[string]
	Notes       patchField[string]
	Tags        patchField[[]string]
	WatchStatus patchField[string]
	Version     int32
}

func (s *CompanyService) Create(
	ctx context.Context,
	userID pgtype.UUID,
	input CreateCompanyInput,
) (generateddb.Company, error) {
	input.Name = strings.TrimSpace(input.Name)

	if err := validateRequiredText("name", input.Name); err != nil {
		return generateddb.Company{}, err
	}
	if err := validateOptionalEnum("watch_status", input.WatchStatus, companyWatchStatuses...); err != nil {
		return generateddb.Company{}, err
	}

	if input.WatchStatus == nil {
		input.WatchStatus = companyWatchStatusDefault()
	}
	if input.Tags == nil {
		input.Tags = []string{}
	}

	result, err := s.companies.CreateCompany(ctx, generateddb.CreateCompanyParams{
		UserID:      userID,
		Name:        input.Name,
		WebsiteUrl:  optionalString(input.WebsiteURL),
		CareersUrl:  optionalString(input.CareersURL),
		LinkedinUrl: optionalString(input.LinkedInURL),
		Industry:    optionalString(input.Industry),
		Location:    optionalString(input.Location),
		Notes:       optionalString(input.Notes),
		Tags:        input.Tags,
		WatchStatus: optionalString(input.WatchStatus),
	})
	if err != nil {
		return generateddb.Company{}, mapDatabaseError(fmt.Errorf("create company: %w", err))
	}

	return result, nil
}

func (s *CompanyService) Get(
	ctx context.Context,
	id, userID pgtype.UUID,
) (generateddb.Company, error) {
	result, err := s.companies.GetCompanyByID(ctx, generateddb.GetCompanyByIDParams{
		ID:     id,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return generateddb.Company{}, ErrNotFound
	}
	if err != nil {
		return generateddb.Company{}, fmt.Errorf("get company: %w", err)
	}

	return result, nil
}

func (s *CompanyService) List(
	ctx context.Context,
	userID pgtype.UUID,
	input ListCompaniesInput,
) ([]generateddb.Company, error) {
	if err := validatePagination(input.PageLimit, input.PageOffset); err != nil {
		return nil, err
	}
	if err := validateOptionalEnum("watch_status", input.WatchStatus, companyWatchStatuses...); err != nil {
		return nil, err
	}

	if input.PageLimit == 0 {
		input.PageLimit = 20
	}

	result, err := s.companies.ListCompanies(ctx, generateddb.ListCompaniesParams{
		UserID:      userID,
		WatchStatus: optionalString(input.WatchStatus),
		Tag:         optionalString(input.Tag),
		SearchQuery: optionalString(input.SearchQuery),
		PageOffset:  input.PageOffset,
		PageLimit:   input.PageLimit,
	})
	if err != nil {
		return nil, fmt.Errorf("list companies: %w", err)
	}

	return result, nil
}

func (s *CompanyService) Count(
	ctx context.Context,
	userID pgtype.UUID,
	input ListCompaniesInput,
) (int64, error) {
	if err := validatePagination(input.PageLimit, input.PageOffset); err != nil {
		return 0, err
	}
	if err := validateOptionalEnum("watch_status", input.WatchStatus, companyWatchStatuses...); err != nil {
		return 0, err
	}

	result, err := s.companies.CountCompanies(ctx, generateddb.CountCompaniesParams{
		UserID:      userID,
		WatchStatus: optionalString(input.WatchStatus),
		Tag:         optionalString(input.Tag),
		SearchQuery: optionalString(input.SearchQuery),
	})
	if err != nil {
		return 0, fmt.Errorf("count companies: %w", err)
	}

	return result, nil
}

func (s *CompanyService) Update(
	ctx context.Context,
	id, userID pgtype.UUID,
	input UpdateCompanyInput,
) (generateddb.Company, error) {
	if input.Version < 1 {
		return generateddb.Company{}, &ValidationError{Field: "version", Message: "version must be positive"}
	}

	existing, err := s.Get(ctx, id, userID)
	if err != nil {
		return generateddb.Company{}, err
	}

	if existing.Version != input.Version {
		return generateddb.Company{}, ErrVersionConflict
	}

	name := strings.TrimSpace(mergeString(input.Name, existing.Name))
	websiteURL := mergeOptionalString(input.WebsiteURL, existing.WebsiteUrl)
	careersURL := mergeOptionalString(input.CareersURL, existing.CareersUrl)
	linkedInURL := mergeOptionalString(input.LinkedInURL, existing.LinkedinUrl)
	industry := mergeOptionalString(input.Industry, existing.Industry)
	location := mergeOptionalString(input.Location, existing.Location)
	notes := mergeString(input.Notes, existing.Notes)
	tags := mergeTags(input.Tags, existing.Tags)
	watchStatus := strings.TrimSpace(mergeString(input.WatchStatus, existing.WatchStatus))

	if err := validateRequiredText("name", name); err != nil {
		return generateddb.Company{}, err
	}
	if err := validateEnum("watch_status", watchStatus, companyWatchStatuses...); err != nil {
		return generateddb.Company{}, err
	}

	result, err := s.companies.UpdateCompany(ctx, generateddb.UpdateCompanyParams{
		Name:        name,
		WebsiteUrl:  optionalString(websiteURL),
		CareersUrl:  optionalString(careersURL),
		LinkedinUrl: optionalString(linkedInURL),
		Industry:    optionalString(industry),
		Location:    optionalString(location),
		Notes:       notes,
		Tags:        tags,
		WatchStatus: watchStatus,
		ID:          id,
		UserID:      userID,
		Version:     input.Version,
	})

	if errors.Is(err, pgx.ErrNoRows) {
		_, lookupErr := s.companies.GetCompanyByID(
			ctx,
			generateddb.GetCompanyByIDParams{
				ID:     id,
				UserID: userID,
			},
		)

		if errors.Is(lookupErr, pgx.ErrNoRows) {
			return generateddb.Company{}, ErrNotFound
		}
		if lookupErr != nil {
			return generateddb.Company{}, fmt.Errorf(
				"check company after update: %w",
				lookupErr,
			)
		}

		return generateddb.Company{}, ErrVersionConflict
	}

	if err != nil {
		return generateddb.Company{}, mapDatabaseError(fmt.Errorf("update company: %w", err))
	}

	return result, nil
}

func (s *CompanyService) Archive(
	ctx context.Context,
	id, userID pgtype.UUID,
) error {
	rows, err := s.companies.ArchiveCompany(ctx, generateddb.ArchiveCompanyParams{
		ID:     id,
		UserID: userID,
	})
	if err != nil {
		return fmt.Errorf("archive company: %w", err)
	}
	if rows == 0 {
		return ErrNotFound
	}

	return nil
}

func companyWatchStatusDefault() *string {
	status := "watching"
	return &status
}
