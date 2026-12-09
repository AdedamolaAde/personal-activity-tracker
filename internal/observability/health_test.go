package observability

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testHealthLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestLiveAlwaysReportsOK(t *testing.T) {
	handler := NewHealthHandler(
		func(context.Context) error {
			return errors.New("database is down")
		},
		testHealthLogger(),
	)

	response := httptest.NewRecorder()
	handler.Live(response, httptest.NewRequest(http.MethodGet, "/health/live", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", response.Code)
	}
	if body := strings.TrimSpace(response.Body.String()); body != `{"status":"ok"}` {
		t.Fatalf("unexpected body %q", body)
	}
}

func TestReadyReportsHealthy(t *testing.T) {
	handler := NewHealthHandler(
		func(context.Context) error { return nil },
		testHealthLogger(),
	)

	response := httptest.NewRecorder()
	handler.Ready(response, httptest.NewRequest(http.MethodGet, "/health/ready", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", response.Code)
	}
	if !strings.Contains(response.Body.String(), `"database":"connected"`) {
		t.Fatalf("unexpected body %q", response.Body.String())
	}
}

func TestReadyReportsUnavailable(t *testing.T) {
	handler := NewHealthHandler(
		func(context.Context) error { return errors.New("migrations missing") },
		testHealthLogger(),
	)

	response := httptest.NewRecorder()
	handler.Ready(response, httptest.NewRequest(http.MethodGet, "/health/ready", nil))

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", response.Code)
	}
	if !strings.Contains(response.Body.String(), `"database":"disconnected"`) {
		t.Fatalf("unexpected body %q", response.Body.String())
	}
}

func TestReadyWithoutCheckIsUnavailable(t *testing.T) {
	handler := NewHealthHandler(nil, testHealthLogger())

	response := httptest.NewRecorder()
	handler.Ready(response, httptest.NewRequest(http.MethodGet, "/health/ready", nil))

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", response.Code)
	}
}
