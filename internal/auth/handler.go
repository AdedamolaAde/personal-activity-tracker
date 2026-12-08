package auth

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Handler struct {
	service            *Service
	sessionService     *SessionService
	accessTokenService *AccessTokenService
	secureCookies      bool
}

func NewHandler(
	svc *Service,
	sessionSvc *SessionService,
	accessTokenSvc *AccessTokenService,
	secureCookies bool,
) *Handler {
	return &Handler{
		service:            svc,
		sessionService:     sessionSvc,
		accessTokenService: accessTokenSvc,
		secureCookies:      secureCookies,
	}
}

type registerRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type errorResponse struct {
	Error string `json:"error"`
}

type sessionResponse struct {
	ID         string  `json:"id"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt *string `json:"last_used_at"`
	ExpiresAt  string  `json:"expires_at"`
	IsCurrent  bool    `json:"is_current"`
}

type createAccessTokenRequest struct {
	Name      string     `json:"name"`
	Scopes    []string   `json:"scopes"`
	ExpiresAt *time.Time `json:"expires_at"`
}

type accessTokenResponse struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Scopes     []string `json:"scopes"`
	ExpiresAt  *string  `json:"expires_at"`
	RevokedAt  *string  `json:"revoked_at"`
	LastUsedAt *string  `json:"last_used_at"`
	CreatedAt  string   `json:"created_at"`
}

type createdAccessTokenResponse struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Scopes    []string `json:"scopes"`
	ExpiresAt *string  `json:"expires_at"`
	CreatedAt string   `json:"created_at"`
	Token     string   `json:"token"`
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var request registerRequest
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return
	}

	result, err := h.service.Register(r.Context(), RegisterInput{
		Email:       request.Email,
		Password:    request.Password,
		DisplayName: request.DisplayName,
	})

	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid registration details")

		case errors.Is(err, ErrEmailAlreadyExists):
			writeError(w, http.StatusConflict, "email already registered")

		default:
			writeError(w, http.StatusInternalServerError, "registration failed")
		}

		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)

	json.NewEncoder(w).Encode(result)
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var request loginRequest
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return
	}

	result, err := h.service.Login(r.Context(), LoginInput{
		Email:    request.Email,
		Password: request.Password,
	})

	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid login details")

		case errors.Is(err, ErrInvalidCredentials):
			writeError(w, http.StatusUnauthorized, "invalid email or password")

		default:
			writeError(w, http.StatusInternalServerError, "login failed")
		}

		return
	}

	token, err := h.sessionService.Create(r.Context(), result.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "login failed")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(defaultSessionExpiry),
		MaxAge:   int(defaultSessionExpiry.Seconds()),
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	json.NewEncoder(w).Encode(result)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	sessionID, ok := SessionIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "authentication context missing")
		return
	}

	if err := h.sessionService.Revoke(r.Context(), sessionID); err != nil {
		writeError(w, http.StatusInternalServerError, "logout failed")
		return
	}

	h.clearSessionCookie(w)

	w.WriteHeader(http.StatusNoContent)
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	json.NewEncoder(w).Encode(errorResponse{
		Error: message,
	})
}

func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
	})
}

func (h *Handler) RevokeSession(w http.ResponseWriter, r *http.Request) {
	sessionIDString := chi.URLParam(r, "sessionID")

	var targetSessionID pgtype.UUID
	if err := targetSessionID.Scan(sessionIDString); err != nil || !targetSessionID.Valid {
		writeError(w, http.StatusBadRequest, "invalid session ID")
		return
	}

	userIDString, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "authentication context missing")
		return
	}

	var userID pgtype.UUID
	if err := userID.Scan(userIDString); err != nil {
		writeError(w, http.StatusInternalServerError, "invalid authentication context")
		return
	}

	currentSessionID, ok := SessionIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "authentication context missing")
		return
	}

	err := h.sessionService.RevokeForUser(
		r.Context(),
		targetSessionID,
		userID,
	)

	if err != nil {
		switch {
		case errors.Is(err, ErrSessionNotFound):
			writeError(w, http.StatusNotFound, "session not found")

		default:
			writeError(w, http.StatusInternalServerError, "session revocation failed")
		}

		return
	}

	if targetSessionID == currentSessionID {
		h.clearSessionCookie(w)
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListSessions(w http.ResponseWriter, r *http.Request) {
	userIDString, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "authentication context missing")
		return
	}

	var userID pgtype.UUID
	if err := userID.Scan(userIDString); err != nil {
		writeError(w, http.StatusInternalServerError, "invalid authentication context")
		return
	}

	currentSessionID, ok := SessionIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "authentication context missing")
		return
	}

	sessions, err := h.sessionService.ListActiveSessions(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not retrieve sessions")
		return
	}

	response := make([]sessionResponse, 0, len(sessions))

	for _, session := range sessions {
		item := sessionResponse{
			ID:        session.ID.String(),
			CreatedAt: session.CreatedAt.Time.Format(time.RFC3339),
			ExpiresAt: session.ExpiresAt.Time.Format(time.RFC3339),
			IsCurrent: session.ID == currentSessionID,
		}

		if session.LastUsedAt.Valid {
			lastUsedAt := session.LastUsedAt.Time.Format(time.RFC3339)
			item.LastUsedAt = &lastUsedAt
		}

		response = append(response, item)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	json.NewEncoder(w).Encode(response)
}

func (h *Handler) CreateAccessToken(w http.ResponseWriter, r *http.Request) {
	var req createAccessTokenRequest

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	var extra interface{}
	if err := decoder.Decode(&extra); err != io.EOF {
		writeError(w, http.StatusBadRequest, "request must contain only one JSON object")
		return
	}

	userIDString, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "authentication context missing")
		return
	}

	var userID pgtype.UUID
	if err := userID.Scan(userIDString); err != nil {
		writeError(w, http.StatusInternalServerError, "invalid authentication context")
		return
	}

	created, err := h.accessTokenService.Create(
		r.Context(),
		userID,
		req.Name,
		req.Scopes,
		req.ExpiresAt,
	)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidAccessTokenName):
			writeError(w, http.StatusBadRequest, "access token name is required")

		case errors.Is(err, ErrInvalidAccessTokenScope):
			writeError(w, http.StatusBadRequest, "invalid access token scope")

		default:
			writeError(w, http.StatusInternalServerError, "could not create access token")
		}
		return
	}

	var expiresAt *string
	if created.ExpiresAt.Valid {
		formatted := created.ExpiresAt.Time.Format(time.RFC3339)
		expiresAt = &formatted
	}

	response := createdAccessTokenResponse{
		ID:        created.ID.String(),
		Name:      created.Name,
		Scopes:    created.Scopes,
		ExpiresAt: expiresAt,
		CreatedAt: created.CreatedAt.Time.Format(time.RFC3339),
		Token:     created.Token,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(response)
}

func (h *Handler) ListAccessTokens(w http.ResponseWriter, r *http.Request) {
	userIDString, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "authentication context missing")
		return
	}

	var userID pgtype.UUID
	if err := userID.Scan(userIDString); err != nil {
		writeError(w, http.StatusInternalServerError, "invalid authentication context")
		return
	}

	tokens, err := h.accessTokenService.List(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not retrieve access tokens")
		return
	}

	response := make([]accessTokenResponse, 0, len(tokens))

	for _, token := range tokens {
		item := accessTokenResponse{
			ID:        token.ID.String(),
			Name:      token.Name,
			Scopes:    token.Scopes,
			CreatedAt: token.CreatedAt.Time.Format(time.RFC3339),
		}

		if token.ExpiresAt.Valid {
			value := token.ExpiresAt.Time.Format(time.RFC3339)
			item.ExpiresAt = &value
		}

		if token.RevokedAt.Valid {
			value := token.RevokedAt.Time.Format(time.RFC3339)
			item.RevokedAt = &value
		}

		if token.LastUsedAt.Valid {
			value := token.LastUsedAt.Time.Format(time.RFC3339)
			item.LastUsedAt = &value
		}

		response = append(response, item)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)
}

func (h *Handler) RevokeAccessToken(w http.ResponseWriter, r *http.Request) {
	userIDString, ok := UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusInternalServerError, "authentication context missing")
		return
	}

	var userID pgtype.UUID
	if err := userID.Scan(userIDString); err != nil {
		writeError(w, http.StatusInternalServerError, "invalid authentication context")
		return
	}

	tokenIDString := chi.URLParam(r, "tokenID")

	var tokenID pgtype.UUID
	if err := tokenID.Scan(tokenIDString); err != nil {
		writeError(w, http.StatusBadRequest, "invalid access token ID")
		return
	}

	err := h.accessTokenService.Revoke(r.Context(), tokenID, userID)
	if err != nil {
		if errors.Is(err, ErrAccessTokenNotFound) {
			writeError(w, http.StatusNotFound, "access token not found")
			return
		}

		writeError(w, http.StatusInternalServerError, "could not revoke access token")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
