package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestGetProfileHandlerSuccess(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{11}, Valid: true}
	now := time.Now().UTC()

	mock := &mockUserCreator{
		profileUser: generateddb.User{
			ID:                     userID,
			Email:                  "person@example.com",
			DisplayName:            "Person",
			Timezone:               "Europe/London",
			EmailReminders:         true,
			ReminderOffsetsMinutes: []int32{10080, 2880, 1440},
			CreatedAt:              pgtype.Timestamptz{Time: now, Valid: true},
			UpdatedAt:              pgtype.Timestamptz{Time: now, Valid: true},
		},
	}

	handler := newTestHandler(mock)
	request := addAuthContext(
		httptest.NewRequest(http.MethodGet, "/api/v1/me", nil),
		userID,
		pgtype.UUID{},
	)
	recorder := httptest.NewRecorder()

	handler.GetProfile(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	var profile UserProfile
	if err := json.Unmarshal(recorder.Body.Bytes(), &profile); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if profile.ID != userID || profile.Email != "person@example.com" {
		t.Fatalf("unexpected profile: %+v", profile)
	}
	if !profile.EmailReminders || len(profile.ReminderOffsetsMinutes) != 3 {
		t.Fatalf("unexpected settings: %+v", profile)
	}
}

func TestGetProfileHandlerNotFound(t *testing.T) {
	mock := &mockUserCreator{profileErr: pgx.ErrNoRows}
	handler := newTestHandler(mock)

	request := addAuthContext(
		httptest.NewRequest(http.MethodGet, "/api/v1/me", nil),
		pgtype.UUID{Valid: true},
		pgtype.UUID{},
	)
	recorder := httptest.NewRecorder()

	handler.GetProfile(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", recorder.Code)
	}
}

func TestUpdateProfileHandlerSuccess(t *testing.T) {
	userID := pgtype.UUID{Bytes: [16]byte{12}, Valid: true}
	now := time.Now().UTC()

	mock := &mockUserCreator{
		updatedUser: generateddb.User{
			ID:                     userID,
			Email:                  "person@example.com",
			DisplayName:            "Updated Person",
			Timezone:               "Europe/London",
			EmailReminders:         true,
			ReminderOffsetsMinutes: []int32{10080, 2880, 1440},
			CreatedAt:              pgtype.Timestamptz{Time: now, Valid: true},
			UpdatedAt:              pgtype.Timestamptz{Time: now, Valid: true},
		},
	}

	handler := newTestHandler(mock)
	request := addAuthContext(
		httptest.NewRequest(
			http.MethodPatch,
			"/api/v1/me",
			bytes.NewBufferString(`{
				"display_name": "Updated Person",
				"timezone": "Europe/London",
				"email_reminders": true,
				"reminder_offsets_minutes": [1440, 10080, 2880]
			}`),
		),
		userID,
		pgtype.UUID{},
	)
	recorder := httptest.NewRecorder()

	handler.UpdateProfile(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if mock.updateArg.DisplayName == nil || *mock.updateArg.DisplayName != "Updated Person" {
		t.Fatalf("unexpected display name argument: %v", mock.updateArg.DisplayName)
	}
	if mock.updateArg.Timezone == nil || *mock.updateArg.Timezone != "Europe/London" {
		t.Fatalf("unexpected timezone argument: %v", mock.updateArg.Timezone)
	}
	if got := mock.updateArg.ReminderOffsetsMinutes; len(got) != 3 || got[0] != 10080 {
		t.Fatalf("expected sorted offsets, got %v", got)
	}
}

func TestUpdateProfileHandlerInvalidInput(t *testing.T) {
	handler := newTestHandler(&mockUserCreator{})

	request := addAuthContext(
		httptest.NewRequest(
			http.MethodPatch,
			"/api/v1/me",
			bytes.NewBufferString(`{"timezone":"Local"}`),
		),
		pgtype.UUID{Valid: true},
		pgtype.UUID{},
	)
	recorder := httptest.NewRecorder()

	handler.UpdateProfile(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestUpdateProfileHandlerRejectsUnknownFields(t *testing.T) {
	handler := newTestHandler(&mockUserCreator{})

	request := addAuthContext(
		httptest.NewRequest(
			http.MethodPatch,
			"/api/v1/me",
			bytes.NewBufferString(`{"timezone":"UTC","is_admin":true}`),
		),
		pgtype.UUID{Valid: true},
		pgtype.UUID{},
	)
	recorder := httptest.NewRecorder()

	handler.UpdateProfile(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", recorder.Code)
	}
}

func TestUpdateProfileHandlerRejectsMultipleJSONValues(t *testing.T) {
	handler := newTestHandler(&mockUserCreator{})

	request := addAuthContext(
		httptest.NewRequest(
			http.MethodPatch,
			"/api/v1/me",
			bytes.NewBufferString(`{"timezone":"UTC"} {"timezone":"Europe/London"}`),
		),
		pgtype.UUID{Valid: true},
		pgtype.UUID{},
	)
	recorder := httptest.NewRecorder()

	handler.UpdateProfile(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", recorder.Code)
	}
}

func TestUpdateProfileHandlerRejectsEmptyBody(t *testing.T) {
	handler := newTestHandler(&mockUserCreator{})

	request := addAuthContext(
		httptest.NewRequest(
			http.MethodPatch,
			"/api/v1/me",
			bytes.NewBufferString(`{}`),
		),
		pgtype.UUID{Valid: true},
		pgtype.UUID{},
	)
	recorder := httptest.NewRecorder()

	handler.UpdateProfile(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", recorder.Code)
	}
}

func TestUpdateProfileHandlerMissingAuthentication(t *testing.T) {
	handler := newTestHandler(&mockUserCreator{})

	request := httptest.NewRequest(
		http.MethodPatch,
		"/api/v1/me",
		bytes.NewBufferString(`{"timezone":"UTC"}`),
	)
	recorder := httptest.NewRecorder()

	handler.UpdateProfile(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "authentication context missing") {
		t.Fatalf("unexpected body %q", recorder.Body.String())
	}
}
