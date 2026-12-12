package tracker

import (
	"net/http"
	"strings"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type ProjectHandler struct {
	projects *ProjectService
}

func NewProjectHandler(projects *ProjectService) *ProjectHandler {
	return &ProjectHandler{projects: projects}
}

type createProjectRequest struct {
	Name          string   `json:"name"`
	Description   *string  `json:"description"`
	Status        *string  `json:"status"`
	RepositoryURL *string  `json:"repository_url"`
	LiveURL       *string  `json:"live_url"`
	StartedAt     string   `json:"started_at"`
	TargetDate    string   `json:"target_date"`
	CompletedAt   string   `json:"completed_at"`
	Tags          []string `json:"tags"`
}

type updateProjectRequest struct {
	Name          patchField[string]    `json:"name"`
	Description   patchField[string]    `json:"description"`
	Status        patchField[string]    `json:"status"`
	RepositoryURL patchField[string]    `json:"repository_url"`
	LiveURL       patchField[string]    `json:"live_url"`
	StartedAt     patchField[string]    `json:"started_at"`
	TargetDate    patchField[string]    `json:"target_date"`
	CompletedAt   patchField[time.Time] `json:"completed_at"`
	Tags          patchField[[]string]  `json:"tags"`
}

type projectResponse struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Description   *string    `json:"description"`
	Status        string     `json:"status"`
	RepositoryURL *string    `json:"repository_url"`
	LiveURL       *string    `json:"live_url"`
	StartedAt     *string    `json:"started_at"`
	TargetDate    *string    `json:"target_date"`
	CompletedAt   *time.Time `json:"completed_at"`
	Tags          []string   `json:"tags"`
	Version       int32      `json:"version"`
	CreatedAt     *time.Time `json:"created_at"`
	UpdatedAt     *time.Time `json:"updated_at"`
	ArchivedAt    *time.Time `json:"archived_at"`
}

func projectDTO(value generateddb.Project) projectResponse {
	tags := value.Tags
	if tags == nil {
		tags = []string{}
	}

	return projectResponse{
		ID:            uuidString(value.ID),
		Name:          value.Name,
		Description:   value.Description,
		Status:        value.Status,
		RepositoryURL: value.RepositoryUrl,
		LiveURL:       value.LiveUrl,
		StartedAt:     nullableDate(value.StartedAt),
		TargetDate:    nullableDate(value.TargetDate),
		CompletedAt:   nullableTime(value.CompletedAt),
		Tags:          tags,
		Version:       value.Version,
		CreatedAt:     nullableTime(value.CreatedAt),
		UpdatedAt:     nullableTime(value.UpdatedAt),
		ArchivedAt:    nullableTime(value.ArchivedAt),
	}
}

func nullableDate(value pgtype.Date) *string {
	if !value.Valid {
		return nil
	}

	result := value.Time.Format(time.DateOnly)
	return &result
}

func parseDate(value string) (pgtype.Date, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return pgtype.Date{}, nil
	}

	parsed, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return pgtype.Date{}, err
	}

	return pgtype.Date{
		Time:  parsed,
		Valid: true,
	}, nil
}

func parseProjectDates(
	startedAt string,
	targetDate string,
	completedAt string,
) (pgtype.Date, pgtype.Date, pgtype.Timestamptz, error) {
	started, err := parseDate(startedAt)
	if err != nil {
		return pgtype.Date{}, pgtype.Date{}, pgtype.Timestamptz{}, err
	}

	target, err := parseDate(targetDate)
	if err != nil {
		return pgtype.Date{}, pgtype.Date{}, pgtype.Timestamptz{}, err
	}

	completed, err := parseTime(completedAt)
	if err != nil {
		return pgtype.Date{}, pgtype.Date{}, pgtype.Timestamptz{}, err
	}

	return started, target, completed, nil
}

func projectQueryString(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}

	return &value
}

func (h *ProjectHandler) CreateProject(w http.ResponseWriter, r *http.Request) {
	var request createProjectRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	startedAt, targetDate, completedAt, err := parseProjectDates(
		request.StartedAt,
		request.TargetDate,
		request.CompletedAt,
	)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid project date")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	result, err := h.projects.Create(r.Context(), userID, CreateProjectInput{
		Name:          request.Name,
		Description:   request.Description,
		Status:        request.Status,
		RepositoryURL: request.RepositoryURL,
		LiveURL:       request.LiveURL,
		StartedAt:     startedAt,
		TargetDate:    targetDate,
		CompletedAt:   completedAt,
		Tags:          request.Tags,
	})
	if err != nil {
		respondServiceError(w, r, err, "create project")
		return
	}

	writeSuccess(w, r, http.StatusCreated, projectDTO(result))
}

func (h *ProjectHandler) ListProjects(w http.ResponseWriter, r *http.Request) {
	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	limit, offset, err := parsePagination(r)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid pagination parameters")
		return
	}

	query := r.URL.Query()
	input := ListProjectsInput{
		Status:      projectQueryString(query.Get("status")),
		SearchQuery: projectQueryString(query.Get("search")),
		PageLimit:   limit,
		PageOffset:  offset,
	}

	results, err := h.projects.List(r.Context(), userID, input)
	if err != nil {
		respondServiceError(w, r, err, "list projects")
		return
	}

	total, err := h.projects.Count(r.Context(), userID, input)
	if err != nil {
		respondServiceError(w, r, err, "list projects")
		return
	}

	response := make([]projectResponse, 0, len(results))
	for _, item := range results {
		response = append(response, projectDTO(item))
	}

	page, pageSize := pageMetadata(limit, offset)
	writeSuccessList(w, r, http.StatusOK, response, page, pageSize, total)
}

func (h *ProjectHandler) GetProject(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "projectID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid project ID")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	result, err := h.projects.Get(r.Context(), id, userID)
	if err != nil {
		respondServiceError(w, r, err, "get project")
		return
	}

	setETag(w, result.Version)
	writeSuccess(w, r, http.StatusOK, projectDTO(result))
}

func (h *ProjectHandler) UpdateProject(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "projectID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid project ID")
		return
	}

	expectedVersion, ok := requireIfMatch(w, r)
	if !ok {
		return
	}

	var request updateProjectRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	startedAt, err := convertDatePatch(request.StartedAt)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid project date")
		return
	}

	targetDate, err := convertDatePatch(request.TargetDate)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid project date")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	result, err := h.projects.Update(r.Context(), id, userID, UpdateProjectInput{
		Name:          request.Name,
		Description:   request.Description,
		Status:        request.Status,
		RepositoryURL: request.RepositoryURL,
		LiveURL:       request.LiveURL,
		StartedAt:     startedAt,
		TargetDate:    targetDate,
		CompletedAt:   convertTimestampPatch(request.CompletedAt),
		Tags:          request.Tags,
		Version:       expectedVersion,
	})
	if err != nil {
		respondServiceError(w, r, err, "update project")
		return
	}

	setETag(w, result.Version)
	writeSuccess(w, r, http.StatusOK, projectDTO(result))

}

func (h *ProjectHandler) ArchiveProject(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "projectID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid project ID")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	if err := h.projects.Archive(r.Context(), id, userID); err != nil {
		respondServiceError(w, r, err, "archive project")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
