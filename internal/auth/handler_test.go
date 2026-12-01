package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func newTestHandler(mock *mockUserCreator) *Handler {
	return NewHandler(NewService(mock))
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
		},
	}

	handler := newTestHandler(mock)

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
