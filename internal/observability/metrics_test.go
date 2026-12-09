package observability

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestMetricsMiddlewareRecordsRouteNotRawPath(t *testing.T) {
	metrics := NewMetrics()

	router := chi.NewRouter()
	router.Use(RequestID)
	router.Use(metrics.Middleware)
	router.Get("/api/v1/applications/{applicationID}", func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		w.WriteHeader(http.StatusOK)
	})

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/applications/6f1c2d8e-4b7a-4e0a-9c3e-1d2f5a7b9c01",
		nil,
	)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	count := testutil.ToFloat64(metrics.httpRequests.WithLabelValues(
		http.MethodGet,
		"/api/v1/applications/{applicationID}",
		"200",
	))
	if count != 1 {
		t.Fatalf("expected one recorded request, got %v", count)
	}

	rawPathCount := testutil.ToFloat64(metrics.httpRequests.WithLabelValues(
		http.MethodGet,
		"/api/v1/applications/6f1c2d8e-4b7a-4e0a-9c3e-1d2f5a7b9c01",
		"200",
	))
	if rawPathCount != 0 {
		t.Fatalf("expected no raw-path metric, got %v", rawPathCount)
	}
}

func TestMetricsUnmatchedRouteUsesBoundedLabel(t *testing.T) {
	metrics := NewMetrics()

	router := chi.NewRouter()
	router.Use(metrics.Middleware)
	router.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/missing/123", nil))

	count := testutil.ToFloat64(metrics.httpRequests.WithLabelValues(
		http.MethodGet,
		"unmatched",
		"404",
	))
	if count != 1 {
		t.Fatalf("expected unmatched request in metrics, got %v", count)
	}
}

func TestMetricsHandlerExposesInstrumentation(t *testing.T) {
	metrics := NewMetrics()
	metrics.ObserveReminderDelivery("in_app", "sent", 90*time.Second)
	metrics.SetReminderQueueStats(4, 1, 2*time.Minute)

	response := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(
		response,
		httptest.NewRequest(http.MethodGet, "/metrics", nil),
	)

	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", response.Code)
	}

	body := response.Body.String()
	for _, expected := range []string{
		"tracker_reminder_deliveries_total",
		"tracker_reminder_delivery_lag_seconds",
		"tracker_reminder_queue_pending",
		"tracker_reminder_queue_processing",
		"tracker_reminder_queue_oldest_due_age_seconds",
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("expected %s in metrics output", expected)
		}
	}
}

func TestMetricsNilReceiverIsSafe(t *testing.T) {
	var metrics *Metrics

	handler := metrics.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))

	if response.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", response.Code)
	}

	metrics.ObserveReminderDelivery("in_app", "sent", time.Second)
	metrics.SetReminderQueueStats(1, 2, time.Second)
}
