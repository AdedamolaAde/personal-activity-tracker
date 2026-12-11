package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/requestmeta"
	"github.com/jackc/pgx/v5/pgtype"
)

type contextKey string

const (
	userIDContextKey    contextKey = "userID"
	sessionIDContextKey contextKey = "sessionID"
	scopesContextKey    contextKey = "scopes"
)

func AuthMiddleware(
	sessionService *SessionService,
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session")
		if err != nil {
			writeError(w, r, http.StatusUnauthorized, "authentication required")
			return
		}

		session, err := sessionService.Validate(r.Context(), cookie.Value)
		if err != nil {
			if errors.Is(err, ErrInvalidSession) {
				writeError(w, r, http.StatusUnauthorized, "invalid or expired session")
				return
			}

			writeError(w, r, http.StatusInternalServerError, "internal server error")
			return
		}

		ctx := context.WithValue(
			r.Context(),
			userIDContextKey,
			session.UserID.String(),
		)

		ctx = context.WithValue(
			ctx,
			sessionIDContextKey,
			session.ID,
		)

		requestmeta.SetUserID(r.Context(), session.UserID.String())

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func AccessTokenMiddleware(
	accessTokenService *AccessTokenService,
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")

		if authHeader == "" {
			writeError(w, r, http.StatusUnauthorized, "authentication required")
			return
		}

		const bearerPrefix = "Bearer "

		if !strings.HasPrefix(authHeader, bearerPrefix) {
			writeError(w, r, http.StatusUnauthorized, "invalid authorization format")
			return
		}

		token := strings.TrimSpace(strings.TrimPrefix(authHeader, bearerPrefix))

		if token == "" {
			writeError(w, r, http.StatusUnauthorized, "authentication required")
			return
		}

		accessToken, err := accessTokenService.Validate(r.Context(), token)
		if err != nil {
			if errors.Is(err, ErrInvalidAccessToken) {
				writeError(w, r, http.StatusUnauthorized, "invalid or expired access token")
				return
			}
			writeError(w, r, http.StatusInternalServerError, "internal server error")
			return
		}

		ctx := context.WithValue(
			r.Context(),
			userIDContextKey,
			accessToken.UserID.String(),
		)

		ctx = context.WithValue(
			ctx,
			scopesContextKey,
			accessToken.Scopes,
		)

		requestmeta.SetUserID(r.Context(), accessToken.UserID.String())

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func AuthOrAccessTokenMiddleware(
	sessionService *SessionService,
	accessTokenService *AccessTokenService,
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			AccessTokenMiddleware(accessTokenService, next).ServeHTTP(w, r)
			return
		}

		AuthMiddleware(sessionService, next).ServeHTTP(w, r)
	})
}

func RequireScope(requiredScope string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Session-authenticated users have full tracker access.
		if _, ok := SessionIDFromContext(r.Context()); ok {
			next.ServeHTTP(w, r)
			return
		}

		// PAT requests must have the required scope.
		scopes, ok := ScopesFromContext(r.Context())
		if !ok {
			writeError(w, r, http.StatusForbidden, "insufficient permissions")
			return
		}

		for _, scope := range scopes {
			if scope == requiredScope {
				next.ServeHTTP(w, r)
				return
			}
		}

		writeError(w, r, http.StatusForbidden, "insufficient permissions")
	})
}

func UserIDFromContext(ctx context.Context) (string, bool) {
	userID, ok := ctx.Value(userIDContextKey).(string)
	if !ok || userID == "" {
		return "", false
	}
	return userID, true
}

func ScopesFromContext(ctx context.Context) ([]string, bool) {
	scopes, ok := ctx.Value(scopesContextKey).([]string)
	if !ok {
		return nil, false
	}

	return scopes, true
}

func SessionIDFromContext(ctw context.Context) (pgtype.UUID, bool) {
	sessionID, ok := ctw.Value(sessionIDContextKey).(pgtype.UUID)
	if !ok || !sessionID.Valid {
		return pgtype.UUID{}, false
	}

	return sessionID, true

}
