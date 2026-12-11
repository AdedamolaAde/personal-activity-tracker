package apiresponse

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/requestmeta"
)

func requestWithID(requestID string) *http.Request {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	info := &requestmeta.Info{RequestID: requestID}
	return request.WithContext(requestmeta.NewContext(context.Background(), info))
}

func TestWriteSuccessEnvelope(t *testing.T) {
	recorder := httptest.NewRecorder()

	Write(recorder, requestWithID("req-123"), http.StatusCreated, map[string]string{
		"id": "abc",
	})

	if recorder.Code != http.StatusCreated {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}
	if contentType := recorder.Header().Get("Content-Type"); contentType != "application/json" {
		t.Fatalf("unexpected content type: %q", contentType)
	}

	var body struct {
		Data map[string]string `json:"data"`
		Meta struct {
			RequestID string `json:"request_id"`
		} `json:"meta"`
	}
	if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if body.Data["id"] != "abc" {
		t.Fatalf("unexpected data: %+v", body.Data)
	}
	if body.Meta.RequestID != "req-123" {
		t.Fatalf("unexpected request id: %q", body.Meta.RequestID)
	}
}

func TestWriteListEnvelopeIncludesPagination(t *testing.T) {
	recorder := httptest.NewRecorder()

	WriteList(
		recorder,
		requestWithID("req-list"),
		http.StatusOK,
		[]string{"one", "two"},
		3,
		20,
		42,
	)

	var body struct {
		Data []string `json:"data"`
		Meta struct {
			RequestID string `json:"request_id"`
			Page      int32  `json:"page"`
			PageSize  int32  `json:"page_size"`
			Total     int64  `json:"total"`
		} `json:"meta"`
	}
	if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if len(body.Data) != 2 {
		t.Fatalf("unexpected data: %+v", body.Data)
	}
	if body.Meta.RequestID != "req-list" {
		t.Fatalf("unexpected request id: %q", body.Meta.RequestID)
	}
	if body.Meta.Page != 3 || body.Meta.PageSize != 20 || body.Meta.Total != 42 {
		t.Fatalf("unexpected pagination meta: %+v", body.Meta)
	}
}

func TestWriteErrorEnvelope(t *testing.T) {
	recorder := httptest.NewRecorder()

	WriteErrorFields(
		recorder,
		requestWithID("req-error"),
		http.StatusBadRequest,
		CodeValidationFailed,
		"invalid request body",
		map[string]string{"body": "must be a JSON object"},
	)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}

	var body struct {
		Error struct {
			Code      string            `json:"code"`
			Message   string            `json:"message"`
			Fields    map[string]string `json:"fields"`
			RequestID string            `json:"request_id"`
		} `json:"error"`
	}
	if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if body.Error.Code != CodeValidationFailed {
		t.Fatalf("unexpected error code: %q", body.Error.Code)
	}
	if body.Error.Message != "invalid request body" {
		t.Fatalf("unexpected error message: %q", body.Error.Message)
	}
	if body.Error.Fields["body"] != "must be a JSON object" {
		t.Fatalf("unexpected error fields: %+v", body.Error.Fields)
	}
	if body.Error.RequestID != "req-error" {
		t.Fatalf("unexpected request id: %q", body.Error.RequestID)
	}
}

func TestWriteErrorOmitsEmptyFields(t *testing.T) {
	recorder := httptest.NewRecorder()

	WriteError(
		recorder,
		requestWithID("req-404"),
		http.StatusNotFound,
		CodeNotFound,
		"record not found",
	)

	var body map[string]map[string]any
	if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if _, ok := body["error"]["fields"]; ok {
		t.Fatal("expected fields to be omitted when empty")
	}
}

func TestCodeForStatus(t *testing.T) {
	cases := map[int]string{
		http.StatusBadRequest:           CodeInvalidRequest,
		http.StatusUnauthorized:         CodeUnauthorized,
		http.StatusForbidden:            CodeForbidden,
		http.StatusNotFound:             CodeNotFound,
		http.StatusMethodNotAllowed:     CodeMethodNotAllowed,
		http.StatusConflict:             CodeConflict,
		http.StatusPreconditionFailed:   CodeVersionConflict,
		http.StatusTooManyRequests:      CodeRateLimited,
		http.StatusInternalServerError:  CodeInternalError,
		http.StatusPreconditionRequired: CodePreconditionRequired,
	}

	for status, expected := range cases {
		if actual := CodeForStatus(status); actual != expected {
			t.Errorf("status %d: got %q, want %q", status, actual, expected)
		}
	}
}
