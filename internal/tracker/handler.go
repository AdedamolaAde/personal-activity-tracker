package tracker

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/apiresponse"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/auth"
	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	defaultPageSize int32 = 20
	maxPageSize     int32 = 100
)

// Handler exposes the tracker HTTP API.
type Handler struct {
	applications *ApplicationService
	tasks        *TaskService
	activities   *ActivityService
	readModels   *ReadModelService
	insights     *InsightsService
}

func NewHandler(
	applications *ApplicationService,
	tasks *TaskService,
	activities *ActivityService,
	readModels ...*ReadModelService,
) *Handler {
	handler := &Handler{
		applications: applications,
		tasks:        tasks,
		activities:   activities,
	}

	if len(readModels) > 0 {
		handler.readModels = readModels[0]
	}

	return handler
}

func (h *Handler) WithInsights(insights *InsightsService) *Handler {
	h.insights = insights
	return h
}

func writeSuccess(w http.ResponseWriter, r *http.Request, status int, value any) {
	apiresponse.Write(w, r, status, value)
}

func writeSuccessList(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	value any,
	page, pageSize int32,
	total int64,
) {
	apiresponse.WriteList(w, r, status, value, page, pageSize, total)
}

func writeAPIError(w http.ResponseWriter, r *http.Request, status int, message string) {
	apiresponse.WriteError(
		w,
		r,
		status,
		apiresponse.CodeForStatus(status),
		message,
	)
}

func writeValidationError(
	w http.ResponseWriter,
	r *http.Request,
	message string,
	fields map[string]string,
) {
	apiresponse.WriteErrorFields(
		w,
		r,
		http.StatusBadRequest,
		apiresponse.ValidationCode(),
		message,
		fields,
	)
}

func pageMetadata(limit, offset int32) (int32, int32) {
	pageSize := limit
	if pageSize <= 0 {
		pageSize = defaultPageSize
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}

	return offset/pageSize + 1, pageSize
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		apiresponse.WriteErrorFields(
			w,
			r,
			http.StatusBadRequest,
			apiresponse.CodeInvalidRequest,
			"invalid request body",
			map[string]string{"body": "must be a single valid JSON object"},
		)
		return false
	}

	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		apiresponse.WriteErrorFields(
			w,
			r,
			http.StatusBadRequest,
			apiresponse.CodeInvalidRequest,
			"request must contain one JSON object",
			map[string]string{"body": "must contain exactly one JSON object"},
		)
		return false
	}

	return true
}

func userIDFromRequest(r *http.Request) (pgtype.UUID, error) {
	userIDString, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		return pgtype.UUID{}, errors.New("authentication context missing")
	}

	var userID pgtype.UUID
	if err := userID.Scan(userIDString); err != nil || !userID.Valid {
		return pgtype.UUID{}, errors.New("invalid authentication context")
	}

	return userID, nil
}

func parseUUID(value string) (pgtype.UUID, error) {
	var id pgtype.UUID

	if err := id.Scan(value); err != nil || !id.Valid {
		return pgtype.UUID{}, errors.New("invalid UUID")
	}

	return id, nil
}

func parseOptionalUUID(value string) (pgtype.UUID, error) {
	if strings.TrimSpace(value) == "" {
		return pgtype.UUID{}, nil
	}

	return parseUUID(value)
}

func parseTime(value string) (pgtype.Timestamptz, error) {
	if strings.TrimSpace(value) == "" {
		return pgtype.Timestamptz{}, nil
	}

	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return pgtype.Timestamptz{}, err
	}

	return pgtype.Timestamptz{
		Time:  parsed,
		Valid: true,
	}, nil
}

func parsePagination(r *http.Request) (int32, int32, error) {
	query := r.URL.Query()

	var limit int64
	var offset int64

	var err error

	if value := query.Get("limit"); value != "" {
		limit, err = strconv.ParseInt(value, 10, 32)
		if err != nil {
			return 0, 0, err
		}
	}

	if value := query.Get("offset"); value != "" {
		offset, err = strconv.ParseInt(value, 10, 32)
		if err != nil {
			return 0, 0, err
		}
	}

	if limit < 0 || offset < 0 {
		return 0, 0, errors.New("pagination values cannot be negative")
	}

	return int32(limit), int32(offset), nil
}

func respondServiceError(
	w http.ResponseWriter,
	r *http.Request,
	err error,
	operation string,
) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		var validationErr *ValidationError

		var fields map[string]string
		message := strings.TrimPrefix(
			err.Error(),
			ErrInvalidInput.Error()+": ",
		)

		if errors.As(err, &validationErr) {
			fields = map[string]string{
				validationErr.Field: validationErr.Message,
			}
			message = validationErr.Message
		}

		apiresponse.WriteErrorFields(
			w,
			r,
			http.StatusBadRequest,
			apiresponse.ValidationCode(),
			message,
			fields,
		)

	case errors.Is(err, ErrNotFound):
		apiresponse.WriteError(
			w,
			r,
			http.StatusNotFound,
			apiresponse.CodeNotFound,
			"record not found",
		)

	case errors.Is(err, ErrVersionConflict):
		apiresponse.WriteError(
			w,
			r,
			http.StatusPreconditionFailed,
			apiresponse.CodeVersionConflict,
			"record was modified by another request",
		)

	case errors.Is(err, ErrConflict):
		apiresponse.WriteError(
			w,
			r,
			http.StatusConflict,
			apiresponse.CodeConflict,
			"record already exists",
		)

	default:
		apiresponse.WriteError(
			w,
			r,
			http.StatusInternalServerError,
			apiresponse.CodeInternalError,
			operation+" failed",
		)
	}
}

func nullableTime(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}

	result := value.Time
	return &result
}

func nullableUUID(value pgtype.UUID) *string {
	if !value.Valid {
		return nil
	}

	result := value.String()
	return &result
}

func uuidString(value pgtype.UUID) string {
	if !value.Valid {
		return ""
	}

	return value.String()
}

// -----------------------------------------------------------------------------
// Application request and response structures
// -----------------------------------------------------------------------------

type createApplicationRequest struct {
	CompanyID      string          `json:"company_id"`
	RoleTitle      string          `json:"role_title"`
	EmploymentType *string         `json:"employment_type"`
	WorkMode       *string         `json:"work_mode"`
	Location       *string         `json:"location"`
	JobURL         *string         `json:"job_url"`
	Source         *string         `json:"source"`
	Status         *string         `json:"status"`
	Priority       *string         `json:"priority"`
	DeadlineAt     *time.Time      `json:"deadline_at"`
	AppliedAt      *time.Time      `json:"applied_at"`
	NextFollowUpAt *time.Time      `json:"next_follow_up_at"`
	ContactName    *string         `json:"contact_name"`
	ContactEmail   *string         `json:"contact_email"`
	Notes          *string         `json:"notes"`
	Tags           []string        `json:"tags"`
	Metadata       json.RawMessage `json:"metadata"`
}

type updateApplicationRequest struct {
	CompanyID      patchField[string]          `json:"company_id"`
	RoleTitle      patchField[string]          `json:"role_title"`
	EmploymentType patchField[string]          `json:"employment_type"`
	WorkMode       patchField[string]          `json:"work_mode"`
	Location       patchField[string]          `json:"location"`
	JobURL         patchField[string]          `json:"job_url"`
	Source         patchField[string]          `json:"source"`
	Status         patchField[string]          `json:"status"`
	Priority       patchField[string]          `json:"priority"`
	DeadlineAt     patchField[time.Time]       `json:"deadline_at"`
	AppliedAt      patchField[time.Time]       `json:"applied_at"`
	NextFollowUpAt patchField[time.Time]       `json:"next_follow_up_at"`
	ContactName    patchField[string]          `json:"contact_name"`
	ContactEmail   patchField[string]          `json:"contact_email"`
	Notes          patchField[string]          `json:"notes"`
	Tags           patchField[[]string]        `json:"tags"`
	Metadata       patchField[json.RawMessage] `json:"metadata"`
}

type applicationResponse struct {
	ID             string          `json:"id"`
	CompanyID      *string         `json:"company_id"`
	RoleTitle      string          `json:"role_title"`
	EmploymentType *string         `json:"employment_type"`
	WorkMode       *string         `json:"work_mode"`
	Location       *string         `json:"location"`
	JobURL         *string         `json:"job_url"`
	Source         *string         `json:"source"`
	Status         string          `json:"status"`
	Priority       string          `json:"priority"`
	DateSaved      *time.Time      `json:"date_saved"`
	DeadlineAt     *time.Time      `json:"deadline_at"`
	AppliedAt      *time.Time      `json:"applied_at"`
	NextFollowUpAt *time.Time      `json:"next_follow_up_at"`
	ContactName    *string         `json:"contact_name"`
	ContactEmail   *string         `json:"contact_email"`
	Notes          string          `json:"notes"`
	Tags           []string        `json:"tags"`
	Metadata       json.RawMessage `json:"metadata"`
	Version        int32           `json:"version"`
	CreatedAt      *time.Time      `json:"created_at"`
	UpdatedAt      *time.Time      `json:"updated_at"`
	ArchivedAt     *time.Time      `json:"archived_at"`
}

type applicationEventResponse struct {
	ID          string     `json:"id"`
	EventType   string     `json:"event_type"`
	FromStatus  *string    `json:"from_status"`
	ToStatus    *string    `json:"to_status"`
	Description *string    `json:"description"`
	OccurredAt  *time.Time `json:"occurred_at"`
	CreatedAt   *time.Time `json:"created_at"`
}

type applicationDetailResponse struct {
	applicationResponse
	Events []applicationEventResponse `json:"events"`
}

type createApplicationEventRequest struct {
	EventType   string     `json:"event_type"`
	Description *string    `json:"description"`
	OccurredAt  *time.Time `json:"occurred_at"`
}

func applicationEventDTO(value generateddb.ApplicationEvent) applicationEventResponse {
	return applicationEventResponse{
		ID:          uuidString(value.ID),
		EventType:   value.EventType,
		FromStatus:  value.FromStatus,
		ToStatus:    value.ToStatus,
		Description: value.Description,
		OccurredAt:  nullableTime(value.OccurredAt),
		CreatedAt:   nullableTime(value.CreatedAt),
	}
}

func applicationDTO(value generateddb.Application) applicationResponse {
	metadata := json.RawMessage(value.Metadata)
	if len(metadata) == 0 {
		metadata = json.RawMessage("{}")
	}

	tags := value.Tags
	if tags == nil {
		tags = []string{}
	}

	return applicationResponse{
		ID:             uuidString(value.ID),
		CompanyID:      nullableUUID(value.CompanyID),
		RoleTitle:      value.RoleTitle,
		EmploymentType: value.EmploymentType,
		WorkMode:       value.WorkMode,
		Location:       value.Location,
		JobURL:         value.JobUrl,
		Source:         value.Source,
		Status:         value.Status,
		Priority:       value.Priority,
		DateSaved:      nullableTime(value.DateSaved),
		DeadlineAt:     nullableTime(value.DeadlineAt),
		AppliedAt:      nullableTime(value.AppliedAt),
		NextFollowUpAt: nullableTime(value.NextFollowUpAt),
		ContactName:    value.ContactName,
		ContactEmail:   value.ContactEmail,
		Notes:          value.Notes,
		Tags:           tags,
		Metadata:       metadata,
		Version:        value.Version,
		CreatedAt:      nullableTime(value.CreatedAt),
		UpdatedAt:      nullableTime(value.UpdatedAt),
		ArchivedAt:     nullableTime(value.ArchivedAt),
	}
}

// -----------------------------------------------------------------------------
// Application handlers
// -----------------------------------------------------------------------------

func (h *Handler) CreateApplication(w http.ResponseWriter, r *http.Request) {
	var request createApplicationRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	companyID, err := parseOptionalUUID(request.CompanyID)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid company_id")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	var deadline, applied, followUp pgtype.Timestamptz
	if request.DeadlineAt != nil {
		deadline = pgtype.Timestamptz{Time: *request.DeadlineAt, Valid: true}
	}
	if request.AppliedAt != nil {
		applied = pgtype.Timestamptz{Time: *request.AppliedAt, Valid: true}
	}
	if request.NextFollowUpAt != nil {
		followUp = pgtype.Timestamptz{Time: *request.NextFollowUpAt, Valid: true}
	}

	result, err := h.applications.Create(r.Context(), userID, CreateApplicationInput{
		CompanyID:      companyID,
		RoleTitle:      request.RoleTitle,
		EmploymentType: request.EmploymentType,
		WorkMode:       request.WorkMode,
		Location:       request.Location,
		JobURL:         request.JobURL,
		Source:         request.Source,
		Status:         request.Status,
		Priority:       request.Priority,
		DeadlineAt:     deadline,
		AppliedAt:      applied,
		NextFollowUpAt: followUp,
		ContactName:    request.ContactName,
		ContactEmail:   request.ContactEmail,
		Notes:          request.Notes,
		Tags:           request.Tags,
		Metadata:       request.Metadata,
	})
	if err != nil {
		respondServiceError(w, r, err, "create application")
		return
	}

	writeSuccess(w, r, http.StatusCreated, applicationDTO(result))
}

func (h *Handler) ListApplications(w http.ResponseWriter, r *http.Request) {
	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	query := r.URL.Query()

	companyID, err := parseOptionalUUID(query.Get("company_id"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid company_id")
		return
	}

	limit, offset, err := parsePagination(r)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid pagination parameters")
		return
	}

	deadlineFrom, err := parseTime(query.Get("deadline_from"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid deadline_from")
		return
	}

	deadlineTo, err := parseTime(query.Get("deadline_to"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid deadline_to")
		return
	}

	input := ListApplicationsInput{
		Status:       stringPointer(query.Get("status")),
		Priority:     stringPointer(query.Get("priority")),
		CompanyID:    companyID,
		DeadlineFrom: deadlineFrom,
		DeadlineTo:   deadlineTo,
		SearchQuery:  stringPointer(query.Get("search")),
		PageLimit:    limit,
		PageOffset:   offset,
	}

	results, err := h.applications.List(r.Context(), userID, input)
	if err != nil {
		respondServiceError(w, r, err, "list applications")
		return
	}

	total, err := h.applications.Count(r.Context(), userID, input)
	if err != nil {
		respondServiceError(w, r, err, "list applications")
		return
	}

	response := make([]applicationResponse, 0, len(results))
	for _, item := range results {
		response = append(response, applicationDTO(item))
	}

	page, pageSize := pageMetadata(limit, offset)
	writeSuccessList(w, r, http.StatusOK, response, page, pageSize, total)
}

func (h *Handler) GetApplication(w http.ResponseWriter, r *http.Request) {
	h.getApplication(w, r)
}

func (h *Handler) getApplication(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "applicationID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid application ID")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	result, events, err := h.applications.GetDetail(r.Context(), id, userID)
	if err != nil {
		respondServiceError(w, r, err, "get application")
		return
	}

	eventResponses := make([]applicationEventResponse, 0, len(events))
	for _, event := range events {
		eventResponses = append(eventResponses, applicationEventDTO(event))
	}

	setETag(w, result.Version)
	writeSuccess(w, r, http.StatusOK, applicationDetailResponse{
		applicationResponse: applicationDTO(result),
		Events:              eventResponses,
	})
}

func (h *Handler) CreateApplicationEvent(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "applicationID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid application ID")
		return
	}

	var request createApplicationEventRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	var occurredAt pgtype.Timestamptz
	if request.OccurredAt != nil {
		occurredAt = pgtype.Timestamptz{Time: *request.OccurredAt, Valid: true}
	}

	result, err := h.applications.CreateEvent(
		r.Context(),
		id,
		userID,
		CreateApplicationEventInput{
			EventType:   request.EventType,
			Description: request.Description,
			OccurredAt:  occurredAt,
		},
	)
	if err != nil {
		respondServiceError(w, r, err, "create application event")
		return
	}

	writeSuccess(w, r, http.StatusCreated, applicationEventDTO(result))
}

func (h *Handler) UpdateApplication(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "applicationID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid application ID")
		return
	}

	expectedVersion, ok := requireIfMatch(w, r)
	if !ok {
		return
	}

	var request updateApplicationRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	companyID, err := convertUUIDPatch(request.CompanyID)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid company_id")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	result, err := h.applications.Update(r.Context(), id, userID, UpdateApplicationInput{
		CompanyID:      companyID,
		RoleTitle:      request.RoleTitle,
		EmploymentType: request.EmploymentType,
		WorkMode:       request.WorkMode,
		Location:       request.Location,
		JobURL:         request.JobURL,
		Source:         request.Source,
		Status:         request.Status,
		Priority:       request.Priority,
		DeadlineAt:     convertTimestampPatch(request.DeadlineAt),
		AppliedAt:      convertTimestampPatch(request.AppliedAt),
		NextFollowUpAt: convertTimestampPatch(request.NextFollowUpAt),
		ContactName:    request.ContactName,
		ContactEmail:   request.ContactEmail,
		Notes:          request.Notes,
		Tags:           request.Tags,
		Metadata:       request.Metadata,
		Version:        expectedVersion,
	})
	if err != nil {
		respondServiceError(w, r, err, "update application")
		return
	}

	setETag(w, result.Version)
	writeSuccess(w, r, http.StatusOK, applicationDTO(result))
}

func (h *Handler) ArchiveApplication(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "applicationID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid application ID")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	if err := h.applications.Archive(r.Context(), id, userID); err != nil {
		respondServiceError(w, r, err, "archive application")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// -----------------------------------------------------------------------------
// Task request and response structures
// -----------------------------------------------------------------------------

type createTaskRequest struct {
	ProjectID     string     `json:"project_id"`
	ApplicationID string     `json:"application_id"`
	Title         string     `json:"title"`
	Description   *string    `json:"description"`
	Status        *string    `json:"status"`
	Priority      *string    `json:"priority"`
	DueAt         *time.Time `json:"due_at"`
}

type updateTaskRequest struct {
	ProjectID     patchField[string]    `json:"project_id"`
	ApplicationID patchField[string]    `json:"application_id"`
	Title         patchField[string]    `json:"title"`
	Description   patchField[string]    `json:"description"`
	Status        patchField[string]    `json:"status"`
	Priority      patchField[string]    `json:"priority"`
	DueAt         patchField[time.Time] `json:"due_at"`
	StartedAt     patchField[time.Time] `json:"started_at"`
	CompletedAt   patchField[time.Time] `json:"completed_at"`
}

type taskResponse struct {
	ID            string     `json:"id"`
	ProjectID     *string    `json:"project_id"`
	ApplicationID *string    `json:"application_id"`
	Title         string     `json:"title"`
	Description   string     `json:"description"`
	Status        string     `json:"status"`
	Priority      string     `json:"priority"`
	DueAt         *time.Time `json:"due_at"`
	StartedAt     *time.Time `json:"started_at"`
	CompletedAt   *time.Time `json:"completed_at"`
	Version       int32      `json:"version"`
	CreatedAt     *time.Time `json:"created_at"`
	UpdatedAt     *time.Time `json:"updated_at"`
	ArchivedAt    *time.Time `json:"archived_at"`
}

func taskDTO(value generateddb.Task) taskResponse {
	return taskResponse{
		ID:            uuidString(value.ID),
		ProjectID:     nullableUUID(value.ProjectID),
		ApplicationID: nullableUUID(value.ApplicationID),
		Title:         value.Title,
		Description:   value.Description,
		Status:        value.Status,
		Priority:      value.Priority,
		DueAt:         nullableTime(value.DueAt),
		StartedAt:     nullableTime(value.StartedAt),
		CompletedAt:   nullableTime(value.CompletedAt),
		Version:       value.Version,
		CreatedAt:     nullableTime(value.CreatedAt),
		UpdatedAt:     nullableTime(value.UpdatedAt),
		ArchivedAt:    nullableTime(value.ArchivedAt),
	}
}

// -----------------------------------------------------------------------------
// Task handlers
// -----------------------------------------------------------------------------

func (h *Handler) CreateTask(w http.ResponseWriter, r *http.Request) {
	var request createTaskRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	projectID, err := parseOptionalUUID(request.ProjectID)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid project_id")
		return
	}

	applicationID, err := parseOptionalUUID(request.ApplicationID)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid application_id")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	var dueAt pgtype.Timestamptz
	if request.DueAt != nil {
		dueAt = pgtype.Timestamptz{Time: *request.DueAt, Valid: true}
	}

	result, err := h.tasks.Create(r.Context(), userID, CreateTaskInput{
		ProjectID:     projectID,
		ApplicationID: applicationID,
		Title:         request.Title,
		Description:   request.Description,
		Status:        request.Status,
		Priority:      request.Priority,
		DueAt:         dueAt,
	})
	if err != nil {
		respondServiceError(w, r, err, "create task")
		return
	}

	writeSuccess(w, r, http.StatusCreated, taskDTO(result))
}

func (h *Handler) ListTasks(w http.ResponseWriter, r *http.Request) {
	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	query := r.URL.Query()

	projectID, err := parseOptionalUUID(query.Get("project_id"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid project_id")
		return
	}

	applicationID, err := parseOptionalUUID(query.Get("application_id"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid application_id")
		return
	}

	limit, offset, err := parsePagination(r)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid pagination parameters")
		return
	}

	dueFrom, err := parseTime(query.Get("due_from"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid due_from")
		return
	}

	dueTo, err := parseTime(query.Get("due_to"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid due_to")
		return
	}

	input := ListTasksInput{
		Status:        stringPointer(query.Get("status")),
		Priority:      stringPointer(query.Get("priority")),
		ProjectID:     projectID,
		ApplicationID: applicationID,
		DueFrom:       dueFrom,
		DueTo:         dueTo,
		PageLimit:     limit,
		PageOffset:    offset,
	}

	results, err := h.tasks.List(r.Context(), userID, input)
	if err != nil {
		respondServiceError(w, r, err, "list tasks")
		return
	}

	total, err := h.tasks.Count(r.Context(), userID, input)
	if err != nil {
		respondServiceError(w, r, err, "list tasks")
		return
	}

	response := make([]taskResponse, 0, len(results))
	for _, item := range results {
		response = append(response, taskDTO(item))
	}

	page, pageSize := pageMetadata(limit, offset)
	writeSuccessList(w, r, http.StatusOK, response, page, pageSize, total)
}

func (h *Handler) GetTask(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "taskID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid task ID")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	result, err := h.tasks.Get(r.Context(), id, userID)
	if err != nil {
		respondServiceError(w, r, err, "get task")
		return
	}

	setETag(w, result.Version)
	writeSuccess(w, r, http.StatusOK, taskDTO(result))
}

func (h *Handler) UpdateTask(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "taskID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid task ID")
		return
	}

	expectedVersion, ok := requireIfMatch(w, r)
	if !ok {
		return
	}

	var request updateTaskRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	projectID, err := convertUUIDPatch(request.ProjectID)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid project_id")
		return
	}

	applicationID, err := convertUUIDPatch(request.ApplicationID)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid application_id")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	result, err := h.tasks.Update(r.Context(), id, userID, UpdateTaskInput{
		ProjectID:     projectID,
		ApplicationID: applicationID,
		Title:         request.Title,
		Description:   request.Description,
		Status:        request.Status,
		Priority:      request.Priority,
		DueAt:         convertTimestampPatch(request.DueAt),
		StartedAt:     convertTimestampPatch(request.StartedAt),
		CompletedAt:   convertTimestampPatch(request.CompletedAt),
		Version:       expectedVersion,
	})
	if err != nil {
		respondServiceError(w, r, err, "update task")
		return
	}

	setETag(w, result.Version)
	writeSuccess(w, r, http.StatusOK, taskDTO(result))
}

func (h *Handler) ArchiveTask(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "taskID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid task ID")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	if err := h.tasks.Archive(r.Context(), id, userID); err != nil {
		respondServiceError(w, r, err, "archive task")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// -----------------------------------------------------------------------------
// Activity request and response structures
// -----------------------------------------------------------------------------

type createActivityRequest struct {
	ApplicationID   string     `json:"application_id"`
	CompanyID       string     `json:"company_id"`
	ProjectID       string     `json:"project_id"`
	TaskID          string     `json:"task_id"`
	Title           string     `json:"title"`
	Description     *string    `json:"description"`
	ActivityType    *string    `json:"activity_type"`
	DurationMinutes *int32     `json:"duration_minutes"`
	Source          *string    `json:"source"`
	OccurredAt      *time.Time `json:"occurred_at"`
	Tags            []string   `json:"tags"`
}

type activityResponse struct {
	ID              string     `json:"id"`
	ApplicationID   *string    `json:"application_id"`
	CompanyID       *string    `json:"company_id"`
	ProjectID       *string    `json:"project_id"`
	TaskID          *string    `json:"task_id"`
	Title           string     `json:"title"`
	Description     *string    `json:"description"`
	ActivityType    string     `json:"activity_type"`
	DurationMinutes *int32     `json:"duration_minutes"`
	Source          string     `json:"source"`
	OccurredAt      *time.Time `json:"occurred_at"`
	CreatedAt       *time.Time `json:"created_at"`
	Tags            []string   `json:"tags"`
}

func activityDTO(value generateddb.Activity) activityResponse {
	tags := value.Tags
	if tags == nil {
		tags = []string{}
	}

	return activityResponse{
		ID:              uuidString(value.ID),
		ApplicationID:   nullableUUID(value.ApplicationID),
		CompanyID:       nullableUUID(value.CompanyID),
		ProjectID:       nullableUUID(value.ProjectID),
		TaskID:          nullableUUID(value.TaskID),
		Title:           value.Title,
		Description:     value.Description,
		ActivityType:    value.ActivityType,
		DurationMinutes: value.DurationMinutes,
		Source:          value.Source,
		OccurredAt:      nullableTime(value.OccurredAt),
		CreatedAt:       nullableTime(value.CreatedAt),
		Tags:            tags,
	}
}

// -----------------------------------------------------------------------------
// Activity handlers
// -----------------------------------------------------------------------------

func (h *Handler) CreateActivity(w http.ResponseWriter, r *http.Request) {
	var request createActivityRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	applicationID, err := parseOptionalUUID(request.ApplicationID)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid application_id")
		return
	}

	companyID, err := parseOptionalUUID(request.CompanyID)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid company_id")
		return
	}

	projectID, err := parseOptionalUUID(request.ProjectID)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid project_id")
		return
	}

	taskID, err := parseOptionalUUID(request.TaskID)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid task_id")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	var occurredAt pgtype.Timestamptz
	if request.OccurredAt != nil {
		occurredAt = pgtype.Timestamptz{Time: *request.OccurredAt, Valid: true}
	}

	result, err := h.activities.Create(r.Context(), userID, CreateActivityInput{
		ApplicationID:   applicationID,
		CompanyID:       companyID,
		ProjectID:       projectID,
		TaskID:          taskID,
		Title:           request.Title,
		Description:     request.Description,
		ActivityType:    request.ActivityType,
		DurationMinutes: request.DurationMinutes,
		Source:          request.Source,
		OccurredAt:      occurredAt,
		Tags:            request.Tags,
	})
	if err != nil {
		respondServiceError(w, r, err, "create activity")
		return
	}

	writeSuccess(w, r, http.StatusCreated, activityDTO(result))
}

func (h *Handler) ListActivities(w http.ResponseWriter, r *http.Request) {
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

	occurredFrom, err := parseTime(query.Get("occurred_from"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid occurred_from")
		return
	}

	occurredTo, err := parseTime(query.Get("occurred_to"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid occurred_to")
		return
	}

	input := ListActivitiesInput{
		ActivityType:  stringPointer(query.Get("activity_type")),
		Source:        stringPointer(query.Get("source")),
		ApplicationID: applicationID,
		TaskID:        taskID,
		OccurredFrom:  occurredFrom,
		OccurredTo:    occurredTo,
		PageLimit:     limit,
		PageOffset:    offset,
	}

	results, err := h.activities.List(r.Context(), userID, input)
	if err != nil {
		respondServiceError(w, r, err, "list activities")
		return
	}

	total, err := h.activities.Count(r.Context(), userID, input)
	if err != nil {
		respondServiceError(w, r, err, "list activities")
		return
	}

	response := make([]activityResponse, 0, len(results))
	for _, item := range results {
		response = append(response, activityDTO(item))
	}

	page, pageSize := pageMetadata(limit, offset)
	writeSuccessList(w, r, http.StatusOK, response, page, pageSize, total)
}

func (h *Handler) GetActivity(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "activityID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid activity ID")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	result, err := h.activities.Get(r.Context(), id, userID)
	if err != nil {
		respondServiceError(w, r, err, "get activity")
		return
	}

	writeSuccess(w, r, http.StatusOK, activityDTO(result))
}

func stringPointer(value string) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}

	return &value
}

// GetDashboard returns the authenticated user's dashboard read model.
func (h *Handler) GetDashboard(w http.ResponseWriter, r *http.Request) {
	if h.readModels == nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "dashboard service unavailable")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	result, err := h.readModels.Dashboard(r.Context(), userID)
	if err != nil {
		respondServiceError(w, r, err, "get dashboard")
		return
	}

	writeSuccess(w, r, http.StatusOK, result)
}

// ListAgenda returns the authenticated user's combined agenda.
func (h *Handler) ListAgenda(w http.ResponseWriter, r *http.Request) {
	if h.readModels == nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "agenda service unavailable")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	query := r.URL.Query()

	from, err := parseTime(query.Get("from"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid from; expected RFC3339 timestamp")
		return
	}

	to, err := parseTime(query.Get("to"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid to; expected RFC3339 timestamp")
		return
	}

	limit, offset, err := parsePagination(r)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid pagination parameters")
		return
	}

	result, err := h.readModels.ListAgenda(
		r.Context(),
		userID,
		ListAgendaInput{
			From:       from,
			To:         to,
			PageLimit:  limit,
			PageOffset: offset,
		},
	)
	if err != nil {
		respondServiceError(w, r, err, "list agenda")
		return
	}

	page, pageSize := pageMetadata(limit, offset)

	writeSuccessList(
		w,
		r,
		http.StatusOK,
		result.Items,
		page,
		pageSize,
		result.Total,
	)
}

// -----------------------------------------------------------------------------
// Insights handlers
// -----------------------------------------------------------------------------

func (h *Handler) GetFunnel(w http.ResponseWriter, r *http.Request) {
	if h.insights == nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "insights service unavailable")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	result, err := h.insights.GetFunnel(r.Context(), userID)
	if err != nil {
		respondServiceError(w, r, err, "get funnel")
		return
	}

	writeSuccess(w, r, http.StatusOK, result)
}

func (h *Handler) GetHeatmap(w http.ResponseWriter, r *http.Request) {
	if h.insights == nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "insights service unavailable")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	query := r.URL.Query()

	from, err := parseTime(query.Get("from"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid from; expected RFC3339 timestamp")
		return
	}

	to, err := parseTime(query.Get("to"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid to; expected RFC3339 timestamp")
		return
	}

	result, err := h.insights.GetHeatmap(r.Context(), userID, from.Time, to.Time)
	if err != nil {
		respondServiceError(w, r, err, "get heatmap")
		return
	}

	writeSuccess(w, r, http.StatusOK, result)
}

func (h *Handler) GetTimeInStage(w http.ResponseWriter, r *http.Request) {
	if h.insights == nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "insights service unavailable")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	result, err := h.insights.GetTimeInStage(r.Context(), userID)
	if err != nil {
		respondServiceError(w, r, err, "get time in stage")
		return
	}

	writeSuccess(w, r, http.StatusOK, result)
}

func (h *Handler) GetStreaks(w http.ResponseWriter, r *http.Request) {
	if h.insights == nil {
		writeAPIError(w, r, http.StatusServiceUnavailable, "insights service unavailable")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	result, err := h.insights.GetStreaks(r.Context(), userID)
	if err != nil {
		respondServiceError(w, r, err, "get streaks")
		return
	}

	writeSuccess(w, r, http.StatusOK, result)
}
