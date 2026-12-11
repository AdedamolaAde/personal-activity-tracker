package observability

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/apiresponse"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/requestmeta"
)

func TestRequestIDGeneratesAndReturnsHeader(t *testing.T) {
	var observed string

	handler := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := requestmeta.FromContext(r.Context())
		if info == nil {
			t.Fatal("expected request metadata in context")
		}
		observed = info.RequestID
	}))

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	header := response.Header().Get(requestIDHeader)
	if header == "" {
		t.Fatal("expected X-Request-ID response header")
	}
	if observed != header {
		t.Fatalf("context id %q does not match header %q", observed, header)
	}
	if len(header) != 24 {
		t.Fatalf("expected a 24-character generated id, got %q", header)
	}
}

func TestRequestIDAcceptsSafeClientValue(t *testing.T) {
	handler := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := requestmeta.FromContext(r.Context())
		if info == nil || info.RequestID != "client-supplied_1.2" {
			t.Fatalf("expected client request id, got %+v", info)
		}
	}))

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set(requestIDHeader, "client-supplied_1.2")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if got := response.Header().Get(requestIDHeader); got != "client-supplied_1.2" {
		t.Fatalf("expected echoed request id, got %q", got)
	}
}

func TestRequestIDRejectsUnsafeClientValue(t *testing.T) {
	for _, value := range []string{
		"",
		"contains a space",
		"newline\ninjection",
		strings.Repeat("a", maxIncomingRequestIDSize+1),
	} {
		t.Run(value, func(t *testing.T) {
			sanitized := sanitizeRequestID(value)
			if sanitized != "" {
				t.Fatalf("expected %q to be rejected, got %q", value, sanitized)
			}
		})
	}

	handler := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set(requestIDHeader, "bad value")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if got := response.Header().Get(requestIDHeader); got == "bad value" || got == "" {
		t.Fatalf("expected a generated id instead of %q", got)
	}
}

func TestRequestLoggerIncludesRequestAndUserIDs(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))

	handler := RequestID(RequestLogger(logger)(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			requestmeta.SetUserID(r.Context(), "user-123")
			w.WriteHeader(http.StatusCreated)
		},
	)))

	request := httptest.NewRequest(http.MethodPost, "/api/v1/applications", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	var entry map[string]any
	if err := json.Unmarshal(output.Bytes(), &entry); err != nil {
		t.Fatalf("decode log entry: %v", err)
	}

	if entry["request_id"] == "" || entry["request_id"] == nil {
		t.Fatalf("expected request_id in log entry: %v", entry)
	}
	if entry["user_id"] != "user-123" {
		t.Fatalf("expected user_id in log entry: %v", entry)
	}
	if entry["status"] != float64(http.StatusCreated) {
		t.Fatalf("expected status in log entry: %v", entry)
	}
	if _, ok := entry["duration_ms"]; !ok {
		t.Fatalf("expected duration_ms in log entry: %v", entry)
	}
}

func TestRecovererReturnsJSONAndKeepsServing(t *testing.T) {
	handler := RequestID(Recoverer(slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			panic("boom")
		}),
	))

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", response.Code)
	}
	if contentType := response.Header().Get("Content-Type"); contentType != "application/json" {
		t.Fatalf("expected JSON content type, got %q", contentType)
	}
	body := strings.TrimSpace(response.Body.String())
	if !strings.Contains(body, `"code":"INTERNAL_ERROR"`) ||
		!strings.Contains(body, `"message":"internal server error"`) ||
		!strings.Contains(body, `"request_id":"`) {
		t.Fatalf("unexpected body %q", body)
	}
}

func TestRequestIDMatchesResponseEnvelope(t *testing.T) {
	handler := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiresponse.Write(w, r, http.StatusOK, map[string]string{"ok": "true"})
	}))

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set(requestIDHeader, "client-request-id")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if header := response.Header().Get(requestIDHeader); header != "client-request-id" {
		t.Fatalf("unexpected request id header: %q", header)
	}

	var body struct {
		Meta struct {
			RequestID string `json:"request_id"`
		} `json:"meta"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Meta.RequestID != "client-request-id" {
		t.Fatalf("body request id %q does not match header", body.Meta.RequestID)
	}
}
