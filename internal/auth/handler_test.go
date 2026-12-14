package auth

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/csrf"
	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func newTestHandlerWithSession(
	mock *mockUserCreator,
	sessionMock *mockSessionRepository,
	secureCookies bool,
) *Handler {
	return NewHandler(
		NewService(mock),
		NewSessionService(sessionMock),
		NewAccessTokenService(&mockAccessTokenRepository{}),
		secureCookies,
	)
}

func newTestHandler(mock *mockUserCreator) *Handler {
	return newTestHandlerWithSession(
		mock,
		&mockSessionRepository{},
		false,
	)
}

func addAuthContext(
	r *http.Request,
	userID pgtype.UUID,
	sessionID pgtype.UUID,
) *http.Request {
	ctx := context.WithValue(
		r.Context(),
		userIDContextKey,
		userID.String(),
	)

	ctx = context.WithValue(
		ctx,
		sessionIDContextKey,
		sessionID,
	)

	return r.WithContext(ctx)
}

func TestRegisterHandlerSuccess(t *testing.T) {
	mock := &mockUserCreator{
		user: generateddb.User{
			ID:          pgtype.UUID{Valid: true},
			Email:       "test@example.com",
			DisplayName: "Test User",
			Timezone:    "Africa/Lagos",
		},
	}

	handler := newTestHandler(mock)

	body := []byte(`{
		"email": "test@example.com",
		"password": "SecurePassword123",
		"display_name": "Test User"
	}`)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/register",
		bytes.NewReader(body),
	)

	recorder := httptest.NewRecorder()

	handler.Register(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s",
			recorder.Code, recorder.Body.String())
	}

	if recorder.Header().Get("Content-Type") != "application/json" {
		t.Fatal("expected application/json content type")
	}

	response := decodeResponseData[RegisteredUser](t, recorder)

	if response.Email != "test@example.com" {
		t.Errorf("unexpected email: %s", response.Email)
	}

	if response.DisplayName != "Test User" {
		t.Errorf("unexpected display name: %s", response.DisplayName)
	}

	if response.Timezone != "Africa/Lagos" {
		t.Errorf("unexpected timezone: %s", response.Timezone)
	}
}

func TestRegisterHandlerInvalidJSON(t *testing.T) {
	handler := newTestHandler(&mockUserCreator{})

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/register",
		bytes.NewBufferString(`{"email":`),
	)

	recorder := httptest.NewRecorder()

	handler.Register(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", recorder.Code)
	}
}

func TestRegisterHandlerDuplicateEmail(t *testing.T) {
	mock := &mockUserCreator{
		err: &pgconn.PgError{
			Code:           "23505",
			ConstraintName: "users_email_idx",
		},
	}

	handler := newTestHandler(mock)

	body := []byte(`{
		"email": "test@example.com",
		"password": "SecurePassword123",
		"display_name": "Test User"
	}`)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/register",
		bytes.NewReader(body),
	)

	recorder := httptest.NewRecorder()

	handler.Register(recorder, request)

	if recorder.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s",
			recorder.Code, recorder.Body.String())
	}
}

func TestRegisterHandlerDisabled(t *testing.T) {
	mock := &mockUserCreator{}

	handler := NewHandler(
		NewService(mock, WithRegistrationEnabled(false)),
		NewSessionService(&mockSessionRepository{}),
		NewAccessTokenService(&mockAccessTokenRepository{}),
		false,
	)

	body := []byte(`{
		"email": "test@example.com",
		"password": "SecurePassword123",
		"display_name": "Test User"
	}`)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/register",
		bytes.NewReader(body),
	)

	recorder := httptest.NewRecorder()

	handler.Register(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s",
			recorder.Code, recorder.Body.String())
	}

	// The user creator should not have been called.
	if mock.created {
		t.Fatal("user creator should not be called when registration is disabled")
	}
}

func TestRegisterHandlerUnknownField(t *testing.T) {
	handler := newTestHandler(&mockUserCreator{})

	body := []byte(`{
		"email": "test@example.com",
		"password": "SecurePassword123",
		"display_name": "Test User",
		"admin": true
	}`)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/register",
		bytes.NewReader(body),
	)

	recorder := httptest.NewRecorder()

	handler.Register(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", recorder.Code)
	}
}

func TestRegisterHandlerMultipleJSONValues(t *testing.T) {
	handler := newTestHandler(&mockUserCreator{})

	body := `{
		"email": "test@example.com",
		"password": "SecurePassword123",
		"display_name": "Test User"
	} {"extra": true}`

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/register",
		bytes.NewBufferString(body),
	)

	recorder := httptest.NewRecorder()

	handler.Register(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", recorder.Code)
	}
}

func TestLoginHandlerSuccess(t *testing.T) {
	password := "SecurePassword123"

	passwordHash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	mock := &mockUserCreator{
		existingUser: generateddb.User{
			Email:        "test@example.com",
			PasswordHash: passwordHash,
			DisplayName:  "Test User",
			Timezone:     "Africa/Lagos",
			ID: pgtype.UUID{
				Bytes: [16]byte{1},
				Valid: true,
			},
		},
	}
	sessionMock := &mockSessionRepository{}

	handler := newTestHandlerWithSession(
		mock,
		sessionMock,
		false,
	)

	body := []byte(`{
		"email": "test@example.com",
		"password": "SecurePassword123"
	}`)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/login",
		bytes.NewReader(body),
	)

	recorder := httptest.NewRecorder()

	handler.Login(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s",
			recorder.Code, recorder.Body.String())
	}

	cookies := recorder.Result().Cookies()

	if len(cookies) != 2 {
		t.Fatalf("expected 2 cookies, got %d", len(cookies))
	}

	var sessionCookie, csrfCookie *http.Cookie
	for _, c := range cookies {
		switch c.Name {
		case "session":
			sessionCookie = c
		case csrf.CookieName:
			csrfCookie = c
		}
	}

	if sessionCookie == nil {
		t.Fatal("expected session cookie")
	}
	if csrfCookie == nil {
		t.Fatal("expected csrf_token cookie")
	}
	if csrfCookie.HttpOnly {
		t.Errorf("expected csrf_token cookie to not be HttpOnly")
	}
	if csrfCookie.Value == "" {
		t.Errorf("expected csrf_token cookie to have a value")
	}

	if sessionCookie.Value == "" {
		t.Error("expected session cookie to contain a token")
	}

	if !sessionCookie.HttpOnly {
		t.Error("expected session cookie to be HttpOnly")
	}

	if sessionCookie.Secure {
		t.Error("expected Secure to be false in this test")
	}

	if sessionCookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("expected SameSite=Lax, got %v", sessionCookie.SameSite)
	}

	if sessionCookie.Path != "/" {
		t.Errorf("expected cookie path /, got %q", sessionCookie.Path)
	}

	if sessionCookie.MaxAge != int(defaultSessionExpiry.Seconds()) {
		t.Errorf("unexpected cookie MaxAge: %d", sessionCookie.MaxAge)
	}

	if sessionCookie.Expires.IsZero() || !sessionCookie.Expires.After(time.Now()) {
		t.Error("expected cookie expiry to be in the future")
	}

	if !sessionMock.createArg.UserID.Valid {
		t.Error("expected session to be associated with a valid user ID")
	}

	if sessionMock.createArg.UserID != mock.existingUser.ID {
		t.Error("session was creasted for the wrong user")
	}

	expectedHash := HashSessionToken(sessionCookie.Value)

	if sessionMock.createArg.TokenHash != expectedHash {
		t.Error("expected database to receive the hashed session token")
	}

	if sessionMock.createArg.TokenHash == sessionCookie.Value {
		t.Error("raw session token must not be stored in the database")
	}

	response := decodeResponseData[RegisteredUser](t, recorder)

	if response.Email != "test@example.com" {
		t.Errorf("unexpected email: %s", response.Email)
	}

	if response.DisplayName != "Test User" {
		t.Errorf("unexpected display name: %s", response.DisplayName)
	}

	if response.Timezone != "Africa/Lagos" {
		t.Errorf("unexpected timezone: %s", response.Timezone)
	}

}

func TestLoginHandlerInvalidCredentials(t *testing.T) {
	handler := newTestHandler(&mockUserCreator{
		lookupErr: pgx.ErrNoRows,
	})

	body := `{
	"email": "test@example.com",
	"password": "WrongPassword123"
	}`

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/login",
		bytes.NewBufferString(body),
	)

	recorder := httptest.NewRecorder()

	handler.Login(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s",
			recorder.Code, recorder.Body.String())
	}
}

func TestLoginHandlerInvalidJSON(t *testing.T) {
	handler := newTestHandler(&mockUserCreator{})

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/login",
		bytes.NewBufferString(`{"email":`),
	)

	recorder := httptest.NewRecorder()

	handler.Login(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", recorder.Code)
	}
}

func TestLoginHandlerUnknownField(t *testing.T) {
	handler := newTestHandler(&mockUserCreator{})

	body := `{
		"email":	"test@example.com",
		"password":	"SecurePassword123",
		"admin":	true
	}`

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/login",
		bytes.NewBufferString(body),
	)

	recorder := httptest.NewRecorder()

	handler.Login(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", recorder.Code)
	}
}

func TestLoginHandlerMultipleJSONValues(t *testing.T) {
	handler := newTestHandler(&mockUserCreator{})

	body := `{
		"email": "test@example.com"
		"password": "SecurePassword123"
	} {"extra": true}`

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/login",
		bytes.NewBufferString(body),
	)

	recorder := httptest.NewRecorder()

	handler.Login(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", recorder.Code)
	}
}

func TestLoginHandlerSessionCreationFailure(t *testing.T) {
	password := "correct-password-123"

	passwordHash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	mock := &mockUserCreator{
		existingUser: generateddb.User{
			ID: pgtype.UUID{
				Bytes: [16]byte{1},
				Valid: true,
			},
			Email:        "test@exmaple.com",
			PasswordHash: passwordHash,
			DisplayName:  "Test User",
			Timezone:     "Africa/Lagos",
		},
	}

	sessionMock := &mockSessionRepository{
		createErr: errors.New("database unavailable"),
	}

	handler := newTestHandlerWithSession(
		mock,
		sessionMock,
		false,
	)

	body := `{
		"email":	"test@example.com",
		"password":	"correct-password-123"
	}`

	request := httptest.NewRequest(
		http.MethodPost,
		"/login",
		strings.NewReader(body),
	)

	recorder := httptest.NewRecorder()

	handler.Login(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusInternalServerError,
			recorder.Code,
		)
	}

	if len(recorder.Result().Cookies()) != 0 {
		t.Error("expected no session cookie when session creation fails")
	}
}

func TestLogoutHandlerSuccess(t *testing.T) {
	sessionID := pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	sessionMock := &mockSessionRepository{}

	handler := newTestHandlerWithSession(
		&mockUserCreator{},
		sessionMock,
		false,
	)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/logout",
		nil,
	)

	ctx := context.WithValue(
		request.Context(),
		sessionIDContextKey,
		sessionID,
	)

	request = request.WithContext(ctx)

	recorder := httptest.NewRecorder()

	handler.Logout(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s",
			recorder.Code, recorder.Body.String())
	}

	if sessionMock.deletedID != sessionID {
		t.Error("expected the correct session to be revoked")
	}

	cookies := recorder.Result().Cookies()

	if len(cookies) != 1 {
		t.Fatalf("expected 1 cookie, got %d", len(cookies))
	}

	cookie := cookies[0]

	if cookie.Name != "session" {
		t.Errorf("expected session cookie, got %q", cookie.Name)
	}

	if cookie.Value != "" {
		t.Error("expected cleared cookie value")
	}

	if cookie.MaxAge != -1 {
		t.Errorf("expected Maxage -1, got %d", cookie.MaxAge)
	}

	if !cookie.HttpOnly {
		t.Error("expected cookie to remain HttpOnly")
	}

	if cookie.Path != "/" {
		t.Errorf("expected cookie path /, got %q", cookie.Path)
	}
}

func TestLogoutHandlerRevocationFailure(t *testing.T) {
	sessionID := pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	sessionMock := &mockSessionRepository{
		deleteErr: errors.New("database unavailable"),
	}

	handler := newTestHandlerWithSession(
		&mockUserCreator{},
		sessionMock,
		false,
	)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/logout",
		nil,
	)

	ctx := context.WithValue(
		request.Context(),
		sessionIDContextKey,
		sessionID,
	)

	request = request.WithContext(ctx)

	recorder := httptest.NewRecorder()

	handler.Logout(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s",
			recorder.Code, recorder.Body.String())
	}

	if len(recorder.Result().Cookies()) != 0 {
		t.Error("expected no cleared cookie when revocation fails")
	}
}

func TestListSessionsHandlerSuccess(t *testing.T) {
	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	currentSessionID := pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	otherSessionID := pgtype.UUID{
		Bytes: [16]byte{3},
		Valid: true,
	}

	mock := &mockSessionRepository{
		listedSessions: []generateddb.ListActiveSessionsForUserRow{
			{
				ID:        currentSessionID,
				UserID:    userID,
				CreatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
				LastUsedAt: pgtype.Timestamptz{
					Time:  time.Now(),
					Valid: true,
				},
				ExpiresAt: pgtype.Timestamptz{
					Time:  time.Now().Add(24 * time.Hour),
					Valid: true,
				},
			},
			{
				ID:        otherSessionID,
				UserID:    userID,
				CreatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
				ExpiresAt: pgtype.Timestamptz{
					Time:  time.Now().Add(48 * time.Hour),
					Valid: true,
				},
			},
		},
	}

	handler := newTestHandlerWithSession(
		&mockUserCreator{},
		mock,
		false,
	)

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/auth/sessions",
		nil,
	)

	request = addAuthContext(request, userID, currentSessionID)

	recorder := httptest.NewRecorder()

	handler.ListSessions(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s",
			recorder.Code, recorder.Body.String())
	}

	if mock.listUserID != userID {
		t.Fatal("expected sessions to be retrieved for the authenticated user")
	}

	response := decodeResponseData[[]sessionResponse](t, recorder)

	if len(response) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(response))
	}

	if !response[0].IsCurrent {
		t.Error("expected the first session to be marked as current")
	}

	if response[1].IsCurrent {
		t.Error("expected the second session not to be marked as current")
	}

	if response[0].LastUsedAt == nil {
		t.Error("expected last_used_at to be populated")
	}

	if response[1].LastUsedAt != nil {
		t.Error("expected last_used_at to be null for an unused session")
	}

	body := recorder.Body.String()

	if strings.Contains(body, "token_hash") {
		t.Error("response must not expose token hashes")
	}

	if strings.Contains(body, "user_id") {
		t.Error("response must not expose internal user IDs")
	}
}

func TestListSessionsHandlerDatabaseError(t *testing.T) {
	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	sessionID := pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	mock := &mockSessionRepository{
		listErr: errors.New("database unavailable"),
	}

	handler := newTestHandlerWithSession(
		&mockUserCreator{},
		mock,
		false,
	)

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/auth/sessions",
		nil,
	)

	request = addAuthContext(request, userID, sessionID)

	recorder := httptest.NewRecorder()

	handler.ListSessions(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", recorder.Code)
	}
}

func TestRevokeSessionHandlerSuccress(t *testing.T) {
	userID := pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	currentSessionID := pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	targetSessionID := pgtype.UUID{
		Bytes: [16]byte{3},
		Valid: true,
	}

	mock := &mockSessionRepository{
		deleteForUserRowsAffected: 1,
	}

	handler := newTestHandlerWithSession(
		&mockUserCreator{},
		mock,
		false,
	)

	request := httptest.NewRequest(
		http.MethodConnect,
		"/api/v1/auth/sessions"+targetSessionID.String(),
		nil,
	)

	request = addAuthContext(request, userID, currentSessionID)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("sessionID", targetSessionID.String())
	request = request.WithContext(context.WithValue(
		request.Context(),
		chi.RouteCtxKey,
		rctx,
	))

	recorder := httptest.NewRecorder()

	handler.RevokeSession(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s",
			recorder.Code, recorder.Body.String())
	}

	if mock.deleteForUserArg.ID != targetSessionID {
		t.Error("expected revocation to be scoped to the authenticated user")
	}

	if mock.deleteForUserArg.UserID != userID {
		t.Error("expected revocation to be scoped to the authenticated user")
	}

	if len(recorder.Result().Cookies()) != 0 {
		t.Error("expected current session cookie to remain untouched")
	}
}

func TestRevokeCurrentSessionClearsCookie(t *testing.T) {
	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	currentSessionID := pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	mock := &mockSessionRepository{
		deleteForUserRowsAffected: 1,
	}

	handler := newTestHandlerWithSession(
		&mockUserCreator{},
		mock,
		false,
	)

	request := httptest.NewRequest(
		http.MethodDelete,
		"/api/v1/auth/sessions/"+currentSessionID.String(),
		nil,
	)

	request = addAuthContext(request, userID, currentSessionID)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("sessionID", currentSessionID.String())
	request = request.WithContext(context.WithValue(
		request.Context(),
		chi.RouteCtxKey,
		rctx,
	))

	recorder := httptest.NewRecorder()

	handler.RevokeSession(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", recorder.Code)
	}

	cookies := recorder.Result().Cookies()

	if len(cookies) != 1 {
		t.Fatalf("expected 1 clearing cookie, got %d", len(cookies))
	}

	if cookies[0].Name != "session" || cookies[0].MaxAge != -1 {
		t.Error("expected the session cookie to be cleared")
	}
}

func TestRevokeSessionHandlerInvalidID(t *testing.T) {
	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	currentSessionID := pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	handler := newTestHandler(&mockUserCreator{})

	request := httptest.NewRequest(
		http.MethodDelete,
		"/api/v1/auth/sessions/invalid-id",
		nil,
	)

	request = addAuthContext(request, userID, currentSessionID)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("sessionID", "invalid-id")
	request = request.WithContext(context.WithValue(
		request.Context(),
		chi.RouteCtxKey,
		rctx,
	))

	recorder := httptest.NewRecorder()

	handler.RevokeSession(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", recorder.Code)
	}
}

func TestRevokeSessionHandlerNotFound(t *testing.T) {
	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	currentSessionID := pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	targetSessionID := pgtype.UUID{
		Bytes: [16]byte{3},
		Valid: true,
	}

	mock := &mockSessionRepository{
		deleteForUserRowsAffected: 0,
	}

	handler := newTestHandlerWithSession(
		&mockUserCreator{},
		mock,
		false,
	)

	request := httptest.NewRequest(
		http.MethodDelete,
		"/api/v1/auth/sessions/"+targetSessionID.String(),
		nil,
	)

	request = addAuthContext(request, userID, currentSessionID)

	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("sessionID", targetSessionID.String())
	request = request.WithContext(context.WithValue(
		request.Context(),
		chi.RouteCtxKey,
		rctx,
	))

	recorder := httptest.NewRecorder()

	handler.RevokeSession(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s",
			recorder.Code, recorder.Body.String())
	}
}

func TestCreateAccessTokenHandlerSuccess(t *testing.T) {
	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	sessionID := pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	tokenID := pgtype.UUID{
		Bytes: [16]byte{3},
		Valid: true,
	}

	now := time.Now().UTC()

	repo := &mockAccessTokenRepository{
		createdToken: generateddb.AccessToken{
			ID:        tokenID,
			UserID:    userID,
			Name:      "GitHub Integration",
			Scopes:    []string{"applications:read"},
			CreatedAt: pgtype.Timestamptz{Time: now, Valid: true},
		},
	}

	handler := NewHandler(
		NewService(&mockUserCreator{}),
		NewSessionService(&mockSessionRepository{}),
		NewAccessTokenService(repo),
		false,
	)

	body := `{
		"name": "GitHub Integration",
		"scopes": ["applications:read"]
	}`

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/tokens",
		strings.NewReader(body),
	)

	request = addAuthContext(request, userID, sessionID)

	recorder := httptest.NewRecorder()

	handler.CreateAccessToken(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s",
			recorder.Code, recorder.Body.String())
	}

	if recorder.Header().Get("Content-Type") != "application/json" {
		t.Fatal("expected application/json content type")
	}

	response := decodeResponseData[createdAccessTokenResponse](t, recorder)

	if response.ID != tokenID.String() {
		t.Errorf("unexpected token ID: %s", response.ID)
	}

	if response.Name != "GitHub Integration" {
		t.Errorf("unexpected token name: %s", response.Name)
	}

	if response.Token == "" {
		t.Error("expected the response to contain the raw access token")
	}

	if len(response.Scopes) != 1 || response.Scopes[0] != "applications:read" {
		t.Errorf("unexpected scopes: %v", response.Scopes)
	}

	if repo.createArg.UserID != userID {
		t.Error("expected token to belong to the authenticated user")
	}

	if repo.createArg.TokenHash == "" {
		t.Error("expected a token hash to be stored")
	}

	if repo.createArg.TokenHash == response.Token {
		t.Error("raw access token must not be stored in the database")
	}

	expectedHash, err := HashAccessToken(response.Token)
	if err != nil {
		t.Fatalf("hash response token: %v", err)
	}

	if repo.createArg.TokenHash != expectedHash {
		t.Error("stored token hash does not match the returned token")
	}
}

func TestCreateAccessTokenHandlerInvalidJSON(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	sessionID := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}

	handler := NewHandler(
		NewService(&mockUserCreator{}),
		NewSessionService(&mockSessionRepository{}),
		NewAccessTokenService(&mockAccessTokenRepository{}),
		false,
	)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/tokens",
		strings.NewReader(`{"name": "GitHub Integration",`),
	)
	request = addAuthContext(request, userID, sessionID)

	recorder := httptest.NewRecorder()
	handler.CreateAccessToken(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s",
			http.StatusBadRequest,
			recorder.Code,
			recorder.Body.String(),
		)
	}
}

func TestCreateAccessTokenHandlerMissingName(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	sessionID := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}

	handler := NewHandler(
		NewService(&mockUserCreator{}),
		NewSessionService(&mockSessionRepository{}),
		NewAccessTokenService(&mockAccessTokenRepository{}),
		false,
	)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/tokens",
		strings.NewReader(`{"scopes": ["applications:read"]}`),
	)
	request = addAuthContext(request, userID, sessionID)

	recorder := httptest.NewRecorder()
	handler.CreateAccessToken(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s",
			http.StatusBadRequest,
			recorder.Code,
			recorder.Body.String(),
		)
	}
}

func TestCreateAccessTokenHandlerUnknownField(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	sessionID := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}

	handler := NewHandler(
		NewService(&mockUserCreator{}),
		NewSessionService(&mockSessionRepository{}),
		NewAccessTokenService(&mockAccessTokenRepository{}),
		false,
	)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/tokens",
		strings.NewReader(`{
			"name": "GitHub Integration",
			"scopes": ["applications:read"],
			"unexpected_field": true
		}`),
	)
	request = addAuthContext(request, userID, sessionID)

	recorder := httptest.NewRecorder()
	handler.CreateAccessToken(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s",
			http.StatusBadRequest,
			recorder.Code,
			recorder.Body.String(),
		)
	}
}

func TestCreateAccessTokenHandlerInvalidScope(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	sessionID := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}

	handler := NewHandler(
		NewService(&mockUserCreator{}),
		NewSessionService(&mockSessionRepository{}),
		NewAccessTokenService(&mockAccessTokenRepository{}),
		false,
	)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/tokens",
		strings.NewReader(`{
			"name": "GitHub Integration",
			"scopes": ["applications:read", "unknown:scope"]
		}`),
	)
	request = addAuthContext(request, userID, sessionID)

	recorder := httptest.NewRecorder()
	handler.CreateAccessToken(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s",
			http.StatusBadRequest,
			recorder.Code,
			recorder.Body.String(),
		)
	}
}

func TestCreateAccessTokenHandlerServiceError(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	sessionID := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}

	repo := &mockAccessTokenRepository{
		createErr: errors.New("database error"),
	}

	handler := NewHandler(
		NewService(&mockUserCreator{}),
		NewSessionService(&mockSessionRepository{}),
		NewAccessTokenService(repo),
		false,
	)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/tokens",
		strings.NewReader(`{"name": "GitHub Integration"}`),
	)
	request = addAuthContext(request, userID, sessionID)

	recorder := httptest.NewRecorder()
	handler.CreateAccessToken(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d: %s",
			http.StatusInternalServerError,
			recorder.Code,
			recorder.Body.String(),
		)
	}
}

func TestListAccessTokensHandlerSuccess(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	sessionID := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}
	tokenID := pgtype.UUID{Bytes: [16]byte{3}, Valid: true}
	now := time.Now().UTC()

	repo := &mockAccessTokenRepository{
		listedTokens: []generateddb.ListAccessTokensForUserRow{
			{
				ID:        tokenID,
				Name:      "GitHub Integration",
				Scopes:    []string{"applications:read"},
				CreatedAt: pgtype.Timestamptz{Time: now, Valid: true},
			},
		},
	}

	handler := NewHandler(
		NewService(&mockUserCreator{}),
		NewSessionService(&mockSessionRepository{}),
		NewAccessTokenService(repo),
		false,
	)

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/auth/tokens",
		nil,
	)
	request = addAuthContext(request, userID, sessionID)

	recorder := httptest.NewRecorder()
	handler.ListAccessTokens(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s",
			http.StatusOK,
			recorder.Code,
			recorder.Body.String(),
		)
	}

	response := decodeResponseData[[]accessTokenResponse](t, recorder)

	if len(response) != 1 {
		t.Fatalf("expected 1 token, got %d", len(response))
	}

	if response[0].ID != tokenID.String() {
		t.Errorf("expected token ID %s, got %s", tokenID.String(), response[0].ID)
	}

	if response[0].Name != "GitHub Integration" {
		t.Errorf("expected token name GitHub Integration, got %s", response[0].Name)
	}

	if len(response[0].Scopes) != 1 || response[0].Scopes[0] != "applications:read" {
		t.Errorf("unexpected scopes: %v", response[0].Scopes)
	}

	if repo.listUserID != userID {
		t.Errorf("expected user ID %v, got %v", userID, repo.listUserID)
	}
}

func TestListAccessTokensHandlerServiceError(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	sessionID := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}

	repo := &mockAccessTokenRepository{
		listErr: errors.New("database error"),
	}

	handler := NewHandler(
		NewService(&mockUserCreator{}),
		NewSessionService(&mockSessionRepository{}),
		NewAccessTokenService(repo),
		false,
	)

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/auth/tokens",
		nil,
	)
	request = addAuthContext(request, userID, sessionID)

	recorder := httptest.NewRecorder()
	handler.ListAccessTokens(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d: %s",
			http.StatusInternalServerError,
			recorder.Code,
			recorder.Body.String(),
		)
	}
}

func TestRevokeAccessTokenHandlerSuccess(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	sessionID := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}
	tokenID := pgtype.UUID{Bytes: [16]byte{3}, Valid: true}

	repo := &mockAccessTokenRepository{
		revokeRowsAffected: 1,
	}

	handler := NewHandler(
		NewService(&mockUserCreator{}),
		NewSessionService(&mockSessionRepository{}),
		NewAccessTokenService(repo),
		false,
	)

	request := httptest.NewRequest(
		http.MethodDelete,
		"/api/v1/auth/tokens/"+tokenID.String(),
		nil,
	)
	request = addAuthContext(request, userID, sessionID)

	router := chi.NewRouter()
	router.Delete("/api/v1/auth/tokens/{tokenID}", handler.RevokeAccessToken)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d: %s",
			http.StatusNoContent,
			recorder.Code,
			recorder.Body.String(),
		)
	}

	if repo.revokeArg.ID != tokenID {
		t.Errorf("expected token ID %v, got %v", tokenID, repo.revokeArg.ID)
	}

	if repo.revokeArg.UserID != userID {
		t.Errorf("expected user ID %v, got %v", userID, repo.revokeArg.UserID)
	}
}

func TestRevokeAccessTokenHandlerInvalidUUID(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	sessionID := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}

	handler := NewHandler(
		NewService(&mockUserCreator{}),
		NewSessionService(&mockSessionRepository{}),
		NewAccessTokenService(&mockAccessTokenRepository{}),
		false,
	)

	request := httptest.NewRequest(
		http.MethodDelete,
		"/api/v1/auth/tokens/invalid-uuid",
		nil,
	)
	request = addAuthContext(request, userID, sessionID)

	router := chi.NewRouter()
	router.Delete("/api/v1/auth/tokens/{tokenID}", handler.RevokeAccessToken)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s",
			http.StatusBadRequest,
			recorder.Code,
			recorder.Body.String(),
		)
	}
}

func TestRevokeAccessTokenHandlerNotFound(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	sessionID := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}
	tokenID := pgtype.UUID{Bytes: [16]byte{3}, Valid: true}

	repo := &mockAccessTokenRepository{
		revokeRowsAffected: 0,
	}

	handler := NewHandler(
		NewService(&mockUserCreator{}),
		NewSessionService(&mockSessionRepository{}),
		NewAccessTokenService(repo),
		false,
	)

	request := httptest.NewRequest(
		http.MethodDelete,
		"/api/v1/auth/tokens/"+tokenID.String(),
		nil,
	)
	request = addAuthContext(request, userID, sessionID)

	router := chi.NewRouter()
	router.Delete("/api/v1/auth/tokens/{tokenID}", handler.RevokeAccessToken)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d: %s",
			http.StatusNotFound,
			recorder.Code,
			recorder.Body.String(),
		)
	}
}

func TestRevokeAccessTokenHandlerServiceError(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	sessionID := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}
	tokenID := pgtype.UUID{Bytes: [16]byte{3}, Valid: true}

	repo := &mockAccessTokenRepository{
		revokeErr: errors.New("database error"),
	}

	handler := NewHandler(
		NewService(&mockUserCreator{}),
		NewSessionService(&mockSessionRepository{}),
		NewAccessTokenService(repo),
		false,
	)

	request := httptest.NewRequest(
		http.MethodDelete,
		"/api/v1/auth/tokens/"+tokenID.String(),
		nil,
	)
	request = addAuthContext(request, userID, sessionID)

	router := chi.NewRouter()
	router.Delete("/api/v1/auth/tokens/{tokenID}", handler.RevokeAccessToken)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d: %s",
			http.StatusInternalServerError,
			recorder.Code,
			recorder.Body.String(),
		)
	}
}
