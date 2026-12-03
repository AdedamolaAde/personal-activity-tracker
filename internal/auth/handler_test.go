package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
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

	var response RegisteredUser

	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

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

	if len(cookies) != 1 {
		t.Fatalf("expected 1 cookie, got %d", len(cookies))
	}

	cookie := cookies[0]

	if cookie.Name != "session" {
		t.Errorf("expected cookie name session, got %q", cookie.Name)
	}

	if cookie.Value == "" {
		t.Error("expected session cookie to contain a token")
	}

	if !cookie.HttpOnly {
		t.Error("expected session cookie to be HttpOnly")
	}

	if cookie.Secure {
		t.Error("expected Secure to be false in this test")
	}

	if cookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("expected SameSite=Lax, got %v", cookie.SameSite)
	}

	if cookie.Path != "/" {
		t.Errorf("expected cookie path /, got %q", cookie.Path)
	}

	if cookie.MaxAge != int(defaultSessionExpiry.Seconds()) {
		t.Errorf("unexpected cookie MaxAge: %d", cookie.MaxAge)
	}

	if cookie.Expires.IsZero() || !cookie.Expires.After(time.Now()) {
		t.Error("expected cookie expiry to be in the future")
	}

	if !sessionMock.createArg.UserID.Valid {
		t.Error("expected session to be associated with a valid user ID")
	}

	if sessionMock.createArg.UserID != mock.existingUser.ID {
		t.Error("session was creasted for the wrong user")
	}

	expectedHash := HashSessionToken(cookie.Value)

	if sessionMock.createArg.TokenHash != expectedHash {
		t.Error("expected database to receive the hashed session token")
	}

	if sessionMock.createArg.TokenHash == cookie.Value {
		t.Error("raw session token must not be stored in the database")
	}

	var response RegisteredUser

	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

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
