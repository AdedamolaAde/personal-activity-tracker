package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOperationalEndpointsAreUnauthenticated(t *testing.T) {
	router := newRouter(&APIServer{}, nil, nil, nil, nil, nil, nil, nil, nil, nil)

	t.Run("liveness", func(t *testing.T) {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/health/live", nil)

		router.ServeHTTP(response, request)

		if response.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", response.Code)
		}
		if response.Header().Get("X-Request-ID") == "" {
			t.Fatal("expected X-Request-ID response header")
		}
		if !strings.Contains(response.Body.String(), `"status":"ok"`) {
			t.Fatalf("unexpected body %q", response.Body.String())
		}
	})

	t.Run("readiness without a check", func(t *testing.T) {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/health/ready", nil)

		router.ServeHTTP(response, request)

		if response.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", response.Code)
		}
	})

	t.Run("metrics", func(t *testing.T) {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/metrics", nil)

		router.ServeHTTP(response, request)

		if response.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", response.Code)
		}
		if !strings.Contains(response.Body.String(), "tracker_http_requests_total") {
			t.Fatal("expected HTTP metrics in response")
		}
	})
}
