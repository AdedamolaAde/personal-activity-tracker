package auth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestAuthMiddlewareMissingCookie(t *testing.T) {
	sessionMock := &mockSessionRepository{}
	sessionService := NewSessionService(sessionMock)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	})

	handler := AuthMiddleware(sessionService, next)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", recorder.Code)
	}
}

func TestAuthMiddlewareInvalidSession(t *testing.T) {
	sessionMock := &mockSessionRepository{
		getErr: ErrInvalidSession,
	}

	sessionService := NewSessionService(sessionMock)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	})

	handler := AuthMiddleware(sessionService, next)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.AddCookie(&http.Cookie{
		Name:  "session",
		Value: "invalid-token",
	})

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", recorder.Code)
	}
}

func TestAuthMiddlewareValidSession(t *testing.T) {
	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	sessionMock := &mockSessionRepository{
		foundSession: generateddb.Session{
			UserID: userID,
			ExpiresAt: pgtype.Timestamptz{
				Time:  time.Now().Add(time.Hour),
				Valid: true,
			},
		},
	}

	sessionService := NewSessionService(sessionMock)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserID, ok := UserIDFromContext(r.Context())

		if !ok {
			t.Error("expected user ID in request context")
			return
		}

		if gotUserID != userID.String() {
			t.Errorf("expected user ID %q, got %q", userID.String(), gotUserID)
		}

		w.WriteHeader(http.StatusOK)
	})

	handler := AuthMiddleware(sessionService, next)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.AddCookie(&http.Cookie{
		Name:  "session",
		Value: "valid-token",
	})

	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
}

func TestAuthMiddlewareExpiredSession(t *testing.T) {
	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	sessionMock := &mockSessionRepository{
		foundSession: generateddb.Session{
			UserID: userID,
			ExpiresAt: pgtype.Timestamptz{
				Time: time.Now().Add(-time.Hour),
			},
		},
	}

	sessionService := NewSessionService(sessionMock)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	})

	handler := AuthMiddleware(sessionService, next)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.AddCookie(&http.Cookie{
		Name:  "session",
		Value: "expired-token",
	})

	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", recorder.Code)
	}
}

func TestAccessTokenMiddlewareMissingHeader(t *testing.T) {
	repo := &mockAccessTokenRepository{}
	service := NewAccessTokenService(repo)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	})

	handler := AccessTokenMiddleware(service, next)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", recorder.Code)
	}
}

func TestAccessTokenMiddlewareInvalidFormat(t *testing.T) {
	repo := &mockAccessTokenRepository{}
	service := NewAccessTokenService(repo)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	})

	handler := AccessTokenMiddleware(service, next)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.Header.Set("Authorization", "Basic some-token")

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", recorder.Code)
	}
}

func TestAccessTokenMiddlewareEmptyBearerToken(t *testing.T) {
	repo := &mockAccessTokenRepository{}
	service := NewAccessTokenService(repo)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	})

	handler := AccessTokenMiddleware(service, next)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.Header.Set("Authorization", "Bearer ")

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", recorder.Code)
	}
}

func TestAccessTokenMiddlewareInvalidToken(t *testing.T) {
	repo := &mockAccessTokenRepository{
		getErr: pgx.ErrNoRows,
	}

	service := NewAccessTokenService(repo)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	})

	handler := AccessTokenMiddleware(service, next)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.Header.Set("Authorization", "Bearer invalid-token")

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", recorder.Code)
	}
}

func TestAccessTokenMiddlewareExpiredToken(t *testing.T) {
	repo := &mockAccessTokenRepository{
		foundToken: generateddb.AccessToken{
			ID: pgtype.UUID{
				Bytes: [16]byte{3},
				Valid: true,
			},
			UserID: pgtype.UUID{
				Bytes: [16]byte{1},
				Valid: true,
			},
			ExpiresAt: pgtype.Timestamptz{
				Time:  time.Now().Add(-time.Hour),
				Valid: true,
			},
		},
	}

	service := NewAccessTokenService(repo)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	})

	handler := AccessTokenMiddleware(service, next)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.Header.Set("Authorization", "Bearer expired-token")

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", recorder.Code)
	}

	if repo.updatedID.Valid {
		t.Error("last used should not be updated for an expired token")
	}
}

func TestAccessTokenMiddlewareDatabaseError(t *testing.T) {
	repo := &mockAccessTokenRepository{
		getErr: errors.New("database error"),
	}

	service := NewAccessTokenService(repo)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	})

	handler := AccessTokenMiddleware(service, next)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.Header.Set("Authorization", "Bearer valid-looking-token")

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 401, got %d", recorder.Code)
	}
}

func TestAccessTokenMiddlewareValidToken(t *testing.T) {
	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	tokenID := pgtype.UUID{
		Bytes: [16]byte{3},
		Valid: true,
	}

	repo := &mockAccessTokenRepository{
		foundToken: generateddb.AccessToken{
			ID:     tokenID,
			UserID: userID,
			ExpiresAt: pgtype.Timestamptz{
				Time:  time.Now().Add(time.Hour),
				Valid: true,
			},
		},
	}

	service := NewAccessTokenService(repo)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserID, ok := UserIDFromContext(r.Context())

		if !ok {
			t.Error("expected user ID in request context")
			return
		}

		if gotUserID != userID.String() {
			t.Errorf("expected user ID %q, got %q",
				userID.String(), gotUserID)
		}

		w.WriteHeader(http.StatusOK)
	})

	handler := AccessTokenMiddleware(service, next)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.Header.Set("Authorization", "Bearer valid-token")

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}

	if repo.updatedID != tokenID {
		t.Errorf("expected last-used update for token %v, got %v",
			tokenID, repo.updatedID)
	}
}
