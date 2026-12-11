package tracker

import (
	"net/http"
	"strconv"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// ReminderHandler exposes the reminder inbox and scheduling endpoints.
type ReminderHandler struct {
	reminders *ReminderService
}

func NewReminderHandler(reminders *ReminderService) *ReminderHandler {
	return &ReminderHandler{reminders: reminders}
}

type scheduleReminderRequest struct {
	RemindAt     *time.Time `json:"remind_at"`
	DeliverAfter *time.Time `json:"deliver_after"`
	Channel      *string    `json:"channel"`
}

type acknowledgeReminderRequest struct {
	Acknowledged bool `json:"acknowledged"`
}

type reminderResponse struct {
	ID             string     `json:"id"`
	TaskID         *string    `json:"task_id"`
	ApplicationID  *string    `json:"application_id"`
	RemindAt       *time.Time `json:"remind_at"`
	DeliverAfter   *time.Time `json:"deliver_after"`
	Channel        string     `json:"channel"`
	Status         string     `json:"status"`
	Attempts       int32      `json:"attempts"`
	SentAt         *time.Time `json:"sent_at"`
	AcknowledgedAt *time.Time `json:"acknowledged_at"`
	LastError      *string    `json:"last_error"`
	CreatedAt      *time.Time `json:"created_at"`
}

func reminderDTO(value generateddb.Reminder) reminderResponse {
	return reminderResponse{
		ID:             uuidString(value.ID),
		TaskID:         nullableUUID(value.TaskID),
		ApplicationID:  nullableUUID(value.ApplicationID),
		RemindAt:       nullableTime(value.RemindAt),
		DeliverAfter:   nullableTime(value.DeliverAfter),
		Channel:        value.Channel,
		Status:         value.Status,
		Attempts:       value.Attempts,
		SentAt:         nullableTime(value.SentAt),
		AcknowledgedAt: nullableTime(value.AcknowledgedAt),
		LastError:      value.LastError,
		CreatedAt:      nullableTime(value.CreatedAt),
	}
}

func (h *ReminderHandler) ScheduleForApplication(w http.ResponseWriter, r *http.Request) {
	applicationID, err := parseUUID(chi.URLParam(r, "applicationID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid application ID")
		return
	}

	h.schedule(w, r, pgtype.UUID{}, applicationID)
}

func (h *ReminderHandler) ScheduleForTask(w http.ResponseWriter, r *http.Request) {
	taskID, err := parseUUID(chi.URLParam(r, "taskID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid task ID")
		return
	}

	h.schedule(w, r, taskID, pgtype.UUID{})
}

func (h *ReminderHandler) schedule(
	w http.ResponseWriter,
	r *http.Request,
	taskID pgtype.UUID,
	applicationID pgtype.UUID,
) {
	var request scheduleReminderRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	if request.RemindAt == nil {
		writeAPIError(w, r, http.StatusBadRequest, "remind_at is required")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	var deliverAfter pgtype.Timestamptz
	if request.DeliverAfter != nil {
		deliverAfter = pgtype.Timestamptz{
			Time:  *request.DeliverAfter,
			Valid: true,
		}
	}

	result, err := h.reminders.Schedule(r.Context(), userID, ScheduleReminderInput{
		TaskID:        taskID,
		ApplicationID: applicationID,
		RemindAt:      *request.RemindAt,
		DeliverAfter:  deliverAfter,
		Channel:       request.Channel,
	})
	if err != nil {
		respondServiceError(w, r, err, "schedule reminder")
		return
	}

	writeSuccess(w, r, http.StatusCreated, reminderDTO(result))
}

func (h *ReminderHandler) ListReminders(w http.ResponseWriter, r *http.Request) {
	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	query := r.URL.Query()

	applicationID, err := parseOptionalUUID(query.Get("application_id"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid application_id")
		return
	}

	taskID, err := parseOptionalUUID(query.Get("task_id"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid task_id")
		return
	}

	limit, offset, err := parsePagination(r)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid pagination parameters")
		return
	}

	remindFrom, err := parseTime(query.Get("remind_from"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid remind_from")
		return
	}

	remindTo, err := parseTime(query.Get("remind_to"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid remind_to")
		return
	}

	var unread *bool
	if value := query.Get("unread"); value != "" {
		parsed, parseErr := strconv.ParseBool(value)
		if parseErr != nil {
			writeAPIError(w, r, http.StatusBadRequest, "invalid unread")
			return
		}
		unread = &parsed
	}

	input := ListRemindersInput{
		Status:        stringPointer(query.Get("status")),
		Channel:       stringPointer(query.Get("channel")),
		ApplicationID: applicationID,
		TaskID:        taskID,
		Unread:        unread,
		RemindFrom:    remindFrom,
		RemindTo:      remindTo,
		PageOffset:    offset,
		PageLimit:     limit,
	}

	results, err := h.reminders.List(r.Context(), userID, input)
	if err != nil {
		respondServiceError(w, r, err, "list reminders")
		return
	}

	total, err := h.reminders.Count(r.Context(), userID, input)
	if err != nil {
		respondServiceError(w, r, err, "list reminders")
		return
	}

	response := make([]reminderResponse, 0, len(results))
	for _, item := range results {
		response = append(response, reminderDTO(item))
	}

	page, pageSize := pageMetadata(limit, offset)
	writeSuccessList(w, r, http.StatusOK, response, page, pageSize, total)
}

func (h *ReminderHandler) GetReminder(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "reminderID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid reminder ID")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	result, err := h.reminders.Get(r.Context(), id, userID)
	if err != nil {
		respondServiceError(w, r, err, "get reminder")
		return
	}

	writeSuccess(w, r, http.StatusOK, reminderDTO(result))
}

func (h *ReminderHandler) AcknowledgeReminder(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "reminderID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid reminder ID")
		return
	}

	var request acknowledgeReminderRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	if !request.Acknowledged {
		writeAPIError(w, r, http.StatusBadRequest, "acknowledged must be true")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	result, err := h.reminders.Acknowledge(r.Context(), id, userID)
	if err != nil {
		respondServiceError(w, r, err, "acknowledge reminder")
		return
	}

	writeSuccess(w, r, http.StatusOK, reminderDTO(result))
}

func (h *ReminderHandler) CancelReminder(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "reminderID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid reminder ID")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	if _, err := h.reminders.Cancel(r.Context(), id, userID); err != nil {
		respondServiceError(w, r, err, "cancel reminder")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
