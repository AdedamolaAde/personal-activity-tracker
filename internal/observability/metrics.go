package observability

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const (
	metricsNamespace = "tracker"
)

// Metrics owns a private Prometheus registry so tests and multiple servers can
// coexist in one process without duplicate collector panics.
type Metrics struct {
	registry *prometheus.Registry

	httpRequests         *prometheus.CounterVec
	httpRequestDuration  *prometheus.HistogramVec
	httpRequestsInFlight prometheus.Gauge

	reminderDeliveries   *prometheus.CounterVec
	reminderDeliveryLag  *prometheus.HistogramVec
	reminderQueuePending prometheus.Gauge
	reminderQueueBusy    prometheus.Gauge
	reminderOldestDueAge prometheus.Gauge
}

// NewMetrics builds a registry with HTTP and reminder metrics plus the standard
// Go runtime and process collectors.
func NewMetrics() *Metrics {
	registry := prometheus.NewRegistry()

	metrics := &Metrics{
		registry: registry,

		httpRequests: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: metricsNamespace,
				Subsystem: "http",
				Name:      "requests_total",
				Help:      "Total number of HTTP requests by method, route, and status.",
			},
			[]string{"method", "route", "status"},
		),
		httpRequestDuration: prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: metricsNamespace,
				Subsystem: "http",
				Name:      "request_duration_seconds",
				Help:      "HTTP request latency in seconds.",
				Buckets: []float64{
					0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10,
				},
			},
			[]string{"method", "route"},
		),
		httpRequestsInFlight: prometheus.NewGauge(
			prometheus.GaugeOpts{
				Namespace: metricsNamespace,
				Subsystem: "http",
				Name:      "requests_in_flight",
				Help:      "HTTP requests currently being served.",
			},
		),

		reminderDeliveries: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: metricsNamespace,
				Subsystem: "reminder",
				Name:      "deliveries_total",
				Help:      "Reminder delivery attempts by channel and outcome.",
			},
			[]string{"channel", "outcome"},
		),
		reminderDeliveryLag: prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: metricsNamespace,
				Subsystem: "reminder",
				Name:      "delivery_lag_seconds",
				Help:      "Time between a reminder becoming due and being delivered.",
				Buckets: []float64{
					1, 5, 15, 30, 60, 120, 300, 600, 1800, 3600,
				},
			},
			[]string{"channel"},
		),
		reminderQueuePending: prometheus.NewGauge(
			prometheus.GaugeOpts{
				Namespace: metricsNamespace,
				Subsystem: "reminder",
				Name:      "queue_pending",
				Help:      "Reminders waiting to be claimed for delivery.",
			},
		),
		reminderQueueBusy: prometheus.NewGauge(
			prometheus.GaugeOpts{
				Namespace: metricsNamespace,
				Subsystem: "reminder",
				Name:      "queue_processing",
				Help:      "Reminders currently claimed by a worker.",
			},
		),
		reminderOldestDueAge: prometheus.NewGauge(
			prometheus.GaugeOpts{
				Namespace: metricsNamespace,
				Subsystem: "reminder",
				Name:      "queue_oldest_due_age_seconds",
				Help:      "Age of the oldest due reminder that has not been claimed.",
			},
		),
	}

	registry.MustRegister(
		metrics.httpRequests,
		metrics.httpRequestDuration,
		metrics.httpRequestsInFlight,
		metrics.reminderDeliveries,
		metrics.reminderDeliveryLag,
		metrics.reminderQueuePending,
		metrics.reminderQueueBusy,
		metrics.reminderOldestDueAge,
		prometheus.NewGoCollector(),
		prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}),
	)

	return metrics
}

// Middleware records request count, latency, status, and in-flight gauge. The
// route label uses the chi route pattern rather than the raw path so
// identifier-bearing URLs do not create unbounded cardinality.
func (m *Metrics) Middleware(next http.Handler) http.Handler {
	if m == nil {
		return next
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		wrapped := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

		m.httpRequestsInFlight.Inc()
		defer m.httpRequestsInFlight.Dec()

		next.ServeHTTP(wrapped, r)

		status := wrapped.Status()
		if status == 0 {
			status = http.StatusOK
		}

		route := routePattern(r)

		m.httpRequests.WithLabelValues(r.Method, route, strconv.Itoa(status)).Inc()
		m.httpRequestDuration.WithLabelValues(r.Method, route).Observe(
			time.Since(start).Seconds(),
		)
	})
}

// ObserveReminderDelivery records an attempt and, for successful deliveries,
// the lag between the due time and delivery.
func (m *Metrics) ObserveReminderDelivery(
	channel string,
	outcome string,
	lag time.Duration,
) {
	if m == nil {
		return
	}

	m.reminderDeliveries.WithLabelValues(channel, outcome).Inc()

	if outcome == "sent" {
		if lag < 0 {
			lag = 0
		}

		m.reminderDeliveryLag.WithLabelValues(channel).Observe(lag.Seconds())
	}
}

// SetReminderQueueStats updates the database-derived queue gauges.
func (m *Metrics) SetReminderQueueStats(
	pending int64,
	processing int64,
	oldestDueAge time.Duration,
) {
	if m == nil {
		return
	}

	m.reminderQueuePending.Set(float64(pending))
	m.reminderQueueBusy.Set(float64(processing))

	seconds := oldestDueAge.Seconds()
	if seconds < 0 {
		seconds = 0
	}
	m.reminderOldestDueAge.Set(seconds)
}

// Handler serves the Prometheus exposition format for this registry.
func (m *Metrics) Handler() http.Handler {
	if m == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "metrics are not configured", http.StatusServiceUnavailable)
		})
	}

	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{
		EnableOpenMetrics: true,
	})
}

// Gatherer exposes the registry for tests and custom instrumentation.
func (m *Metrics) Gatherer() prometheus.Gatherer {
	if m == nil {
		return prometheus.NewRegistry()
	}

	return m.registry
}
