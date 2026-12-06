package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
)

type contextKey string

const (
	userIDContextKey    contextKey = "userID"
	sessionIDContextKey contextKey = "sessionID"
)

func AuthMiddleware(
	sessionService *SessionService,
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session")
		if err != nil {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}

		session, err := sessionService.Validate(r.Context(), cookie.Value)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "invalid or expired session")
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
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}

		const bearerPrefix = "Bearer "

		if !strings.HasPrefix(authHeader, bearerPrefix) {
			writeError(w, http.StatusUnauthorized, "invalid authorization format")
			return
		}

		token := strings.TrimSpace(strings.TrimPrefix(authHeader, bearerPrefix))

		if token == "" {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}

		accessToken, err := accessTokenService.Validate(r.Context(), token)
		if err != nil {
			if errors.Is(err, ErrInvalidAccessToken) {
				writeError(w, http.StatusUnauthorized, "invalid or expired access token")
				return
			}
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}

		ctx := context.WithValue(
			r.Context(),
			userIDContextKey,
			accessToken.UserID.String(),
		)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func UserIDFromContext(ctx context.Context) (string, bool) {
	userID, ok := ctx.Value(userIDContextKey).(string)
	if !ok || userID == "" {
		return "", false
	}
	return userID, true
}

func SessionIDFromContext(ctw context.Context) (pgtype.UUID, bool) {
	sessionID, ok := ctw.Value(sessionIDContextKey).(pgtype.UUID)
	if !ok || !sessionID.Valid {
		return pgtype.UUID{}, false
	}

	return sessionID, true

}
