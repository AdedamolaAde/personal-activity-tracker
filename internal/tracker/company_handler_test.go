package tracker

import (
	"context"
	"net/http"
	"testing"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
)

func newCompanyTestHandler(repo CompanyRepository) *CompanyHandler {
	return NewCompanyHandler(NewCompanyService(repo))
}

func TestCreateCompanyHandlerSuccess(t *testing.T) {
	var received generateddb.CreateCompanyParams

	repo := &companyRepoMock{
		createFn: func(_ context.Context, params generateddb.CreateCompanyParams) (generateddb.Company, error) {
			received = params

			notes := ""
			if params.Notes != nil {
				notes = *params.Notes
			}

			watchStatus := "watching"
			if params.WatchStatus != nil {
				watchStatus = *params.WatchStatus
			}

			return generateddb.Company{
				ID:          handlerTestRecordID,
				UserID:      params.UserID,
				Name:        params.Name,
				WebsiteUrl:  params.WebsiteUrl,
				CareersUrl:  params.CareersUrl,
				LinkedinUrl: params.LinkedinUrl,
				Industry:    params.Industry,
				Location:    params.Location,
				Notes:       notes,
				Tags:        params.Tags,
				WatchStatus: watchStatus,
				Version:     1,
			}, nil
		},
	}

	handler := newCompanyTestHandler(repo)
	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPost,
		"/companies",
		"/companies",
		`{
			"name":"Acme Corp",
			"website_url":"https://acme.example",
			"industry":"Software",
			"tags":["remote","backend"]
		}`,
		handler.CreateCompany,
	)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d: %s", recorder.Code, recorder.Body.String())
	}

	if received.UserID != handlerTestUserID {
		t.Fatal("expected authenticated user ID to reach the service")
	}
	if received.WatchStatus == nil || *received.WatchStatus != "watching" {
		t.Fatalf("expected default watching status, got %v", received.WatchStatus)
	}

	response := decodeHandlerResponse[companyResponse](t, recorder)
	if response.Name != "Acme Corp" || response.WatchStatus != "watching" {
		t.Fatalf("unexpected company response: %+v", response)
	}
	if len(response.Tags) != 2 {
		t.Fatalf("unexpected tags: %v", response.Tags)
	}
}

func TestCreateCompanyHandlerValidationErrorFields(t *testing.T) {
	handler := newCompanyTestHandler(&companyRepoMock{})
	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPost,
		"/companies",
		"/companies",
		`{"name":"   "}`,
		handler.CreateCompany,
	)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", recorder.Code, recorder.Body.String())
	}

	envelope := decodeHandlerError(t, recorder)
	if envelope.Error.Code != "VALIDATION_FAILED" {
		t.Fatalf("unexpected error code: %q", envelope.Error.Code)
	}
	if envelope.Error.Fields["name"] == "" {
		t.Fatalf("expected name field detail, got %+v", envelope.Error.Fields)
	}
}

func TestListCompaniesHandlerSuccess(t *testing.T) {
	var received generateddb.ListCompaniesParams

	repo := &companyRepoMock{
		listFn: func(_ context.Context, params generateddb.ListCompaniesParams) ([]generateddb.Company, error) {
			received = params
			return []generateddb.Company{{
				ID:          handlerTestRecordID,
				UserID:      params.UserID,
				Name:        "Acme Corp",
				Notes:       "",
				Tags:        []string{"remote"},
				WatchStatus: "interested",
				Version:     1,
			}}, nil
		},
		countFn: func(context.Context, generateddb.CountCompaniesParams) (int64, error) {
			return 12, nil
		},
	}

	handler := newCompanyTestHandler(repo)
	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/companies",
		"/companies?watch_status=interested&tag=remote&search=acme&limit=5&offset=10",
		"",
		handler.ListCompanies,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	if received.WatchStatus == nil || *received.WatchStatus != "interested" {
		t.Fatalf("unexpected watch status filter: %v", received.WatchStatus)
	}
	if received.Tag == nil || *received.Tag != "remote" {
		t.Fatalf("unexpected tag filter: %v", received.Tag)
	}
	if received.SearchQuery == nil || *received.SearchQuery != "acme" {
		t.Fatalf("unexpected search filter: %v", received.SearchQuery)
	}
	if received.PageLimit != 5 || received.PageOffset != 10 {
		t.Fatalf("unexpected pagination: limit=%d offset=%d", received.PageLimit, received.PageOffset)
	}

	envelope := decodeHandlerEnvelope[[]companyResponse](t, recorder)
	if len(envelope.Data) != 1 || envelope.Data[0].Name != "Acme Corp" {
		t.Fatalf("unexpected company list: %+v", envelope.Data)
	}
	assertListMeta(t, envelope.Meta.Page, envelope.Meta.PageSize, envelope.Meta.Total, 3, 5, 12)
}

func TestGetCompanyHandlerSuccess(t *testing.T) {
	repo := &companyRepoMock{
		getFn: func(_ context.Context, params generateddb.GetCompanyByIDParams) (generateddb.Company, error) {
			return generateddb.Company{
				ID:          params.ID,
				UserID:      params.UserID,
				Name:        "Acme Corp",
				Notes:       "",
				Tags:        []string{},
				WatchStatus: "watching",
				Version:     7,
			}, nil
		},
	}

	handler := newCompanyTestHandler(repo)
	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/companies/{companyID}",
		"/companies/"+handlerTestRecordID.String(),
		"",
		handler.GetCompany,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("ETag") != `"7"` {
		t.Fatalf("expected ETag \"7\", got %q", recorder.Header().Get("ETag"))
	}
}

func TestGetCompanyHandlerNotFound(t *testing.T) {
	repo := &companyRepoMock{
		getFn: func(context.Context, generateddb.GetCompanyByIDParams) (generateddb.Company, error) {
			return generateddb.Company{}, pgx.ErrNoRows
		},
	}

	handler := newCompanyTestHandler(repo)
	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/companies/{companyID}",
		"/companies/"+handlerTestRecordID.String(),
		"",
		handler.GetCompany,
	)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestUpdateCompanyHandlerSuccess(t *testing.T) {
	var received generateddb.UpdateCompanyParams

	repo := &companyRepoMock{
		getFn: func(_ context.Context, params generateddb.GetCompanyByIDParams) (generateddb.Company, error) {
			return generateddb.Company{
				ID:          params.ID,
				UserID:      params.UserID,
				Name:        "Acme Corp",
				Industry:    stringPtr("Software"),
				WatchStatus: "watching",
				Notes:       "existing notes",
				Tags:        []string{"remote"},
				Version:     2,
			}, nil
		},
		updateFn: func(_ context.Context, params generateddb.UpdateCompanyParams) (generateddb.Company, error) {
			received = params
			return generateddb.Company{
				ID:          params.ID,
				UserID:      params.UserID,
				Name:        params.Name,
				Industry:    params.Industry,
				Notes:       params.Notes,
				Tags:        params.Tags,
				WatchStatus: params.WatchStatus,
				Version:     params.Version + 1,
			}, nil
		},
	}

	handler := newCompanyTestHandler(repo)
	recorder := performAuthenticatedHandlerRequestWithHeaders(
		t,
		http.MethodPatch,
		"/companies/{companyID}",
		"/companies/"+handlerTestRecordID.String(),
		`{"watch_status":"interested"}`,
		map[string]string{"If-Match": `"2"`},
		handler.UpdateCompany,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if received.Name != "Acme Corp" || received.Industry == nil || *received.Industry != "Software" {
		t.Fatalf("expected omitted fields to be preserved: %+v", received)
	}
	if received.WatchStatus != "interested" {
		t.Fatalf("expected watch status to change, got %q", received.WatchStatus)
	}
	if recorder.Header().Get("ETag") != `"3"` {
		t.Fatalf("expected ETag \"3\", got %q", recorder.Header().Get("ETag"))
	}
}

func TestUpdateCompanyHandlerRequiresIfMatch(t *testing.T) {
	repositoryCalled := false

	repo := &companyRepoMock{
		getFn: func(context.Context, generateddb.GetCompanyByIDParams) (generateddb.Company, error) {
			repositoryCalled = true
			return generateddb.Company{Version: 1}, nil
		},
		updateFn: func(context.Context, generateddb.UpdateCompanyParams) (generateddb.Company, error) {
			repositoryCalled = true
			return generateddb.Company{}, nil
		},
	}

	handler := newCompanyTestHandler(repo)
	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPatch,
		"/companies/{companyID}",
		"/companies/"+handlerTestRecordID.String(),
		`{"notes":"Updated"}`,
		handler.UpdateCompany,
	)

	if recorder.Code != http.StatusPreconditionRequired {
		t.Fatalf("expected status 428, got %d: %s", recorder.Code, recorder.Body.String())
	}

	envelope := decodeHandlerError(t, recorder)
	if envelope.Error.Code != "PRECONDITION_REQUIRED" {
		t.Fatalf("unexpected error code: %q", envelope.Error.Code)
	}
	if repositoryCalled {
		t.Fatal("repository should not be called without If-Match")
	}
}

func TestUpdateCompanyHandlerRejectsStaleVersion(t *testing.T) {
	updateCalled := false

	repo := &companyRepoMock{
		getFn: func(context.Context, generateddb.GetCompanyByIDParams) (generateddb.Company, error) {
			return generateddb.Company{
				Name:        "Acme Corp",
				WatchStatus: "watching",
				Version:     2,
			}, nil
		},
		updateFn: func(context.Context, generateddb.UpdateCompanyParams) (generateddb.Company, error) {
			updateCalled = true
			return generateddb.Company{}, nil
		},
	}

	handler := newCompanyTestHandler(repo)
	recorder := performAuthenticatedHandlerRequestWithHeaders(
		t,
		http.MethodPatch,
		"/companies/{companyID}",
		"/companies/"+handlerTestRecordID.String(),
		`{"watch_status":"interested"}`,
		map[string]string{"If-Match": `"1"`},
		handler.UpdateCompany,
	)

	if recorder.Code != http.StatusPreconditionFailed {
		t.Fatalf("expected status 412, got %d: %s", recorder.Code, recorder.Body.String())
	}

	envelope := decodeHandlerError(t, recorder)
	if envelope.Error.Code != "VERSION_CONFLICT" {
		t.Fatalf("unexpected error code: %q", envelope.Error.Code)
	}
	if updateCalled {
		t.Fatal("repository update should not be called for a stale version")
	}
}

func TestArchiveCompanyHandlerSuccess(t *testing.T) {
	var received generateddb.ArchiveCompanyParams

	repo := &companyRepoMock{
		archiveFn: func(_ context.Context, params generateddb.ArchiveCompanyParams) (int64, error) {
			received = params
			return 1, nil
		},
	}

	handler := newCompanyTestHandler(repo)
	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodDelete,
		"/companies/{companyID}",
		"/companies/"+handlerTestRecordID.String(),
		"",
		handler.ArchiveCompany,
	)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected status 204, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if received.ID != handlerTestRecordID || received.UserID != handlerTestUserID {
		t.Fatal("expected company ID and authenticated user ID to reach the service")
	}
}
