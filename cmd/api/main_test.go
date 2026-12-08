package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/auth"
	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/tracker"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// -----------------------------------------------------------------------------
// Test IDs and credentials
// -----------------------------------------------------------------------------

var (
	integrationUserID = pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	integrationSessionID = pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	integrationAccessTokenID = pgtype.UUID{
		Bytes: [16]byte{3},
		Valid: true,
	}
)

const (
	integrationSessionToken = "integration-session-token"
	integrationAccessToken  = "integration-access-token"
)

// -----------------------------------------------------------------------------
// Authentication repository fakes
// -----------------------------------------------------------------------------

type integrationUserRepository struct{}

func (r *integrationUserRepository) CreateUser(
	context.Context,
	generateddb.CreateUserParams,
) (generateddb.User, error) {
	return generateddb.User{}, nil
}

func (r *integrationUserRepository) GetUserByEmail(
	context.Context,
	string,
) (generateddb.User, error) {
	return generateddb.User{}, pgx.ErrNoRows
}

type integrationSessionRepository struct {
	session       generateddb.Session
	expectedHash  string
	getErr        error
	lastUsedCalls int
}

func (r *integrationSessionRepository) CreateSession(
	context.Context,
	generateddb.CreateSessionParams,
) (generateddb.Session, error) {
	return generateddb.Session{}, nil
}

func (r *integrationSessionRepository) GetSessionByTokenHash(
	_ context.Context,
	tokenHash string,
) (generateddb.Session, error) {
	if r.getErr != nil {
		return generateddb.Session{}, r.getErr
	}

	if tokenHash != r.expectedHash {
		return generateddb.Session{}, pgx.ErrNoRows
	}

	return r.session, nil
}

func (r *integrationSessionRepository) DeleteSession(
	context.Context,
	pgtype.UUID,
) error {
	return nil
}

func (r *integrationSessionRepository) UpdateSessionLastUsed(
	context.Context,
	pgtype.UUID,
) error {
	r.lastUsedCalls++
	return nil
}

func (r *integrationSessionRepository) ListActiveSessionsForUser(
	context.Context,
	pgtype.UUID,
) ([]generateddb.ListActiveSessionsForUserRow, error) {
	return nil, nil
}

func (r *integrationSessionRepository) DeleteSessionForUser(
	context.Context,
	generateddb.DeleteSessionForUserParams,
) (int64, error) {
	return 1, nil
}

type integrationAccessTokenRepository struct {
	token         generateddb.AccessToken
	expectedHash  string
	getErr        error
	lastUsedCalls int
}

func (r *integrationAccessTokenRepository) CreateAccessToken(
	context.Context,
	generateddb.CreateAccessTokenParams,
) (generateddb.AccessToken, error) {
	return generateddb.AccessToken{}, nil
}

func (r *integrationAccessTokenRepository) GetAccessTokenByHash(
	_ context.Context,
	tokenHash string,
) (generateddb.AccessToken, error) {
	if r.getErr != nil {
		return generateddb.AccessToken{}, r.getErr
	}

	if tokenHash != r.expectedHash {
		return generateddb.AccessToken{}, pgx.ErrNoRows
	}

	return r.token, nil
}

func (r *integrationAccessTokenRepository) ListAccessTokensForUser(
	context.Context,
	pgtype.UUID,
) ([]generateddb.ListAccessTokensForUserRow, error) {
	return nil, nil
}

func (r *integrationAccessTokenRepository) RevokeAccessTokenForUser(
	context.Context,
	generateddb.RevokeAccessTokenForUserParams,
) (int64, error) {
	return 1, nil
}

func (r *integrationAccessTokenRepository) UpdateAccessTokenLastUsed(
	context.Context,
	pgtype.UUID,
) error {
	r.lastUsedCalls++
	return nil
}

// -----------------------------------------------------------------------------
// Tracker repository fakes
// -----------------------------------------------------------------------------

type integrationApplicationRepository struct {
	listCalled   bool
	listUserID   pgtype.UUID
	createCalled bool
}

func (r *integrationApplicationRepository) CreateApplication(
	context.Context,
	generateddb.CreateApplicationParams,
) (generateddb.Application, error) {
	r.createCalled = true
	return generateddb.Application{}, nil
}

func (r *integrationApplicationRepository) GetApplicationByID(
	context.Context,
	generateddb.GetApplicationByIDParams,
) (generateddb.Application, error) {
	return generateddb.Application{}, pgx.ErrNoRows
}

func (r *integrationApplicationRepository) ListApplications(
	_ context.Context,
	arg generateddb.ListApplicationsParams,
) ([]generateddb.Application, error) {
	r.listCalled = true
	r.listUserID = arg.UserID
	return []generateddb.Application{}, nil
}

func (r *integrationApplicationRepository) UpdateApplication(
	context.Context,
	generateddb.UpdateApplicationParams,
) (generateddb.Application, error) {
	return generateddb.Application{}, nil
}

func (r *integrationApplicationRepository) ArchiveApplication(
	context.Context,
	generateddb.ArchiveApplicationParams,
) (int64, error) {
	return 1, nil
}

type integrationTaskRepository struct{}

func (r *integrationTaskRepository) CreateTask(
	context.Context,
	generateddb.CreateTaskParams,
) (generateddb.Task, error) {
	return generateddb.Task{}, nil
}

func (r *integrationTaskRepository) GetTaskByID(
	context.Context,
	generateddb.GetTaskByIDParams,
) (generateddb.Task, error) {
	return generateddb.Task{}, pgx.ErrNoRows
}

func (r *integrationTaskRepository) ListTasks(
	context.Context,
	generateddb.ListTasksParams,
) ([]generateddb.Task, error) {
	return []generateddb.Task{}, nil
}

func (r *integrationTaskRepository) UpdateTask(
	context.Context,
	generateddb.UpdateTaskParams,
) (generateddb.Task, error) {
	return generateddb.Task{}, nil
}

func (r *integrationTaskRepository) ArchiveTask(
	context.Context,
	generateddb.ArchiveTaskParams,
) (int64, error) {
	return 1, nil
}

type integrationActivityRepository struct{}

func (r *integrationActivityRepository) CreateActivity(
	context.Context,
	generateddb.CreateActivityParams,
) (generateddb.Activity, error) {
	return generateddb.Activity{}, nil
}

func (r *integrationActivityRepository) GetActivityByID(
	context.Context,
	generateddb.GetActivityByIDParams,
) (generateddb.Activity, error) {
	return generateddb.Activity{}, pgx.ErrNoRows
}

func (r *integrationActivityRepository) ListActivities(
	context.Context,
	generateddb.ListActivitiesParams,
) ([]generateddb.Activity, error) {
	return []generateddb.Activity{}, nil
}

// -----------------------------------------------------------------------------
// Router test setup
// -----------------------------------------------------------------------------

type integrationTestEnvironment struct {
	router          http.Handler
	sessionRepo     *integrationSessionRepository
	accessTokenRepo *integrationAccessTokenRepository
	applicationRepo *integrationApplicationRepository
}

func newIntegrationTestEnvironment(
	t *testing.T,
	scopes []string,
) *integrationTestEnvironment {
	t.Helper()

	sessionRepo := &integrationSessionRepository{
		expectedHash: auth.HashSessionToken(integrationSessionToken),
		session: generateddb.Session{
			ID:     integrationSessionID,
			UserID: integrationUserID,
			ExpiresAt: pgtype.Timestamptz{
				Time:  time.Now().Add(time.Hour),
				Valid: true,
			},
		},
	}

	accessTokenHash, err := auth.HashAccessToken(integrationAccessToken)
	if err != nil {
		t.Fatalf("hash integration access token: %v", err)
	}

	accessTokenRepo := &integrationAccessTokenRepository{
		expectedHash: accessTokenHash,
		token: generateddb.AccessToken{
			ID:     integrationAccessTokenID,
			UserID: integrationUserID,
			Scopes: scopes,
		},
	}

	sessionService := auth.NewSessionService(sessionRepo)
	accessTokenService := auth.NewAccessTokenService(accessTokenRepo)

	authService := auth.NewService(&integrationUserRepository{})

	authHandler := auth.NewHandler(
		authService,
		sessionService,
		accessTokenService,
		false,
	)

	applicationRepo := &integrationApplicationRepository{}

	applicationService := tracker.NewApplicationService(applicationRepo)
	taskService := tracker.NewTaskService(&integrationTaskRepository{})
	activityService := tracker.NewActivityService(&integrationActivityRepository{})

	trackerHandler := tracker.NewHandler(
		applicationService,
		taskService,
		activityService,
	)

	router := newRouter(
		&APIServer{},
		authHandler,
		sessionService,
		accessTokenService,
		trackerHandler,
	)

	return &integrationTestEnvironment{
		router:          router,
		sessionRepo:     sessionRepo,
		accessTokenRepo: accessTokenRepo,
		applicationRepo: applicationRepo,
	}
}

func performIntegrationRequest(
	router http.Handler,
	method string,
	path string,
	sessionToken string,
	accessToken string,
	body string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(
		method,
		path,
		strings.NewReader(body),
	)

	if sessionToken != "" {
		request.AddCookie(&http.Cookie{
			Name:  "session",
			Value: sessionToken,
		})
	}

	if accessToken != "" {
		request.Header.Set(
			"Authorization",
			"Bearer "+accessToken,
		)
	}

	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	return response
}

// -----------------------------------------------------------------------------
// Router integration tests
// -----------------------------------------------------------------------------

func TestRouterApplicationsRequiresAuthentication(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/applications",
		"",
		"",
		"",
	)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusUnauthorized,
			response.Code,
			response.Body.String(),
		)
	}

	if env.applicationRepo.listCalled {
		t.Fatal("application repository should not be called")
	}
}

func TestRouterApplicationsAcceptsValidSession(t *testing.T) {
	env := newIntegrationTestEnvironment(t, nil)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/applications",
		integrationSessionToken,
		"",
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.applicationRepo.listCalled {
		t.Fatal("expected application repository to be called")
	}

	if env.applicationRepo.listUserID != integrationUserID {
		t.Fatal("expected authenticated user ID to reach application repository")
	}

	if env.sessionRepo.lastUsedCalls != 1 {
		t.Fatalf(
			"expected session last-used update once, got %d",
			env.sessionRepo.lastUsedCalls,
		)
	}
}

func TestRouterApplicationsAcceptsScopedAccessToken(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/applications",
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !env.applicationRepo.listCalled {
		t.Fatal("expected application repository to be called")
	}

	if env.applicationRepo.listUserID != integrationUserID {
		t.Fatal("expected access-token user ID to reach application repository")
	}

	if env.accessTokenRepo.lastUsedCalls != 1 {
		t.Fatalf(
			"expected access token last-used update once, got %d",
			env.accessTokenRepo.lastUsedCalls,
		)
	}
}

func TestRouterRejectsAccessTokenWithoutRequiredScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"tasks:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/applications",
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.applicationRepo.listCalled {
		t.Fatal("application repository should not be called without the required scope")
	}
}

func TestRouterRejectsWriteWithReadOnlyAccessToken(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodPost,
		"/api/v1/applications",
		"",
		integrationAccessToken,
		`{"role_title":"Backend Developer"}`,
	)

	if response.Code != http.StatusForbidden {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusForbidden,
			response.Code,
			response.Body.String(),
		)
	}

	if env.applicationRepo.createCalled {
		t.Fatal("application should not be created without the write scope")
	}
}

func TestRouterInvalidAccessTokenDoesNotFallbackToSession(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"applications:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/applications",
		integrationSessionToken,
		"invalid-access-token",
		"",
	)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusUnauthorized,
			response.Code,
			response.Body.String(),
		)
	}

	if env.sessionRepo.lastUsedCalls != 0 {
		t.Fatal("session authentication must not be attempted after an invalid bearer token")
	}

	if env.applicationRepo.listCalled {
		t.Fatal("application repository should not be called")
	}
}

func TestRouterMeRequiresProfileScope(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"profile:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/me",
		"",
		integrationAccessToken,
		"",
	)

	if response.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			response.Code,
			response.Body.String(),
		)
	}

	if !strings.Contains(response.Body.String(), integrationUserID.String()) {
		t.Fatalf(
			"expected response to contain authenticated user ID, got %s",
			response.Body.String(),
		)
	}
}

func TestRouterMeRejectsSessionAuthentication(t *testing.T) {
	env := newIntegrationTestEnvironment(
		t,
		[]string{"profile:read"},
	)

	response := performIntegrationRequest(
		env.router,
		http.MethodGet,
		"/api/v1/me",
		integrationSessionToken,
		"",
		"",
	)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusUnauthorized,
			response.Code,
			response.Body.String(),
		)
	}
}
