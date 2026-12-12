package tracker

import (
	"net/http"
	"time"

	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/go-chi/chi/v5"
)

type CompanyHandler struct {
	companies *CompanyService
}

func NewCompanyHandler(companies *CompanyService) *CompanyHandler {
	return &CompanyHandler{companies: companies}
}

type createCompanyRequest struct {
	Name        string   `json:"name"`
	WebsiteURL  *string  `json:"website_url"`
	CareersURL  *string  `json:"careers_url"`
	LinkedInURL *string  `json:"linkedin_url"`
	Industry    *string  `json:"industry"`
	Location    *string  `json:"location"`
	Notes       *string  `json:"notes"`
	Tags        []string `json:"tags"`
	WatchStatus *string  `json:"watch_status"`
}

type updateCompanyRequest struct {
	Name        patchField[string]   `json:"name"`
	WebsiteURL  patchField[string]   `json:"website_url"`
	CareersURL  patchField[string]   `json:"careers_url"`
	LinkedInURL patchField[string]   `json:"linkedin_url"`
	Industry    patchField[string]   `json:"industry"`
	Location    patchField[string]   `json:"location"`
	Notes       patchField[string]   `json:"notes"`
	Tags        patchField[[]string] `json:"tags"`
	WatchStatus patchField[string]   `json:"watch_status"`
}

type companyResponse struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	WebsiteURL  *string    `json:"website_url"`
	CareersURL  *string    `json:"careers_url"`
	LinkedInURL *string    `json:"linkedin_url"`
	Industry    *string    `json:"industry"`
	Location    *string    `json:"location"`
	Notes       string     `json:"notes"`
	Tags        []string   `json:"tags"`
	WatchStatus string     `json:"watch_status"`
	Version     int32      `json:"version"`
	CreatedAt   *time.Time `json:"created_at"`
	UpdatedAt   *time.Time `json:"updated_at"`
	ArchivedAt  *time.Time `json:"archived_at"`
}

func companyDTO(value generateddb.Company) companyResponse {
	tags := value.Tags
	if tags == nil {
		tags = []string{}
	}

	return companyResponse{
		ID:          uuidString(value.ID),
		Name:        value.Name,
		WebsiteURL:  value.WebsiteUrl,
		CareersURL:  value.CareersUrl,
		LinkedInURL: value.LinkedinUrl,
		Industry:    value.Industry,
		Location:    value.Location,
		Notes:       value.Notes,
		Tags:        tags,
		WatchStatus: value.WatchStatus,
		Version:     value.Version,
		CreatedAt:   nullableTime(value.CreatedAt),
		UpdatedAt:   nullableTime(value.UpdatedAt),
		ArchivedAt:  nullableTime(value.ArchivedAt),
	}
}

func (h *CompanyHandler) CreateCompany(w http.ResponseWriter, r *http.Request) {
	var request createCompanyRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	result, err := h.companies.Create(r.Context(), userID, CreateCompanyInput{
		Name:        request.Name,
		WebsiteURL:  request.WebsiteURL,
		CareersURL:  request.CareersURL,
		LinkedInURL: request.LinkedInURL,
		Industry:    request.Industry,
		Location:    request.Location,
		Notes:       request.Notes,
		Tags:        request.Tags,
		WatchStatus: request.WatchStatus,
	})
	if err != nil {
		respondServiceError(w, r, err, "create company")
		return
	}

	writeSuccess(w, r, http.StatusCreated, companyDTO(result))
}

func (h *CompanyHandler) ListCompanies(w http.ResponseWriter, r *http.Request) {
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
	input := ListCompaniesInput{
		WatchStatus: stringPointer(query.Get("watch_status")),
		Tag:         stringPointer(query.Get("tag")),
		SearchQuery: stringPointer(query.Get("search")),
		PageLimit:   limit,
		PageOffset:  offset,
	}

	results, err := h.companies.List(r.Context(), userID, input)
	if err != nil {
		respondServiceError(w, r, err, "list companies")
		return
	}

	total, err := h.companies.Count(r.Context(), userID, input)
	if err != nil {
		respondServiceError(w, r, err, "list companies")
		return
	}

	response := make([]companyResponse, 0, len(results))
	for _, item := range results {
		response = append(response, companyDTO(item))
	}

	page, pageSize := pageMetadata(limit, offset)
	writeSuccessList(w, r, http.StatusOK, response, page, pageSize, total)
}

func (h *CompanyHandler) GetCompany(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "companyID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid company ID")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	result, err := h.companies.Get(r.Context(), id, userID)
	if err != nil {
		respondServiceError(w, r, err, "get company")
		return
	}

	setETag(w, result.Version)
	writeSuccess(w, r, http.StatusOK, companyDTO(result))
}

func (h *CompanyHandler) UpdateCompany(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "companyID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid company ID")
		return
	}

	expectedVersion, ok := requireIfMatch(w, r)
	if !ok {
		return
	}

	var request updateCompanyRequest
	if !decodeJSON(w, r, &request) {
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	result, err := h.companies.Update(r.Context(), id, userID, UpdateCompanyInput{
		Name:        request.Name,
		WebsiteURL:  request.WebsiteURL,
		CareersURL:  request.CareersURL,
		LinkedInURL: request.LinkedInURL,
		Industry:    request.Industry,
		Location:    request.Location,
		Notes:       request.Notes,
		Tags:        request.Tags,
		WatchStatus: request.WatchStatus,
		Version:     expectedVersion,
	})
	if err != nil {
		respondServiceError(w, r, err, "update company")
		return
	}

	setETag(w, result.Version)
	writeSuccess(w, r, http.StatusOK, companyDTO(result))
}

func (h *CompanyHandler) ArchiveCompany(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "companyID"))
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "invalid company ID")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		writeAPIError(w, r, http.StatusInternalServerError, "authentication context missing")
		return
	}

	if err := h.companies.Archive(r.Context(), id, userID); err != nil {
		respondServiceError(w, r, err, "archive company")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
