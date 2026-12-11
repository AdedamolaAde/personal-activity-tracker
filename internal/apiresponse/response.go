// Package apiresponse writes the API's success and error envelopes.
package apiresponse

import (
	"encoding/json"
	"net/http"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/requestmeta"
)

// Stable machine-readable error codes.
const (
	CodeInvalidRequest       = "INVALID_REQUEST"
	CodeValidationFailed     = "VALIDATION_FAILED"
	CodeUnauthorized         = "UNAUTHORIZED"
	CodeForbidden            = "FORBIDDEN"
	CodeNotFound             = "NOT_FOUND"
	CodeConflict             = "CONFLICT"
	CodeVersionConflict      = "VERSION_CONFLICT"
	CodeRateLimited          = "RATE_LIMITED"
	CodeMethodNotAllowed     = "METHOD_NOT_ALLOWED"
	CodePreconditionRequired = "PRECONDITION_REQUIRED"
	CodeInternalError        = "INTERNAL_ERROR"
)

type meta struct {
	RequestID string `json:"request_id"`
}

type listMeta struct {
	RequestID string `json:"request_id"`
	Page      int32  `json:"page"`
	PageSize  int32  `json:"page_size"`
	Total     int64  `json:"total"`
}

type envelope struct {
	Data any  `json:"data"`
	Meta meta `json:"meta"`
}

type listEnvelope struct {
	Data any      `json:"data"`
	Meta listMeta `json:"meta"`
}

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
	RequestID string            `json:"request_id"`
}

// Write sends a success envelope with the request id.
func Write(w http.ResponseWriter, r *http.Request, status int, data any) {
	writeJSON(w, status, envelope{
		Data: data,
		Meta: meta{RequestID: requestID(r)},
	})
}

// WriteList sends a success envelope with pagination metadata.
func WriteList(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	data any,
	page, pageSize int32,
	total int64,
) {
	writeJSON(w, status, listEnvelope{
		Data: data,
		Meta: listMeta{
			RequestID: requestID(r),
			Page:      page,
			PageSize:  pageSize,
			Total:     total,
		},
	})
}

// WriteError sends the standard error envelope.
func WriteError(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	code, message string,
) {
	WriteErrorFields(w, r, status, code, message, nil)
}

// WriteErrorFields sends the standard error envelope with field details.
func WriteErrorFields(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	code, message string,
	fields map[string]string,
) {
	writeJSON(w, status, errorEnvelope{
		Error: errorBody{
			Code:      code,
			Message:   message,
			Fields:    fields,
			RequestID: requestID(r),
		},
	})
}

// CodeForStatus maps an HTTP status to the default error code.
func CodeForStatus(status int) string {
	switch status {
	case http.StatusBadRequest:
		return CodeInvalidRequest
	case http.StatusUnauthorized:
		return CodeUnauthorized
	case http.StatusForbidden:
		return CodeForbidden
	case http.StatusNotFound:
		return CodeNotFound
	case http.StatusMethodNotAllowed:
		return CodeMethodNotAllowed
	case http.StatusConflict:
		return CodeConflict
	case http.StatusPreconditionFailed:
		return CodeVersionConflict
	case http.StatusPreconditionRequired:
		return CodePreconditionRequired
	case http.StatusTooManyRequests:
		return CodeRateLimited
	default:
		return CodeInternalError
	}
}

// ValidationCode returns the code used for invalid business input.
func ValidationCode() string {
	return CodeValidationFailed
}

func requestID(r *http.Request) string {
	if info := requestmeta.FromContext(r.Context()); info != nil {
		return info.RequestID
	}

	return ""
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
