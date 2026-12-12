package tracker

import (
	"context"
	"errors"
	"net/http"
	"testing"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type projectHandlerRepoMock struct {
	createFn  func(context.Context, generateddb.CreateProjectParams) (generateddb.Project, error)
	getFn     func(context.Context, generateddb.GetProjectByIDParams) (generateddb.Project, error)
	listFn    func(context.Context, generateddb.ListProjectsParams) ([]generateddb.Project, error)
	countFn   func(context.Context, generateddb.CountProjectsParams) (int64, error)
	updateFn  func(context.Context, generateddb.UpdateProjectParams) (generateddb.Project, error)
	archiveFn func(context.Context, generateddb.ArchiveProjectParams) (int64, error)
}

func (m *projectHandlerRepoMock) CreateProject(
	ctx context.Context,
	arg generateddb.CreateProjectParams,
) (generateddb.Project, error) {
	if m.createFn != nil {
		return m.createFn(ctx, arg)
	}
	return generateddb.Project{}, nil
}

func (m *projectHandlerRepoMock) GetProjectByID(
	ctx context.Context,
	arg generateddb.GetProjectByIDParams,
) (generateddb.Project, error) {
	if m.getFn != nil {
		return m.getFn(ctx, arg)
	}
	return generateddb.Project{}, pgx.ErrNoRows
}

func (m *projectHandlerRepoMock) ListProjects(
	ctx context.Context,
	arg generateddb.ListProjectsParams,
) ([]generateddb.Project, error) {
	if m.listFn != nil {
		return m.listFn(ctx, arg)
	}
	return []generateddb.Project{}, nil
}

func (m *projectHandlerRepoMock) CountProjects(
	ctx context.Context,
	p generateddb.CountProjectsParams,
) (int64, error) {
	if m.countFn != nil {
		return m.countFn(ctx, p)
	}
	return 0, nil
}

func (m *projectHandlerRepoMock) UpdateProject(
	ctx context.Context,
	arg generateddb.UpdateProjectParams,
) (generateddb.Project, error) {
	if m.updateFn != nil {
		return m.updateFn(ctx, arg)
	}
	return generateddb.Project{}, nil
}

func (m *projectHandlerRepoMock) ArchiveProject(
	ctx context.Context,
	arg generateddb.ArchiveProjectParams,
) (int64, error) {
	if m.archiveFn != nil {
		return m.archiveFn(ctx, arg)
	}
	return 0, nil
}

func newProjectTestHandler(repo ProjectRepository) *ProjectHandler {
	return NewProjectHandler(NewProjectService(repo))
}

func TestCreateProjectHandlerSuccess(t *testing.T) {
	var received generateddb.CreateProjectParams

	repo := &projectHandlerRepoMock{
		createFn: func(
			_ context.Context,
			params generateddb.CreateProjectParams,
		) (generateddb.Project, error) {
			received = params

			return generateddb.Project{
				ID:         handlerTestRecordID,
				UserID:     params.UserID,
				Name:       params.Name,
				Status:     "active",
				Tags:       params.Tags,
				Version:    1,
				StartedAt:  params.StartedAt,
				TargetDate: params.TargetDate,
			}, nil
		},
	}

	handler := newProjectTestHandler(repo)
	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPost,
		"/projects",
		"/projects",
		`{
			"name":"Personal Tracker",
			"started_at":"2026-12-01",
			"target_date":"2027-03-01",
			"tags":["go","backend"]
		}`,
		handler.CreateProject,
	)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d: %s", recorder.Code, recorder.Body.String())
	}

	if received.UserID != handlerTestUserID {
		t.Fatal("expected authenticated user ID to reach the service")
	}
	if received.Name != "Personal Tracker" {
		t.Fatalf("unexpected project name: %q", received.Name)
	}
	if received.Status == nil || *received.Status != "active" {
		t.Fatalf("expected default status active, got %v", received.Status)
	}
	if !received.StartedAt.Valid || received.StartedAt.Time.Format("2006-01-02") != "2026-12-01" {
		t.Fatalf("unexpected started_at: %+v", received.StartedAt)
	}

	response := decodeHandlerResponse[projectResponse](t, recorder)
	if response.ID != handlerTestRecordID.String() {
		t.Fatalf("unexpected response ID: %s", response.ID)
	}
	if response.StartedAt == nil || *response.StartedAt != "2026-12-01" {
		t.Fatalf("unexpected response started_at: %v", response.StartedAt)
	}
	if len(response.Tags) != 2 {
		t.Fatalf("expected two response tags, got %v", response.Tags)
	}
}

func TestCreateProjectHandlerRejectsInvalidDate(t *testing.T) {
	repositoryCalled := false
	repo := &projectHandlerRepoMock{
		createFn: func(
			context.Context,
			generateddb.CreateProjectParams,
		) (generateddb.Project, error) {
			repositoryCalled = true
			return generateddb.Project{}, nil
		},
	}

	handler := newProjectTestHandler(repo)
	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPost,
		"/projects",
		"/projects",
		`{"name":"Project","started_at":"01-12-2026"}`,
		handler.CreateProject,
	)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", recorder.Code)
	}
	if repositoryCalled {
		t.Fatal("repository should not be called for an invalid date")
	}
}

func TestCreateProjectHandlerRejectsUnknownFields(t *testing.T) {
	repositoryCalled := false
	repo := &projectHandlerRepoMock{
		createFn: func(
			context.Context,
			generateddb.CreateProjectParams,
		) (generateddb.Project, error) {
			repositoryCalled = true
			return generateddb.Project{}, nil
		},
	}

	handler := newProjectTestHandler(repo)
	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPost,
		"/projects",
		"/projects",
		`{"name":"Project","unexpected":"value"}`,
		handler.CreateProject,
	)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", recorder.Code)
	}
	if repositoryCalled {
		t.Fatal("repository should not be called for unknown JSON fields")
	}
}

func TestListProjectsHandlerSuccess(t *testing.T) {
	var received generateddb.ListProjectsParams

	repo := &projectHandlerRepoMock{
		listFn: func(
			_ context.Context,
			params generateddb.ListProjectsParams,
		) ([]generateddb.Project, error) {
			received = params
			return []generateddb.Project{
				{
					ID:      handlerTestRecordID,
					Name:    "Personal Tracker",
					Status:  "active",
					Version: 1,
					Tags:    []string{},
				},
			}, nil
		},
		countFn: func(context.Context, generateddb.CountProjectsParams) (int64, error) {
			return 2, nil
		},
	}

	handler := newProjectTestHandler(repo)
	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/projects",
		"/projects?status=active&search=tracker&limit=10&offset=5",
		"",
		handler.ListProjects,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if received.UserID != handlerTestUserID {
		t.Fatal("expected authenticated user ID to reach the service")
	}
	if received.Status == nil || *received.Status != "active" {
		t.Fatalf("unexpected status filter: %v", received.Status)
	}
	if received.SearchQuery == nil || *received.SearchQuery != "tracker" {
		t.Fatalf("unexpected search filter: %v", received.SearchQuery)
	}
	if received.PageLimit != 10 || received.PageOffset != 5 {
		t.Fatalf("unexpected pagination: limit=%d offset=%d", received.PageLimit, received.PageOffset)
	}

	envelope := decodeHandlerEnvelope[[]projectResponse](t, recorder)
	if len(envelope.Data) != 1 || envelope.Data[0].Name != "Personal Tracker" {
		t.Fatalf("unexpected project list: %+v", envelope.Data)
	}
	assertListMeta(t, envelope.Meta.Page, envelope.Meta.PageSize, envelope.Meta.Total, 1, 10, 2)
}

func TestGetProjectHandlerNotFound(t *testing.T) {
	repo := &projectHandlerRepoMock{
		getFn: func(
			context.Context,
			generateddb.GetProjectByIDParams,
		) (generateddb.Project, error) {
			return generateddb.Project{}, pgx.ErrNoRows
		},
	}

	handler := newProjectTestHandler(repo)
	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/projects/{projectID}",
		"/projects/"+handlerTestRecordID.String(),
		"",
		handler.GetProject,
	)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestUpdateProjectHandlerSuccess(t *testing.T) {
	var received generateddb.UpdateProjectParams

	repo := &projectHandlerRepoMock{
		getFn: func(
			_ context.Context,
			params generateddb.GetProjectByIDParams,
		) (generateddb.Project, error) {
			return generateddb.Project{
				ID:      params.ID,
				UserID:  params.UserID,
				Name:    "Existing project",
				Status:  "active",
				Tags:    []string{},
				Version: 1,
			}, nil
		},
		updateFn: func(
			_ context.Context,
			params generateddb.UpdateProjectParams,
		) (generateddb.Project, error) {
			received = params
			return generateddb.Project{
				ID:      params.ID,
				UserID:  params.UserID,
				Name:    params.Name,
				Status:  params.Status,
				Version: params.Version + 1,
				Tags:    params.Tags,
			}, nil
		},
	}

	handler := newProjectTestHandler(repo)
	recorder := performAuthenticatedHandlerRequestWithHeaders(
		t,
		http.MethodPatch,
		"/projects/{projectID}",
		"/projects/"+handlerTestRecordID.String(),
		`{
		"name":"Updated Tracker",
		"status":"completed",
		"tags":["go"]
	}`,
		map[string]string{
			"If-Match": `"1"`,
		},
		handler.UpdateProject,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if received.ID != handlerTestRecordID {
		t.Fatal("expected project ID to reach the service")
	}
	if received.UserID != handlerTestUserID {
		t.Fatal("expected authenticated user ID to reach the service")
	}
	if received.Status != "completed" {
		t.Fatalf("unexpected status: %q", received.Status)
	}

	response := decodeHandlerResponse[projectResponse](t, recorder)
	if response.Name != "Updated Tracker" {
		t.Fatalf("unexpected response name: %q", response.Name)
	}

	if recorder.Header().Get("ETag") != `"2"` {
		t.Fatalf("expected ETag \"2\", got %q", recorder.Header().Get("ETag"))
	}
}

func TestUpdateProjectHandlerRejectsInvalidDate(t *testing.T) {
	repositoryCalled := false
	repo := &projectHandlerRepoMock{
		updateFn: func(
			context.Context,
			generateddb.UpdateProjectParams,
		) (generateddb.Project, error) {
			repositoryCalled = true
			return generateddb.Project{}, nil
		},
	}

	handler := newProjectTestHandler(repo)
	recorder := performAuthenticatedHandlerRequestWithHeaders(
		t,
		http.MethodPatch,
		"/projects/{projectID}",
		"/projects/"+handlerTestRecordID.String(),
		`{
		"name":"Project",
		"status":"active",
		"target_date":"not-a-date"
	}`,
		map[string]string{
			"If-Match": `"1"`,
		},
		handler.UpdateProject,
	)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", recorder.Code)
	}
	if repositoryCalled {
		t.Fatal("repository should not be called for an invalid date")
	}
}

func TestUpdateProjectHandlerVersionConflict(t *testing.T) {
	repo := &projectHandlerRepoMock{
		updateFn: func(
			context.Context,
			generateddb.UpdateProjectParams,
		) (generateddb.Project, error) {
			return generateddb.Project{}, pgx.ErrNoRows
		},
		getFn: func(
			context.Context,
			generateddb.GetProjectByIDParams,
		) (generateddb.Project, error) {
			return generateddb.Project{
				ID: handlerTestRecordID,
			}, nil
		},
	}

	handler := newProjectTestHandler(repo)
	recorder := performAuthenticatedHandlerRequestWithHeaders(
		t,
		http.MethodPatch,
		"/projects/{projectID}",
		"/projects/"+handlerTestRecordID.String(),
		`{
		"name":"Project",
		"status":"active"
	}`,
		map[string]string{
			"If-Match": `"1"`,
		},
		handler.UpdateProject,
	)

	if recorder.Code != http.StatusPreconditionFailed {
		t.Fatalf("expected status 412, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestArchiveProjectHandlerSuccess(t *testing.T) {
	repo := &projectHandlerRepoMock{
		archiveFn: func(
			_ context.Context,
			params generateddb.ArchiveProjectParams,
		) (int64, error) {
			if params.ID != handlerTestRecordID {
				t.Fatal("unexpected project ID")
			}
			if params.UserID != handlerTestUserID {
				t.Fatal("unexpected user ID")
			}
			return 1, nil
		},
	}

	handler := newProjectTestHandler(repo)
	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodDelete,
		"/projects/{projectID}",
		"/projects/"+handlerTestRecordID.String(),
		"",
		handler.ArchiveProject,
	)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected status 204, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestArchiveProjectHandlerNotFound(t *testing.T) {
	repo := &projectHandlerRepoMock{
		archiveFn: func(
			context.Context,
			generateddb.ArchiveProjectParams,
		) (int64, error) {
			return 0, nil
		},
	}

	handler := newProjectTestHandler(repo)
	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodDelete,
		"/projects/{projectID}",
		"/projects/"+handlerTestRecordID.String(),
		"",
		handler.ArchiveProject,
	)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", recorder.Code)
	}
}

func TestProjectHandlerMapsInternalError(t *testing.T) {
	repo := &projectHandlerRepoMock{
		listFn: func(
			context.Context,
			generateddb.ListProjectsParams,
		) ([]generateddb.Project, error) {
			return nil, errors.New("database unavailable")
		},
	}

	handler := newProjectTestHandler(repo)
	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/projects",
		"/projects",
		"",
		handler.ListProjects,
	)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", recorder.Code)
	}
}

var _ = pgtype.Date{}
