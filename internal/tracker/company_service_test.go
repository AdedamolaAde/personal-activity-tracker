package tracker

import (
	"context"
	"errors"
	"testing"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type companyRepoMock struct {
	createFn  func(context.Context, generateddb.CreateCompanyParams) (generateddb.Company, error)
	getFn     func(context.Context, generateddb.GetCompanyByIDParams) (generateddb.Company, error)
	listFn    func(context.Context, generateddb.ListCompaniesParams) ([]generateddb.Company, error)
	countFn   func(context.Context, generateddb.CountCompaniesParams) (int64, error)
	updateFn  func(context.Context, generateddb.UpdateCompanyParams) (generateddb.Company, error)
	archiveFn func(context.Context, generateddb.ArchiveCompanyParams) (int64, error)
}

func (m *companyRepoMock) CreateCompany(
	ctx context.Context,
	p generateddb.CreateCompanyParams,
) (generateddb.Company, error) {
	if m.createFn != nil {
		return m.createFn(ctx, p)
	}
	return generateddb.Company{}, nil
}

func (m *companyRepoMock) GetCompanyByID(
	ctx context.Context,
	p generateddb.GetCompanyByIDParams,
) (generateddb.Company, error) {
	if m.getFn != nil {
		return m.getFn(ctx, p)
	}
	return generateddb.Company{}, nil
}

func (m *companyRepoMock) ListCompanies(
	ctx context.Context,
	p generateddb.ListCompaniesParams,
) ([]generateddb.Company, error) {
	if m.listFn != nil {
		return m.listFn(ctx, p)
	}
	return []generateddb.Company{}, nil
}

func (m *companyRepoMock) CountCompanies(
	ctx context.Context,
	p generateddb.CountCompaniesParams,
) (int64, error) {
	if m.countFn != nil {
		return m.countFn(ctx, p)
	}
	return 0, nil
}

func (m *companyRepoMock) UpdateCompany(
	ctx context.Context,
	p generateddb.UpdateCompanyParams,
) (generateddb.Company, error) {
	if m.updateFn != nil {
		return m.updateFn(ctx, p)
	}
	return generateddb.Company{}, nil
}

func (m *companyRepoMock) ArchiveCompany(
	ctx context.Context,
	p generateddb.ArchiveCompanyParams,
) (int64, error) {
	if m.archiveFn != nil {
		return m.archiveFn(ctx, p)
	}
	return 1, nil
}

func TestCompanyCreateSuccess(t *testing.T) {
	var received generateddb.CreateCompanyParams

	repo := &companyRepoMock{
		createFn: func(_ context.Context, p generateddb.CreateCompanyParams) (generateddb.Company, error) {
			received = p
			return generateddb.Company{
				Name:        p.Name,
				WebsiteUrl:  p.WebsiteUrl,
				Tags:        p.Tags,
				WatchStatus: *p.WatchStatus,
			}, nil
		},
	}

	service := NewCompanyService(repo)
	result, err := service.Create(context.Background(), pgtype.UUID{}, CreateCompanyInput{
		Name:       "  Acme Corp  ",
		WebsiteURL: stringPtr(" https://acme.example "),
		Tags:       []string{"remote"},
	})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Name != "Acme Corp" {
		t.Fatalf("expected trimmed name, got %q", result.Name)
	}
	if received.WatchStatus == nil || *received.WatchStatus != "watching" {
		t.Fatalf("expected default watching status, got %v", received.WatchStatus)
	}
	if received.WebsiteUrl == nil || *received.WebsiteUrl != "https://acme.example" {
		t.Fatalf("expected normalized website URL, got %v", received.WebsiteUrl)
	}
	if len(received.Tags) != 1 || received.Tags[0] != "remote" {
		t.Fatalf("unexpected tags: %v", received.Tags)
	}
}

func TestCompanyCreateValidatesName(t *testing.T) {
	called := false
	repo := &companyRepoMock{
		createFn: func(context.Context, generateddb.CreateCompanyParams) (generateddb.Company, error) {
			called = true
			return generateddb.Company{}, nil
		},
	}

	service := NewCompanyService(repo)
	_, err := service.Create(context.Background(), pgtype.UUID{}, CreateCompanyInput{
		Name: "   ",
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if called {
		t.Fatal("repository should not be called for an invalid name")
	}
}

func TestCompanyCreateValidatesWatchStatus(t *testing.T) {
	called := false
	repo := &companyRepoMock{
		createFn: func(context.Context, generateddb.CreateCompanyParams) (generateddb.Company, error) {
			called = true
			return generateddb.Company{}, nil
		},
	}

	service := NewCompanyService(repo)
	_, err := service.Create(context.Background(), pgtype.UUID{}, CreateCompanyInput{
		Name:        "Acme",
		WatchStatus: stringPtr("unknown"),
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if called {
		t.Fatal("repository should not be called for an invalid watch status")
	}
}

func TestCompanyListDefaultsPageLimit(t *testing.T) {
	var received generateddb.ListCompaniesParams

	repo := &companyRepoMock{
		listFn: func(_ context.Context, p generateddb.ListCompaniesParams) ([]generateddb.Company, error) {
			received = p
			return []generateddb.Company{}, nil
		},
	}

	service := NewCompanyService(repo)
	_, err := service.List(context.Background(), pgtype.UUID{}, ListCompaniesInput{})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if received.PageLimit != 20 {
		t.Fatalf("expected default limit 20, got %d", received.PageLimit)
	}
}

func TestCompanyListValidatesWatchStatus(t *testing.T) {
	service := NewCompanyService(&companyRepoMock{})
	_, err := service.List(context.Background(), pgtype.UUID{}, ListCompaniesInput{
		WatchStatus: stringPtr("unknown"),
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestCompanyUpdatePreservesOmittedFields(t *testing.T) {
	var received generateddb.UpdateCompanyParams
	website := "https://acme.example"

	repo := &companyRepoMock{
		getFn: func(context.Context, generateddb.GetCompanyByIDParams) (generateddb.Company, error) {
			return generateddb.Company{
				Name:        "Acme",
				WebsiteUrl:  &website,
				Industry:    stringPtr("Software"),
				Location:    stringPtr("Remote"),
				Notes:       "existing notes",
				Tags:        []string{"remote"},
				WatchStatus: "watching",
				Version:     3,
			}, nil
		},
		updateFn: func(_ context.Context, p generateddb.UpdateCompanyParams) (generateddb.Company, error) {
			received = p
			return generateddb.Company{Name: p.Name, Version: p.Version + 1}, nil
		},
	}

	service := NewCompanyService(repo)
	_, err := service.Update(context.Background(), pgtype.UUID{}, pgtype.UUID{}, UpdateCompanyInput{
		Notes:   patchValue("updated notes"),
		Version: 3,
	})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if received.Name != "Acme" || received.Industry == nil || *received.Industry != "Software" {
		t.Fatalf("expected omitted fields to be preserved: %+v", received)
	}
	if received.Notes != "updated notes" {
		t.Fatalf("expected notes to change, got %q", received.Notes)
	}
	if received.WatchStatus != "watching" {
		t.Fatalf("expected watch status to be preserved, got %q", received.WatchStatus)
	}
	if len(received.Tags) != 1 || received.Tags[0] != "remote" {
		t.Fatalf("expected tags to be preserved, got %v", received.Tags)
	}
}

func TestCompanyUpdateClearsNullableField(t *testing.T) {
	var received generateddb.UpdateCompanyParams

	repo := &companyRepoMock{
		getFn: func(context.Context, generateddb.GetCompanyByIDParams) (generateddb.Company, error) {
			return generateddb.Company{
				Name:        "Acme",
				WebsiteUrl:  stringPtr("https://acme.example"),
				WatchStatus: "watching",
				Version:     1,
			}, nil
		},
		updateFn: func(_ context.Context, p generateddb.UpdateCompanyParams) (generateddb.Company, error) {
			received = p
			return generateddb.Company{Name: p.Name, Version: p.Version + 1}, nil
		},
	}

	service := NewCompanyService(repo)
	_, err := service.Update(context.Background(), pgtype.UUID{}, pgtype.UUID{}, UpdateCompanyInput{
		WebsiteURL: patchField[string]{Present: true, Null: true},
		Version:    1,
	})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if received.WebsiteUrl != nil {
		t.Fatalf("expected website URL to be cleared, got %v", received.WebsiteUrl)
	}
}

func TestCompanyUpdateVersionConflict(t *testing.T) {
	updateCalled := false

	repo := &companyRepoMock{
		getFn: func(context.Context, generateddb.GetCompanyByIDParams) (generateddb.Company, error) {
			return generateddb.Company{
				Name:        "Acme",
				WatchStatus: "watching",
				Version:     2,
			}, nil
		},
		updateFn: func(context.Context, generateddb.UpdateCompanyParams) (generateddb.Company, error) {
			updateCalled = true
			return generateddb.Company{}, nil
		},
	}

	service := NewCompanyService(repo)
	_, err := service.Update(context.Background(), pgtype.UUID{}, pgtype.UUID{}, UpdateCompanyInput{
		Version: 1,
	})

	if !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected ErrVersionConflict, got %v", err)
	}
	if updateCalled {
		t.Fatal("repository update should not be called for a stale version")
	}
}

func TestCompanyUpdateMissingRecord(t *testing.T) {
	repo := &companyRepoMock{
		getFn: func(context.Context, generateddb.GetCompanyByIDParams) (generateddb.Company, error) {
			return generateddb.Company{}, pgx.ErrNoRows
		},
	}

	service := NewCompanyService(repo)
	_, err := service.Update(context.Background(), pgtype.UUID{}, pgtype.UUID{}, UpdateCompanyInput{
		Version: 1,
	})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestCompanyArchiveNotFound(t *testing.T) {
	repo := &companyRepoMock{
		archiveFn: func(context.Context, generateddb.ArchiveCompanyParams) (int64, error) {
			return 0, nil
		},
	}

	service := NewCompanyService(repo)
	err := service.Archive(context.Background(), pgtype.UUID{}, pgtype.UUID{})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
