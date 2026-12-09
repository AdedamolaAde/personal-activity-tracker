package auth

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"
)

type updateProfileRequest struct {
	DisplayName            *string  `json:"display_name"`
	Timezone               *string  `json:"timezone"`
	EmailReminders         *bool    `json:"email_reminders"`
	ReminderOffsetsMinutes *[]int32 `json:"reminder_offsets_minutes"`
}

// GetProfile returns the authenticated user's account settings.
func (h *Handler) GetProfile(w http.ResponseWriter, r *http.Request) {
	userID, ok := profileUserID(r)
	if !ok {
		writeError(w, http.StatusInternalServerError, "authentication context missing")
		return
	}

	profile, err := h.service.GetProfile(r.Context(), userID)
	if err != nil {
		if IsProfileNotFound(err) {
			writeError(w, http.StatusNotFound, "profile not found")
			return
		}

		writeError(w, http.StatusInternalServerError, "could not load profile")
		return
	}

	writeProfile(w, http.StatusOK, profile)
}

// UpdateProfile applies a partial update to the authenticated user's settings.
func (h *Handler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var request updateProfileRequest
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return
	}

	userID, ok := profileUserID(r)
	if !ok {
		writeError(w, http.StatusInternalServerError, "authentication context missing")
		return
	}

	profile, err := h.service.UpdateProfile(
		r.Context(),
		userID,
		UpdateProfileInput{
			DisplayName:            request.DisplayName,
			Timezone:               request.Timezone,
			EmailReminders:         request.EmailReminders,
			ReminderOffsetsMinutes: request.ReminderOffsetsMinutes,
		},
	)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid profile details")

		case IsProfileNotFound(err):
			writeError(w, http.StatusNotFound, "profile not found")

		default:
			writeError(w, http.StatusInternalServerError, "could not update profile")
		}

		return
	}

	writeProfile(w, http.StatusOK, profile)
}

func profileUserID(r *http.Request) (pgtype.UUID, bool) {
	userIDString, ok := UserIDFromContext(r.Context())
	if !ok {
		return pgtype.UUID{}, false
	}

	var userID pgtype.UUID
	if err := userID.Scan(userIDString); err != nil || !userID.Valid {
		return pgtype.UUID{}, false
	}

	return userID, true
}

func writeProfile(w http.ResponseWriter, status int, profile UserProfile) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(profile)
}
