package db_test

import (
	"errors"
	"testing"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
)

func TestCompaniesQueriesIntegration(t *testing.T) {
	ctx, pool, queries := openTrackerTestPool(t)
	owner := createDisposableUser(t, ctx, pool, queries, "companies-owner")
	other := createDisposableUser(t, ctx, pool, queries, "companies-other")

	company, err := queries.CreateCompany(ctx, generateddb.CreateCompanyParams{
		UserID:      owner.ID,
		Name:        "Acme Corp",
		WebsiteUrl:  strPtr("https://acme.example.invalid"),
		CareersUrl:  strPtr("https://acme.example.invalid/careers"),
		LinkedinUrl: strPtr("https://linkedin.example.invalid/acme"),
		Industry:    strPtr("Software"),
		Location:    strPtr("Remote"),
		Notes:       strPtr("Strong Go team"),
		Tags:        []string{"backend", "remote"},
		WatchStatus: strPtr("interested"),
	})
	if err != nil {
		t.Fatalf("create company: %v", err)
	}
	if company.Version != 1 || company.WatchStatus != "interested" {
		t.Fatalf("unexpected company defaults: version=%d watch_status=%q", company.Version, company.WatchStatus)
	}
	if len(company.Tags) != 2 || company.Tags[0] != "backend" {
		t.Fatalf("unexpected company tags: %v", company.Tags)
	}

	minimal, err := queries.CreateCompany(ctx, generateddb.CreateCompanyParams{
		UserID: owner.ID,
		Name:   "Beta Studio",
	})
	if err != nil {
		t.Fatalf("create minimal company: %v", err)
	}
	if minimal.WatchStatus != "watching" || minimal.Version != 1 || len(minimal.Tags) != 0 {
		t.Fatalf("unexpected minimal company defaults: %+v", minimal)
	}

	// Owner get succeeds; cross-user get returns ErrNoRows.
	fetched, err := queries.GetCompanyByID(ctx, generateddb.GetCompanyByIDParams{
		ID:     company.ID,
		UserID: owner.ID,
	})
	if err != nil {
		t.Fatalf("get company by ID: %v", err)
	}
	if fetched.ID != company.ID || fetched.Name != company.Name {
		t.Fatalf("unexpected fetched company: %+v", fetched)
	}

	_, err = queries.GetCompanyByID(ctx, generateddb.GetCompanyByIDParams{
		ID:     company.ID,
		UserID: other.ID,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected pgx.ErrNoRows for cross-user get company, got %v", err)
	}

	// Name search, watch status, and tag filters narrow results.
	searchResults, err := queries.ListCompanies(ctx, generateddb.ListCompaniesParams{
		UserID:      owner.ID,
		SearchQuery: strPtr("acme"),
		PageOffset:  0,
		PageLimit:   20,
	})
	if err != nil {
		t.Fatalf("search companies: %v", err)
	}
	if len(searchResults) != 1 || searchResults[0].ID != company.ID {
		t.Fatalf("expected 1 name match, got %d", len(searchResults))
	}

	interestedResults, err := queries.ListCompanies(ctx, generateddb.ListCompaniesParams{
		UserID:      owner.ID,
		WatchStatus: strPtr("interested"),
		PageOffset:  0,
		PageLimit:   20,
	})
	if err != nil {
		t.Fatalf("list interested companies: %v", err)
	}
	if len(interestedResults) != 1 || interestedResults[0].ID != company.ID {
		t.Fatalf("expected 1 interested company, got %d", len(interestedResults))
	}

	tagResults, err := queries.ListCompanies(ctx, generateddb.ListCompaniesParams{
		UserID:     owner.ID,
		Tag:        strPtr("remote"),
		PageOffset: 0,
		PageLimit:  20,
	})
	if err != nil {
		t.Fatalf("list companies by tag: %v", err)
	}
	if len(tagResults) != 1 || tagResults[0].ID != company.ID {
		t.Fatalf("expected 1 company with remote tag, got %d", len(tagResults))
	}

	otherResults, err := queries.ListCompanies(ctx, generateddb.ListCompaniesParams{
		UserID:     other.ID,
		PageOffset: 0,
		PageLimit:  20,
	})
	if err != nil {
		t.Fatalf("list other companies: %v", err)
	}
	if len(otherResults) != 0 {
		t.Fatalf("expected no companies for other user, got %d", len(otherResults))
	}

	// Updating with the current version bumps it.
	updated, err := queries.UpdateCompany(ctx, generateddb.UpdateCompanyParams{
		Name:        "Acme Corp",
		WebsiteUrl:  strPtr("https://acme.example.invalid"),
		CareersUrl:  strPtr("https://acme.example.invalid/careers"),
		LinkedinUrl: strPtr("https://linkedin.example.invalid/acme"),
		Industry:    strPtr("Software"),
		Location:    strPtr("Lagos"),
		Notes:       "Interview scheduled",
		Tags:        []string{"backend"},
		WatchStatus: "watching",
		ID:          company.ID,
		UserID:      owner.ID,
		Version:     company.Version,
	})
	if err != nil {
		t.Fatalf("update company: %v", err)
	}
	if updated.Version != 2 || updated.WatchStatus != "watching" || updated.Location == nil || *updated.Location != "Lagos" {
		t.Fatalf("unexpected updated company: %+v", updated)
	}

	// Stale version is rejected without changing the row.
	_, err = queries.UpdateCompany(ctx, generateddb.UpdateCompanyParams{
		Name:        "Stale write",
		WatchStatus: "watching",
		Tags:        []string{},
		ID:          company.ID,
		UserID:      owner.ID,
		Version:     company.Version,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected pgx.ErrNoRows for stale update, got %v", err)
	}

	// Applications can reference the owner's company.
	application, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:    owner.ID,
		CompanyID: company.ID,
		RoleTitle: "Platform Engineer",
	})
	if err != nil {
		t.Fatalf("create application linked to company: %v", err)
	}
	if !application.CompanyID.Valid || application.CompanyID != company.ID {
		t.Fatalf("expected application to link to company, got %v", application.CompanyID)
	}

	// A different user cannot link the owner's company.
	_, err = queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:    other.ID,
		CompanyID: company.ID,
		RoleTitle: "Cross-tenant company link",
	})
	assertPGErrorCode(t, err, "23503")

	otherApplication, err := queries.CreateApplication(ctx, generateddb.CreateApplicationParams{
		UserID:    other.ID,
		RoleTitle: "Other application",
	})
	if err != nil {
		t.Fatalf("create other application: %v", err)
	}

	_, err = queries.UpdateApplication(ctx, generateddb.UpdateApplicationParams{
		CompanyID: company.ID,
		RoleTitle: otherApplication.RoleTitle,
		Status:    otherApplication.Status,
		Priority:  otherApplication.Priority,
		Notes:     "",
		Tags:      []string{},
		Metadata:  []byte(`{}`),
		ID:        otherApplication.ID,
		UserID:    other.ID,
		Version:   otherApplication.Version,
	})
	assertPGErrorCode(t, err, "23503")

	// Updating to the owner's own company succeeds.
	linked, err := queries.UpdateApplication(ctx, generateddb.UpdateApplicationParams{
		CompanyID: company.ID,
		RoleTitle: application.RoleTitle,
		Status:    application.Status,
		Priority:  application.Priority,
		Notes:     "",
		Tags:      []string{},
		Metadata:  []byte(`{}`),
		ID:        application.ID,
		UserID:    owner.ID,
		Version:   application.Version,
	})
	if err != nil {
		t.Fatalf("update application company: %v", err)
	}
	if !linked.CompanyID.Valid || linked.CompanyID != company.ID {
		t.Fatalf("expected updated application to link to company, got %v", linked.CompanyID)
	}

	// Archiving hides the company and is idempotent.
	rows, err := queries.ArchiveCompany(ctx, generateddb.ArchiveCompanyParams{
		ID:     minimal.ID,
		UserID: owner.ID,
	})
	if err != nil {
		t.Fatalf("archive company: %v", err)
	}
	if rows != 1 {
		t.Fatalf("expected 1 archived company, got %d", rows)
	}

	_, err = queries.GetCompanyByID(ctx, generateddb.GetCompanyByIDParams{
		ID:     minimal.ID,
		UserID: owner.ID,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected archived company to be hidden, got %v", err)
	}

	rows, err = queries.ArchiveCompany(ctx, generateddb.ArchiveCompanyParams{
		ID:     minimal.ID,
		UserID: owner.ID,
	})
	if err != nil {
		t.Fatalf("archive company twice: %v", err)
	}
	if rows != 0 {
		t.Fatalf("expected second archive to affect 0 rows, got %d", rows)
	}
}
