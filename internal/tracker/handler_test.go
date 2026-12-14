package tracker

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/auth"
	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/observability"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	handlerTestUserID = pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	handlerTestRecordID = pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}
)

// handlerTestSessionRepository provides a valid session to the real
// authentication middleware during handler tests.
type handlerTestSessionRepository struct {
	session generateddb.Session
}

func (m *handlerTestSessionRepository) CreateSession(
	context.Context,
	generateddb.CreateSessionParams,
) (generateddb.Session, error) {
	return generateddb.Session{}, nil
}

func (m *handlerTestSessionRepository) GetSessionByTokenHash(
	context.Context,
	string,
) (generateddb.Session, error) {
	return m.session, nil
}

func (m *handlerTestSessionRepository) DeleteSession(
	context.Context,
	pgtype.UUID,
) error {
	return nil
}

func (m *handlerTestSessionRepository) UpdateSessionLastUsed(
	context.Context,
	pgtype.UUID,
) error {
	return nil
}

func (m *handlerTestSessionRepository) ListActiveSessionsForUser(
	context.Context,
	pgtype.UUID,
) ([]generateddb.ListActiveSessionsForUserRow, error) {
	return nil, nil
}

func (m *handlerTestSessionRepository) DeleteSessionForUser(
	context.Context,
	generateddb.DeleteSessionForUserParams,
) (int64, error) {
	return 0, nil
}

func performAuthenticatedHandlerRequest(
	t *testing.T,
	method string,
	route string,
	path string,
	body string,
	handler http.HandlerFunc,
) *httptest.ResponseRecorder {
	t.Helper()

	return performAuthenticatedHandlerRequestWithHeaders(
		t,
		method,
		route,
		path,
		body,
		nil,
		handler,
	)
}

func performAuthenticatedHandlerRequestWithHeaders(
	t *testing.T,
	method string,
	route string,
	path string,
	body string,
	headers map[string]string,
	handler http.HandlerFunc,
) *httptest.ResponseRecorder {
	t.Helper()

	router := chi.NewRouter()
	router.Method(method, route, handler)

	sessionRepository := &handlerTestSessionRepository{
		session: generateddb.Session{
			ID:     handlerTestRecordID,
			UserID: handlerTestUserID,
			ExpiresAt: pgtype.Timestamptz{
				Time:  time.Now().Add(time.Hour),
				Valid: true,
			},
		},
	}

	sessionService := auth.NewSessionService(sessionRepository)
	authenticatedHandler := observability.RequestID(
		auth.AuthMiddleware(sessionService, router),
	)

	request := httptest.NewRequest(
		method,
		path,
		strings.NewReader(body),
	)

	request.AddCookie(&http.Cookie{
		Name:  "session",
		Value: "test-session-token",
	})

	for name, value := range headers {
		request.Header.Set(name, value)
	}

	recorder := httptest.NewRecorder()
	authenticatedHandler.ServeHTTP(recorder, request)

	return recorder
}

type handlerEnvelope[T any] struct {
	Data T `json:"data"`
	Meta struct {
		RequestID string `json:"request_id"`
		Page      int32  `json:"page"`
		PageSize  int32  `json:"page_size"`
		Total     int64  `json:"total"`
	} `json:"meta"`
}

func decodeHandlerResponse[T any](
	t *testing.T,
	recorder *httptest.ResponseRecorder,
) T {
	t.Helper()

	envelope := decodeHandlerEnvelope[T](t, recorder)
	if envelope.Meta.RequestID == "" {
		t.Fatal("expected request_id in response meta")
	}

	return envelope.Data
}

func decodeHandlerEnvelope[T any](
	t *testing.T,
	recorder *httptest.ResponseRecorder,
) handlerEnvelope[T] {
	t.Helper()

	var envelope handlerEnvelope[T]
	if err := json.NewDecoder(recorder.Body).Decode(&envelope); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	return envelope
}

type handlerErrorEnvelope struct {
	Error struct {
		Code      string            `json:"code"`
		Message   string            `json:"message"`
		Fields    map[string]string `json:"fields"`
		RequestID string            `json:"request_id"`
	} `json:"error"`
}

func decodeHandlerError(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
) handlerErrorEnvelope {
	t.Helper()

	var envelope handlerErrorEnvelope
	if err := json.NewDecoder(recorder.Body).Decode(&envelope); err != nil {
		t.Fatalf("decode error response: %v", err)
	}

	return envelope
}

func assertListMeta(
	t *testing.T,
	page, pageSize int32,
	total int64,
	expectedPage, expectedPageSize int32,
	expectedTotal int64,
) {
	t.Helper()

	if page != expectedPage || pageSize != expectedPageSize || total != expectedTotal {
		t.Fatalf(
			"unexpected list meta: page=%d page_size=%d total=%d, want %d/%d/%d",
			page,
			pageSize,
			total,
			expectedPage,
			expectedPageSize,
			expectedTotal,
		)
	}
}

func TestCreateApplicationHandlerSuccess(t *testing.T) {
	var received generateddb.CreateApplicationParams

	applicationRepository := &applicationRepoMock{
		createFn: func(
			_ context.Context,
			params generateddb.CreateApplicationParams,
		) (generateddb.Application, error) {
			received = params

			return generateddb.Application{
				ID:        handlerTestRecordID,
				UserID:    params.UserID,
				RoleTitle: params.RoleTitle,
				Status:    "saved",
				Priority:  "medium",
				Metadata:  []byte(`{}`),
				Tags:      []string{},
			}, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(applicationRepository),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPost,
		"/applications",
		"/applications",
		`{"role_title":"Backend Engineer"}`,
		handler.CreateApplication,
	)

	if recorder.Code != http.StatusCreated {
		t.Fatalf(
			"expected status 201, got %d: %s",
			recorder.Code,
			recorder.Body.String(),
		)
	}

	if received.UserID != handlerTestUserID {
		t.Fatal("expected authenticated user ID to reach the service")
	}

	if received.RoleTitle != "Backend Engineer" {
		t.Fatalf("unexpected role title: %q", received.RoleTitle)
	}

	response := decodeHandlerResponse[applicationResponse](t, recorder)

	if response.ID != handlerTestRecordID.String() {
		t.Fatalf("unexpected response ID: %s", response.ID)
	}

	if response.RoleTitle != "Backend Engineer" {
		t.Fatalf("unexpected response role title: %s", response.RoleTitle)
	}

	if string(response.Metadata) != `{}` {
		t.Fatalf("expected empty metadata object, got %s", response.Metadata)
	}
}

func TestCreateApplicationHandlerValidationErrorFields(t *testing.T) {
	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPost,
		"/applications",
		"/applications",
		`{"role_title":"   "}`,
		handler.CreateApplication,
	)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", recorder.Code, recorder.Body.String())
	}

	envelope := decodeHandlerError(t, recorder)
	if envelope.Error.Code != "VALIDATION_FAILED" {
		t.Fatalf("unexpected error code: %q", envelope.Error.Code)
	}
	if envelope.Error.Fields["role_title"] == "" {
		t.Fatalf("expected role_title field detail, got %+v", envelope.Error.Fields)
	}
	if envelope.Error.RequestID == "" {
		t.Fatal("expected request_id in error envelope")
	}
}

func TestCreateApplicationHandlerRejectsUnknownFields(t *testing.T) {
	repositoryCalled := false

	applicationRepository := &applicationRepoMock{
		createFn: func(
			context.Context,
			generateddb.CreateApplicationParams,
		) (generateddb.Application, error) {
			repositoryCalled = true
			return generateddb.Application{}, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(applicationRepository),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPost,
		"/applications",
		"/applications",
		`{"role_title":"Backend Engineer","unexpected":"value"}`,
		handler.CreateApplication,
	)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", recorder.Code)
	}

	if repositoryCalled {
		t.Fatal("repository should not be called for invalid JSON fields")
	}
}

func TestCreateTaskHandlerSuccess(t *testing.T) {
	var received generateddb.CreateTaskParams

	taskRepository := &taskRepoMock{
		createFn: func(
			_ context.Context,
			params generateddb.CreateTaskParams,
		) (generateddb.Task, error) {
			received = params

			return generateddb.Task{
				ID:       handlerTestRecordID,
				UserID:   params.UserID,
				Title:    params.Title,
				Status:   "pending",
				Priority: "medium",
			}, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(taskRepository),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPost,
		"/tasks",
		"/tasks",
		`{"title":"Prepare project documentation"}`,
		handler.CreateTask,
	)

	if recorder.Code != http.StatusCreated {
		t.Fatalf(
			"expected status 201, got %d: %s",
			recorder.Code,
			recorder.Body.String(),
		)
	}

	if received.UserID != handlerTestUserID {
		t.Fatal("expected authenticated user ID to reach the service")
	}

	if received.Title != "Prepare project documentation" {
		t.Fatalf("unexpected task title: %q", received.Title)
	}

	response := decodeHandlerResponse[taskResponse](t, recorder)

	if response.ID != handlerTestRecordID.String() {
		t.Fatalf("unexpected response ID: %s", response.ID)
	}

	if response.Title != "Prepare project documentation" {
		t.Fatalf("unexpected response title: %s", response.Title)
	}
}

func TestGetTaskHandlerNotFound(t *testing.T) {
	taskRepository := &taskRepoMock{
		getFn: func(
			context.Context,
			generateddb.GetTaskByIDParams,
		) (generateddb.Task, error) {
			return generateddb.Task{}, pgx.ErrNoRows
		},
	}

	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(taskRepository),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/tasks/{taskID}",
		"/tasks/"+handlerTestRecordID.String(),
		"",
		handler.GetTask,
	)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf(
			"expected status 404, got %d: %s",
			recorder.Code,
			recorder.Body.String(),
		)
	}
}

func TestCreateActivityHandlerSuccess(t *testing.T) {
	var received generateddb.CreateActivityParams

	activityRepository := &activityRepoMock{
		createFn: func(
			_ context.Context,
			params generateddb.CreateActivityParams,
		) (generateddb.Activity, error) {
			received = params

			return generateddb.Activity{
				ID:           handlerTestRecordID,
				UserID:       params.UserID,
				Title:        params.Title,
				ActivityType: "research",
				Source:       "manual",
				Tags:         []string{},
			}, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(activityRepository),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPost,
		"/activities",
		"/activities",
		`{"title":"Research backend architecture"}`,
		handler.CreateActivity,
	)

	if recorder.Code != http.StatusCreated {
		t.Fatalf(
			"expected status 201, got %d: %s",
			recorder.Code,
			recorder.Body.String(),
		)
	}

	if received.UserID != handlerTestUserID {
		t.Fatal("expected authenticated user ID to reach the service")
	}

	if received.Title != "Research backend architecture" {
		t.Fatalf("unexpected activity title: %q", received.Title)
	}

	response := decodeHandlerResponse[activityResponse](t, recorder)

	if response.ID != handlerTestRecordID.String() {
		t.Fatalf("unexpected response ID: %s", response.ID)
	}

	if response.Title != "Research backend architecture" {
		t.Fatalf("unexpected response title: %s", response.Title)
	}
}

func TestTrackerHandlerRequiresAuthentication(t *testing.T) {
	handler := http.HandlerFunc(func(
		http.ResponseWriter,
		*http.Request,
	) {
	})

	authenticatedHandler := auth.AuthMiddleware(
		auth.NewSessionService(&handlerTestSessionRepository{}),
		handler,
	)

	request := httptest.NewRequest(
		http.MethodGet,
		"/applications",
		nil,
	)

	recorder := httptest.NewRecorder()

	authenticatedHandler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected status 401, got %d",
			recorder.Code,
		)
	}
}

func TestListApplicationsHandlerSuccess(t *testing.T) {
	var received generateddb.ListApplicationsParams

	applicationRepository := &applicationRepoMock{
		listFn: func(
			_ context.Context,
			params generateddb.ListApplicationsParams,
		) ([]generateddb.Application, error) {
			received = params
			return []generateddb.Application{{
				ID:        handlerTestRecordID,
				UserID:    params.UserID,
				RoleTitle: "Backend Engineer",
				Status:    "applied",
				Priority:  "high",
				Metadata:  []byte(`{}`),
				Tags:      []string{},
			}}, nil
		},
		countFn: func(context.Context, generateddb.CountApplicationsParams) (int64, error) {
			return 23, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(applicationRepository),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	companyID := handlerTestRecordID.String()

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/applications",
		"/applications?status=applied&priority=high&company_id="+companyID+"&search=backend&limit=5&offset=10",
		"",
		handler.ListApplications,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	if received.UserID != handlerTestUserID {
		t.Fatal("expected authenticated user ID to reach the service")
	}

	if received.Status == nil || *received.Status != "applied" {
		t.Fatalf("unexpected status filter: %v", received.Status)
	}

	if received.Priority == nil || *received.Priority != "high" {
		t.Fatalf("unexpected priority filter: %v", received.Priority)
	}

	if received.CompanyID != handlerTestRecordID {
		t.Fatal("expected company ID filter to reach the service")
	}

	if received.SearchQuery == nil || *received.SearchQuery != "backend" {
		t.Fatalf("unexpected search filter: %v", received.SearchQuery)
	}

	if received.PageLimit != 5 || received.PageOffset != 10 {
		t.Fatalf("unexpected pagination: limit=%d offset=%d", received.PageLimit, received.PageOffset)
	}

	envelope := decodeHandlerEnvelope[[]applicationResponse](t, recorder)

	if len(envelope.Data) != 1 || envelope.Data[0].RoleTitle != "Backend Engineer" {
		t.Fatalf("unexpected list response: %+v", envelope.Data)
	}

	assertListMeta(t, envelope.Meta.Page, envelope.Meta.PageSize, envelope.Meta.Total, 3, 5, 23)
}

func TestListTasksHandlerSuccess(t *testing.T) {
	var received generateddb.ListTasksParams

	taskRepository := &taskRepoMock{
		listFn: func(
			_ context.Context,
			params generateddb.ListTasksParams,
		) ([]generateddb.Task, error) {
			received = params
			return []generateddb.Task{{
				ID:       handlerTestRecordID,
				UserID:   params.UserID,
				Title:    "Prepare documentation",
				Status:   "in_progress",
				Priority: "urgent",
			}}, nil
		},
		countFn: func(context.Context, generateddb.CountTasksParams) (int64, error) {
			return 9, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(taskRepository),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/tasks",
		"/tasks?status=in_progress&priority=urgent&limit=8&offset=2",
		"",
		handler.ListTasks,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	if received.UserID != handlerTestUserID {
		t.Fatal("expected authenticated user ID to reach the service")
	}

	if received.Status == nil || *received.Status != "in_progress" {
		t.Fatalf("unexpected status filter: %v", received.Status)
	}

	if received.Priority == nil || *received.Priority != "urgent" {
		t.Fatalf("unexpected priority filter: %v", received.Priority)
	}

	if received.PageLimit != 8 || received.PageOffset != 2 {
		t.Fatalf("unexpected pagination: limit=%d offset=%d", received.PageLimit, received.PageOffset)
	}

	envelope := decodeHandlerEnvelope[[]taskResponse](t, recorder)

	if len(envelope.Data) != 1 || envelope.Data[0].Title != "Prepare documentation" {
		t.Fatalf("unexpected list response: %+v", envelope.Data)
	}

	assertListMeta(t, envelope.Meta.Page, envelope.Meta.PageSize, envelope.Meta.Total, 1, 8, 9)
}

func TestListActivitiesHandlerSuccess(t *testing.T) {
	var received generateddb.ListActivitiesParams

	activityRepository := &activityRepoMock{
		listFn: func(
			_ context.Context,
			params generateddb.ListActivitiesParams,
		) ([]generateddb.Activity, error) {
			received = params
			return []generateddb.Activity{{
				ID:           handlerTestRecordID,
				UserID:       params.UserID,
				Title:        "Research architecture",
				ActivityType: "research",
				Source:       "manual",
				Tags:         []string{},
			}}, nil
		},
		countFn: func(context.Context, generateddb.CountActivitiesParams) (int64, error) {
			return 31, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(activityRepository),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/activities",
		"/activities?activity_type=research&source=manual&limit=12&offset=3",
		"",
		handler.ListActivities,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	if received.UserID != handlerTestUserID {
		t.Fatal("expected authenticated user ID to reach the service")
	}

	if received.ActivityType == nil || *received.ActivityType != "research" {
		t.Fatalf("unexpected activity type filter: %v", received.ActivityType)
	}

	if received.Source == nil || *received.Source != "manual" {
		t.Fatalf("unexpected source filter: %v", received.Source)
	}

	if received.PageLimit != 12 || received.PageOffset != 3 {
		t.Fatalf("unexpected pagination: limit=%d offset=%d", received.PageLimit, received.PageOffset)
	}

	envelope := decodeHandlerEnvelope[[]activityResponse](t, recorder)

	if len(envelope.Data) != 1 || envelope.Data[0].Title != "Research architecture" {
		t.Fatalf("unexpected list response: %+v", envelope.Data)
	}

	assertListMeta(t, envelope.Meta.Page, envelope.Meta.PageSize, envelope.Meta.Total, 1, 12, 31)
}

func TestUpdateApplicationHandlerSuccess(t *testing.T) {
	var received generateddb.UpdateApplicationParams

	applicationRepository := &applicationRepoMock{
		getFn: func(
			_ context.Context,
			params generateddb.GetApplicationByIDParams,
		) (generateddb.Application, error) {
			return generateddb.Application{
				ID:        params.ID,
				UserID:    params.UserID,
				RoleTitle: "Existing role",
				Status:    "saved",
				Priority:  "low",
				Version:   3,
				Metadata:  []byte(`{}`),
				Tags:      []string{},
			}, nil
		},
		updateFn: func(
			_ context.Context,
			params generateddb.UpdateApplicationParams,
		) (generateddb.Application, error) {
			received = params

			return generateddb.Application{
				ID:        params.ID,
				UserID:    params.UserID,
				RoleTitle: params.RoleTitle,
				Status:    params.Status,
				Priority:  params.Priority,
				Version:   params.Version + 1,
				Metadata:  params.Metadata,
				Tags:      params.Tags,
			}, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(applicationRepository),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	body := `{"role_title":"Backend Developer","status":"preparing","priority":"high"}`

	recorder := performAuthenticatedHandlerRequestWithHeaders(
		t,
		http.MethodPatch,
		"/applications/{applicationID}",
		"/applications/"+handlerTestRecordID.String(),
		body,
		map[string]string{
			"If-Match": `"3"`,
		},
		handler.UpdateApplication,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	if received.ID != handlerTestRecordID {
		t.Fatal("expected URL application ID to reach the service")
	}

	if received.UserID != handlerTestUserID {
		t.Fatal("expected authenticated user ID to reach the service")
	}

	if received.Version != 3 {
		t.Fatalf("expected version 3, got %d", received.Version)
	}

	if recorder.Header().Get("ETag") != `"4"` {
		t.Fatalf("expected ETag \"4\", got %q", recorder.Header().Get("ETag"))
	}

	if received.RoleTitle != "Backend Developer" {
		t.Fatalf("unexpected role title: %q", received.RoleTitle)
	}

	if received.Status != "preparing" || received.Priority != "high" {
		t.Fatalf("unexpected status or priority: %s, %s", received.Status, received.Priority)
	}
	if string(received.Metadata) != `{}` {
		t.Fatalf("expected default metadata, got %s", received.Metadata)
	}
}

func TestUpdateTaskHandlerSuccess(t *testing.T) {
	var received generateddb.UpdateTaskParams

	taskRepository := &taskRepoMock{
		getFn: func(
			_ context.Context,
			params generateddb.GetTaskByIDParams,
		) (generateddb.Task, error) {
			return generateddb.Task{
				ID:          params.ID,
				UserID:      params.UserID,
				Title:       "Existing task",
				Description: "Existing description",
				Status:      "todo",
				Priority:    "low",
				Version:     4,
			}, nil
		},
		updateFn: func(
			_ context.Context,
			params generateddb.UpdateTaskParams,
		) (generateddb.Task, error) {
			received = params

			return generateddb.Task{
				ID:       params.ID,
				UserID:   params.UserID,
				Title:    params.Title,
				Status:   params.Status,
				Priority: params.Priority,
				Version:  params.Version + 1,
			}, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(taskRepository),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequestWithHeaders(
		t,
		http.MethodPatch,
		"/tasks/{taskID}",
		"/tasks/"+handlerTestRecordID.String(),
		`{"title":"Finish documentation","status":"in_progress","priority":"high"}`,
		map[string]string{
			"If-Match": `"4"`,
		},
		handler.UpdateTask,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	if received.ID != handlerTestRecordID {
		t.Fatal("expected URL task ID to reach the service")
	}

	if received.UserID != handlerTestUserID {
		t.Fatal("expected authenticated user ID to reach the service")
	}

	if received.Version != 4 {
		t.Fatalf("expected version 4, got %d", received.Version)
	}

	if received.Title != "Finish documentation" {
		t.Fatalf("unexpected title: %q", received.Title)
	}

	response := decodeHandlerResponse[taskResponse](t, recorder)

	if response.Version != 5 {
		t.Fatalf("expected response version 5, got %d", response.Version)
	}

	if recorder.Header().Get("ETag") != `"5"` {
		t.Fatalf("expected ETag \"5\", got %q", recorder.Header().Get("ETag"))
	}
}

func TestUpdateApplicationHandlerRequiresIfMatch(t *testing.T) {
	repositoryCalled := false

	applicationRepository := &applicationRepoMock{
		getFn: func(context.Context, generateddb.GetApplicationByIDParams) (generateddb.Application, error) {
			repositoryCalled = true
			return generateddb.Application{Version: 1}, nil
		},
		updateFn: func(context.Context, generateddb.UpdateApplicationParams) (generateddb.Application, error) {
			repositoryCalled = true
			return generateddb.Application{}, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(applicationRepository),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPatch,
		"/applications/{applicationID}",
		"/applications/"+handlerTestRecordID.String(),
		`{"notes":"Updated"}`,
		handler.UpdateApplication,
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

func TestUpdateApplicationHandlerRejectsMalformedIfMatch(t *testing.T) {
	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequestWithHeaders(
		t,
		http.MethodPatch,
		"/applications/{applicationID}",
		"/applications/"+handlerTestRecordID.String(),
		`{"notes":"Updated"}`,
		map[string]string{"If-Match": "3"},
		handler.UpdateApplication,
	)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", recorder.Code, recorder.Body.String())
	}

	envelope := decodeHandlerError(t, recorder)
	if envelope.Error.Code != "INVALID_REQUEST" {
		t.Fatalf("unexpected error code: %q", envelope.Error.Code)
	}
	if envelope.Error.Fields["If-Match"] == "" {
		t.Fatalf("expected If-Match field detail, got %+v", envelope.Error.Fields)
	}
}

func TestUpdateApplicationHandlerPartialUpdatePreservesFields(t *testing.T) {
	var received generateddb.UpdateApplicationParams
	location := "Berlin"

	applicationRepository := &applicationRepoMock{
		getFn: func(context.Context, generateddb.GetApplicationByIDParams) (generateddb.Application, error) {
			return generateddb.Application{
				RoleTitle: "Original role",
				Status:    "saved",
				Priority:  "medium",
				Location:  &location,
				Notes:     "old notes",
				Tags:      []string{"one"},
				Metadata:  []byte(`{"source":"import"}`),
				Version:   5,
			}, nil
		},
		updateFn: func(_ context.Context, params generateddb.UpdateApplicationParams) (generateddb.Application, error) {
			received = params
			return generateddb.Application{
				ID:             params.ID,
				UserID:         params.UserID,
				RoleTitle:      params.RoleTitle,
				Status:         params.Status,
				Priority:       params.Priority,
				Location:       params.Location,
				Notes:          params.Notes,
				Tags:           params.Tags,
				Metadata:       params.Metadata,
				Version:        params.Version + 1,
				EmploymentType: params.EmploymentType,
				WorkMode:       params.WorkMode,
				JobUrl:         params.JobUrl,
				Source:         params.Source,
				ContactName:    params.ContactName,
				ContactEmail:   params.ContactEmail,
			}, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(applicationRepository),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequestWithHeaders(
		t,
		http.MethodPatch,
		"/applications/{applicationID}",
		"/applications/"+handlerTestRecordID.String(),
		`{"notes":"new notes"}`,
		map[string]string{"If-Match": `"5"`},
		handler.UpdateApplication,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	if received.RoleTitle != "Original role" || received.Status != "saved" || received.Priority != "medium" {
		t.Fatalf("expected untouched fields to be preserved: %+v", received)
	}
	if received.Location == nil || *received.Location != "Berlin" {
		t.Fatalf("expected location to be preserved, got %v", received.Location)
	}
	if received.Notes != "new notes" {
		t.Fatalf("expected notes to change, got %q", received.Notes)
	}
	if len(received.Tags) != 1 || received.Tags[0] != "one" {
		t.Fatalf("expected tags to be preserved, got %v", received.Tags)
	}
	if string(received.Metadata) != `{"source":"import"}` {
		t.Fatalf("expected metadata to be preserved, got %s", received.Metadata)
	}
	if recorder.Header().Get("ETag") != `"6"` {
		t.Fatalf("expected ETag \"6\", got %q", recorder.Header().Get("ETag"))
	}
}

func TestUpdateApplicationHandlerClearsNullableField(t *testing.T) {
	var received generateddb.UpdateApplicationParams
	location := "Berlin"

	applicationRepository := &applicationRepoMock{
		getFn: func(context.Context, generateddb.GetApplicationByIDParams) (generateddb.Application, error) {
			return generateddb.Application{
				RoleTitle: "Original role",
				Status:    "saved",
				Priority:  "medium",
				Location:  &location,
				Metadata:  []byte(`{}`),
				Version:   1,
			}, nil
		},
		updateFn: func(_ context.Context, params generateddb.UpdateApplicationParams) (generateddb.Application, error) {
			received = params
			return generateddb.Application{Version: params.Version + 1}, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(applicationRepository),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequestWithHeaders(
		t,
		http.MethodPatch,
		"/applications/{applicationID}",
		"/applications/"+handlerTestRecordID.String(),
		`{"location":null}`,
		map[string]string{"If-Match": `"1"`},
		handler.UpdateApplication,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	if received.Location != nil {
		t.Fatalf("expected location to be cleared, got %v", received.Location)
	}
	if received.RoleTitle != "Original role" {
		t.Fatalf("expected role title to be preserved, got %q", received.RoleTitle)
	}
}

func TestUpdateApplicationHandlerRejectsVersionInBody(t *testing.T) {
	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequestWithHeaders(
		t,
		http.MethodPatch,
		"/applications/{applicationID}",
		"/applications/"+handlerTestRecordID.String(),
		`{"notes":"Updated","version":1}`,
		map[string]string{"If-Match": `"1"`},
		handler.UpdateApplication,
	)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestUpdateTaskHandlerRejectsStaleVersion(t *testing.T) {
	updateCalled := false

	taskRepository := &taskRepoMock{
		getFn: func(context.Context, generateddb.GetTaskByIDParams) (generateddb.Task, error) {
			return generateddb.Task{
				Title:    "Existing task",
				Status:   "todo",
				Priority: "low",
				Version:  2,
			}, nil
		},
		updateFn: func(context.Context, generateddb.UpdateTaskParams) (generateddb.Task, error) {
			updateCalled = true
			return generateddb.Task{}, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(taskRepository),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequestWithHeaders(
		t,
		http.MethodPatch,
		"/tasks/{taskID}",
		"/tasks/"+handlerTestRecordID.String(),
		`{"status":"done"}`,
		map[string]string{"If-Match": `"1"`},
		handler.UpdateTask,
	)

	if recorder.Code != http.StatusPreconditionFailed {
		t.Fatalf("expected status 412, got %d: %s", recorder.Code, recorder.Body.String())
	}

	envelope := decodeHandlerError(t, recorder)
	if envelope.Error.Code != "VERSION_CONFLICT" {
		t.Fatalf("unexpected error code: %q", envelope.Error.Code)
	}
	if updateCalled {
		t.Fatal("repository update should not run for a stale version")
	}
}

func TestArchiveApplicationHandlerSuccess(t *testing.T) {
	var received generateddb.ArchiveApplicationParams

	applicationRepository := &applicationRepoMock{
		archiveFn: func(
			_ context.Context,
			params generateddb.ArchiveApplicationParams,
		) (int64, error) {
			received = params
			return 1, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(applicationRepository),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodDelete,
		"/applications/{applicationID}",
		"/applications/"+handlerTestRecordID.String(),
		"",
		handler.ArchiveApplication,
	)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected status 204, got %d: %s", recorder.Code, recorder.Body.String())
	}

	if received.ID != handlerTestRecordID || received.UserID != handlerTestUserID {
		t.Fatal("expected application ID and authenticated user ID to reach the service")
	}
}

func TestArchiveTaskHandlerSuccess(t *testing.T) {
	var received generateddb.ArchiveTaskParams

	taskRepository := &taskRepoMock{
		archiveFn: func(
			_ context.Context,
			params generateddb.ArchiveTaskParams,
		) (int64, error) {
			received = params
			return 1, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(taskRepository),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodDelete,
		"/tasks/{taskID}",
		"/tasks/"+handlerTestRecordID.String(),
		"",
		handler.ArchiveTask,
	)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected status 204, got %d: %s", recorder.Code, recorder.Body.String())
	}

	if received.ID != handlerTestRecordID || received.UserID != handlerTestUserID {
		t.Fatal("expected task ID and authenticated user ID to reach the service")
	}
}

func TestListApplicationsHandlerRejectsInvalidPagination(t *testing.T) {
	repositoryCalled := false

	applicationRepository := &applicationRepoMock{
		listFn: func(
			context.Context,
			generateddb.ListApplicationsParams,
		) ([]generateddb.Application, error) {
			repositoryCalled = true
			return nil, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(applicationRepository),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/applications",
		"/applications?limit=-1",
		"",
		handler.ListApplications,
	)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", recorder.Code)
	}

	if repositoryCalled {
		t.Fatal("repository should not be called for invalid pagination")
	}
}

func TestGetApplicationHandlerRejectsInvalidID(t *testing.T) {
	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/applications/{applicationID}",
		"/applications/not-a-uuid",
		"",
		handler.GetApplication,
	)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestListTasksHandlerInternalError(t *testing.T) {
	taskRepository := &taskRepoMock{
		listFn: func(
			context.Context,
			generateddb.ListTasksParams,
		) ([]generateddb.Task, error) {
			return nil, errors.New("database unavailable")
		},
	}

	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(taskRepository),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/tasks",
		"/tasks",
		"",
		handler.ListTasks,
	)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestCreateApplicationHandlerConflict(t *testing.T) {
	applicationRepository := &applicationRepoMock{
		createFn: func(
			context.Context,
			generateddb.CreateApplicationParams,
		) (generateddb.Application, error) {
			return generateddb.Application{}, ErrConflict
		},
	}

	handler := NewHandler(
		NewApplicationService(applicationRepository),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPost,
		"/applications",
		"/applications",
		`{"role_title":"Backend Engineer"}`,
		handler.CreateApplication,
	)

	if recorder.Code != http.StatusConflict {
		t.Fatalf("expected status 409, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestCreateApplicationHandlerRejectsForeignCompany(t *testing.T) {
	createCalled := false

	applicationRepository := &applicationRepoMock{
		createFn: func(context.Context, generateddb.CreateApplicationParams) (generateddb.Application, error) {
			createCalled = true
			return generateddb.Application{}, nil
		},
	}
	companyRepository := &companyRepoMock{
		getFn: func(context.Context, generateddb.GetCompanyByIDParams) (generateddb.Company, error) {
			return generateddb.Company{}, pgx.ErrNoRows
		},
	}

	handler := NewHandler(
		NewApplicationService(applicationRepository, WithCompanyLookup(companyRepository)),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPost,
		"/applications",
		"/applications",
		`{"role_title":"Backend Engineer","company_id":"`+handlerTestRecordID.String()+`"}`,
		handler.CreateApplication,
	)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d: %s", recorder.Code, recorder.Body.String())
	}

	envelope := decodeHandlerError(t, recorder)
	if envelope.Error.Code != "NOT_FOUND" {
		t.Fatalf("unexpected error code: %q", envelope.Error.Code)
	}
	if createCalled {
		t.Fatal("application repository should not be called for a foreign company")
	}
}

func TestGetApplicationHandlerIncludesEvents(t *testing.T) {
	occurredAt := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

	repo := &applicationRepoMock{
		getFn: func(_ context.Context, p generateddb.GetApplicationByIDParams) (generateddb.Application, error) {
			return generateddb.Application{
				ID:        p.ID,
				UserID:    p.UserID,
				RoleTitle: "Backend Engineer",
				Status:    "interview",
				Priority:  "high",
				Metadata:  []byte(`{}`),
				Tags:      []string{},
				Version:   3,
			}, nil
		},
		listEventsFn: func(context.Context, generateddb.ListApplicationEventsParams) ([]generateddb.ApplicationEvent, error) {
			return []generateddb.ApplicationEvent{
				{
					ID:         handlerTestRecordID,
					EventType:  "created",
					ToStatus:   stringPtr("saved"),
					OccurredAt: pgtype.Timestamptz{Time: occurredAt, Valid: true},
				},
				{
					ID:          handlerTestRecordID,
					EventType:   "note_added",
					Description: stringPtr("Recruiter called"),
					OccurredAt:  pgtype.Timestamptz{Time: occurredAt.Add(time.Hour), Valid: true},
				},
			}, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(repo),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/applications/{applicationID}",
		"/applications/"+handlerTestRecordID.String(),
		"",
		handler.GetApplication,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("ETag") != `"3"` {
		t.Fatalf("expected ETag \"3\", got %q", recorder.Header().Get("ETag"))
	}

	response := decodeHandlerResponse[applicationDetailResponse](t, recorder)
	if len(response.Events) != 2 {
		t.Fatalf("expected 2 events, got %+v", response.Events)
	}
	if response.Events[1].EventType != "note_added" {
		t.Fatalf("unexpected event type: %q", response.Events[1].EventType)
	}
	if response.Events[1].Description == nil || *response.Events[1].Description != "Recruiter called" {
		t.Fatalf("unexpected event description: %v", response.Events[1].Description)
	}
}

func TestCreateApplicationEventHandlerSuccess(t *testing.T) {
	var received generateddb.CreateApplicationEventParams

	repo := &applicationRepoMock{
		createEventFn: func(_ context.Context, p generateddb.CreateApplicationEventParams) (generateddb.ApplicationEvent, error) {
			received = p
			return generateddb.ApplicationEvent{
				ID:            handlerTestRecordID,
				UserID:        p.UserID,
				ApplicationID: p.ApplicationID,
				EventType:     p.EventType,
				Description:   p.Description,
				OccurredAt:    p.OccurredAt,
				CreatedAt:     pgtype.Timestamptz{Time: time.Now(), Valid: true},
			}, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(repo),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPost,
		"/applications/{applicationID}/events",
		"/applications/"+handlerTestRecordID.String()+"/events",
		`{"event_type":"note_added","description":"Recruiter called","occurred_at":"2026-12-01T09:00:00Z"}`,
		handler.CreateApplicationEvent,
	)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if received.UserID != handlerTestUserID || received.ApplicationID != handlerTestRecordID {
		t.Fatal("expected authenticated user and application IDs to reach the service")
	}
	if received.EventType != "note_added" {
		t.Fatalf("unexpected event type: %q", received.EventType)
	}
	if received.Description == nil || *received.Description != "Recruiter called" {
		t.Fatalf("unexpected description: %v", received.Description)
	}
	if !received.OccurredAt.Valid {
		t.Fatal("expected occurred_at to be parsed")
	}

	response := decodeHandlerResponse[applicationEventResponse](t, recorder)
	if response.EventType != "note_added" || response.ID != handlerTestRecordID.String() {
		t.Fatalf("unexpected event response: %+v", response)
	}
}

func TestCreateApplicationEventHandlerValidatesInput(t *testing.T) {
	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPost,
		"/applications/{applicationID}/events",
		"/applications/"+handlerTestRecordID.String()+"/events",
		`{"event_type":"created","description":"not manual"}`,
		handler.CreateApplicationEvent,
	)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", recorder.Code, recorder.Body.String())
	}

	envelope := decodeHandlerError(t, recorder)
	if envelope.Error.Code != "VALIDATION_FAILED" {
		t.Fatalf("unexpected error code: %q", envelope.Error.Code)
	}
	if envelope.Error.Fields["event_type"] == "" {
		t.Fatalf("expected event_type field detail, got %+v", envelope.Error.Fields)
	}
}

func TestCreateApplicationEventHandlerNotFound(t *testing.T) {
	repo := &applicationRepoMock{
		createEventFn: func(context.Context, generateddb.CreateApplicationEventParams) (generateddb.ApplicationEvent, error) {
			return generateddb.ApplicationEvent{}, pgx.ErrNoRows
		},
	}

	handler := NewHandler(
		NewApplicationService(repo),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodPost,
		"/applications/{applicationID}/events",
		"/applications/"+handlerTestRecordID.String()+"/events",
		`{"event_type":"note_added","description":"Recruiter called"}`,
		handler.CreateApplicationEvent,
	)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestGetFunnelHandlerSuccess(t *testing.T) {
	store := &insightsRepoMock{
		funnelFn: func(context.Context, pgtype.UUID) ([]generateddb.GetFunnelRow, error) {
			return []generateddb.GetFunnelRow{
				{Status: "applied", Count: 5},
				{Status: "interview", Count: 3},
			}, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)
	handler.WithInsights(NewInsightsService(store))

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/insights/funnel",
		"/insights/funnel",
		"",
		handler.GetFunnel,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	response := decodeHandlerResponse[FunnelResult](t, recorder)
	if response.Total != 8 {
		t.Fatalf("expected total 8, got %d", response.Total)
	}
	if len(response.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(response.Entries))
	}
}

func TestGetHeatmapHandlerSuccess(t *testing.T) {
	store := &insightsRepoMock{
		heatmapFn: func(context.Context, generateddb.GetHeatmapParams) ([]generateddb.GetHeatmapRow, error) {
			return []generateddb.GetHeatmapRow{
				{Day: pgtype.Date{Time: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Valid: true}, ActivityCount: 3},
			}, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)
	handler.WithInsights(NewInsightsService(store))

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/insights/heatmap",
		"/insights/heatmap?from=2026-12-01T00:00:00Z&to=2026-12-07T23:59:59Z",
		"",
		handler.GetHeatmap,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	response := decodeHandlerResponse[HeatmapResult](t, recorder)
	if response.From != "2026-12-01" || response.To != "2026-12-07" {
		t.Fatalf("unexpected range: %s - %s", response.From, response.To)
	}
	if len(response.Entries) != 1 || response.Entries[0].ActivityCount != 3 {
		t.Fatalf("unexpected entries: %+v", response.Entries)
	}
}

func TestGetHeatmapHandlerInvalidFrom(t *testing.T) {
	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)
	handler.WithInsights(NewInsightsService(&insightsRepoMock{}))

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/insights/heatmap",
		"/insights/heatmap?from=not-a-date&to=2026-12-07T23:59:59Z",
		"",
		handler.GetHeatmap,
	)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestGetTimeInStageHandlerSuccess(t *testing.T) {
	store := &insightsRepoMock{
		timeInStageFn: func(context.Context, pgtype.UUID) ([]generateddb.GetTimeInStageRow, error) {
			return []generateddb.GetTimeInStageRow{
				{Status: strPtr("applied"), Transitions: 5, AvgDays: 3.5},
			}, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)
	handler.WithInsights(NewInsightsService(store))

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/insights/time-in-stage",
		"/insights/time-in-stage",
		"",
		handler.GetTimeInStage,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	response := decodeHandlerResponse[TimeInStageResult](t, recorder)
	if len(response.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(response.Entries))
	}
	if response.Entries[0].Status != "applied" || response.Entries[0].AvgDays != 3.5 {
		t.Fatalf("unexpected entry: %+v", response.Entries[0])
	}
}

func TestGetStreaksHandlerSuccess(t *testing.T) {
	day1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)

	store := &insightsRepoMock{
		streaksFn: func(context.Context, pgtype.UUID) ([]generateddb.GetStreaksRow, error) {
			return []generateddb.GetStreaksRow{
				{Length: 2, StartDate: pgtype.Date{Time: day1, Valid: true}, EndDate: pgtype.Date{Time: day2, Valid: true}},
			}, nil
		},
	}

	handler := NewHandler(
		NewApplicationService(&applicationRepoMock{}),
		NewTaskService(&taskRepoMock{}),
		NewActivityService(&activityRepoMock{}),
	)
	handler.WithInsights(NewInsightsService(store))

	recorder := performAuthenticatedHandlerRequest(
		t,
		http.MethodGet,
		"/insights/streaks",
		"/insights/streaks",
		"",
		handler.GetStreaks,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	response := decodeHandlerResponse[StreaksResult](t, recorder)
	if len(response.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(response.Entries))
	}
	if response.Entries[0].Length != 2 || response.Entries[0].StartDate != "2026-12-01" {
		t.Fatalf("unexpected entry: %+v", response.Entries[0])
	}
}
