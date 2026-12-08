package auth

import (
	"context"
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

func TestAuthMiddlewareDatabaseError(t *testing.T) {
	sessionMock := &mockSessionRepository{
		getErr: errors.New("database unavailable"),
	}

	sessionService := NewSessionService(sessionMock)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	})

	handler := AuthMiddleware(sessionService, next)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.AddCookie(&http.Cookie{
		Name:  "session",
		Value: "some-token",
	})

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", recorder.Code)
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
			Scopes: []string{"profile:read", "applications:read"},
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

		gotScopes, ok := ScopesFromContext(r.Context())
		if !ok {
			t.Error("expected scopes in request context")
			return
		}

		if len(gotScopes) != 2 {
			t.Fatalf("expected 2 scopes, got %d", len(gotScopes))
		}

		if gotScopes[0] != "profile:read" || gotScopes[1] != "applications:read" {
			t.Errorf("unexpected scopes: %v", gotScopes)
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

func TestScopesFromContext(t *testing.T) {
	ctx := context.WithValue(
		context.Background(),
		scopesContextKey,
		[]string{"profile:read"},
	)

	scopes, ok := ScopesFromContext(ctx)

	if !ok {
		t.Fatal("expected scopes to be found")
	}

	if len(scopes) != 1 || scopes[0] != "profile:read" {
		t.Fatalf("unexpected scopes: %v", scopes)
	}
}

func TestScopesFromContextMissing(t *testing.T) {
	scopes, ok := ScopesFromContext(context.Background())

	if ok {
		t.Fatal("expected scopes not to be found")
	}

	if scopes != nil {
		t.Fatalf("expected nil scopes, got %v", scopes)
	}
}

func TestRequireScopeAllowed(t *testing.T) {
	ctx := context.WithValue(
		context.Background(),
		scopesContextKey,
		[]string{"profile:read", "applications:read"},
	)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := RequireScope("applications:read", next)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request = request.WithContext(ctx)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
}

func TestRequireScopeMissing(t *testing.T) {
	ctx := context.WithValue(
		context.Background(),
		scopesContextKey,
		[]string{"profile:read"},
	)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	})

	handler := RequireScope("applications:write", next)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request = request.WithContext(ctx)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("expected status 403, got %d", recorder.Code)
	}
}

func TestRequireScopeMissingContext(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	})

	handler := RequireScope(
		"profile:read",
		next,
	)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("expected status 403, got %d", recorder.Code)
	}
}

func TestAuthOrAccessTokenMiddlewareValidSession(t *testing.T) {
	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	sessionID := pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	sessionMock := &mockSessionRepository{
		foundSession: generateddb.Session{
			ID:     sessionID,
			UserID: userID,
			ExpiresAt: pgtype.Timestamptz{
				Time:  time.Now().Add(time.Hour),
				Valid: true,
			},
		},
	}

	sessionService := NewSessionService(sessionMock)
	tokenService := NewAccessTokenService(&mockAccessTokenRepository{})

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserID, ok := UserIDFromContext(r.Context())
		if !ok || gotUserID != userID.String() {
			t.Errorf("unexpected user ID: %q, found: %v", gotUserID, ok)
		}

		_, ok = SessionIDFromContext(r.Context())
		if !ok {
			t.Error("expected session ID in context")
		}

		w.WriteHeader(http.StatusOK)
	})

	handler := AuthOrAccessTokenMiddleware(
		sessionService,
		tokenService,
		next,
	)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.AddCookie(&http.Cookie{
		Name:  "session",
		Value: "valid-session",
	})

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
}

func TestAuthOrAccessTokenMiddlewareValidAccessToken(t *testing.T) {
	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	tokenID := pgtype.UUID{
		Bytes: [16]byte{2},
		Valid: true,
	}

	sessionService := NewSessionService(&mockSessionRepository{})

	tokenRepo := &mockAccessTokenRepository{
		foundToken: generateddb.AccessToken{
			ID:     tokenID,
			UserID: userID,
			Scopes: []string{"applications:read"},
			ExpiresAt: pgtype.Timestamptz{
				Time:  time.Now().Add(time.Hour),
				Valid: true,
			},
		},
	}

	tokenService := NewAccessTokenService(tokenRepo)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserID, ok := UserIDFromContext(r.Context())
		if !ok || gotUserID != userID.String() {
			t.Errorf("unexpected user ID: %q, found: %v", gotUserID, ok)
		}

		_, hasSession := SessionIDFromContext(r.Context())
		if hasSession {
			t.Error("PAT request should not have a session ID")
		}

		w.WriteHeader(http.StatusOK)
	})

	handler := AuthOrAccessTokenMiddleware(
		sessionService,
		tokenService,
		next,
	)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.Header.Set("Authorization", "Bearer valid-token")

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
}

func TestAuthOrAccessTokenMiddlewareInvalidTokenDoesNotFallbackToSession(t *testing.T) {
	userID := pgtype.UUID{
		Bytes: [16]byte{1},
		Valid: true,
	}

	sessionMock := &mockSessionRepository{
		foundSession: generateddb.Session{
			ID: pgtype.UUID{
				Bytes: [16]byte{2},
				Valid: true,
			},
			UserID: userID,
			ExpiresAt: pgtype.Timestamptz{
				Time:  time.Now().Add(time.Hour),
				Valid: true,
			},
		},
	}

	sessionService := NewSessionService(sessionMock)

	tokenRepo := &mockAccessTokenRepository{
		getErr: pgx.ErrNoRows,
	}

	tokenService := NewAccessTokenService(tokenRepo)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	})

	handler := AuthOrAccessTokenMiddleware(
		sessionService,
		tokenService,
		next,
	)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.Header.Set("Authorization", "Bearer invalid-token")
	request.AddCookie(&http.Cookie{
		Name:  "session",
		Value: "valid-session",
	})

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", recorder.Code)
	}
}

func TestAuthOrAccessTokenMiddlewareMissingCredentials(t *testing.T) {
	sessionService := NewSessionService(&mockSessionRepository{})
	tokenService := NewAccessTokenService(&mockAccessTokenRepository{})

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler should not be called")
	})

	handler := AuthOrAccessTokenMiddleware(
		sessionService,
		tokenService,
		next,
	)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d", recorder.Code)
	}
}

func TestRequireScopeAllowsSessionAuthentication(t *testing.T) {
	ctx := context.WithValue(
		context.Background(),
		sessionIDContextKey,
		pgtype.UUID{
			Bytes: [16]byte{1},
			Valid: true,
		},
	)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := RequireScope("applications:write", next)

	request := httptest.NewRequest(http.MethodPost, "/protected", nil)
	request = request.WithContext(ctx)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", recorder.Code)
	}
}
