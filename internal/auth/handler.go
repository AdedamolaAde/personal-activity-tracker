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
	service        *Service
	sessionService *SessionService
	secureCookies  bool
}

func NewHandler(
	svc *Service,
	sessionSvc *SessionService,
	secureCookies bool,
) *Handler {
	return &Handler{
		service:        svc,
		sessionService: sessionSvc,
		secureCookies:  secureCookies,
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
