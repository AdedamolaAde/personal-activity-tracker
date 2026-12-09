package observability

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"
)

// ReadinessCheck verifies that the process can serve traffic. It usually pings
// the database and confirms that the expected migrations have run.
type ReadinessCheck func(context.Context) error

// HealthHandler exposes liveness and readiness probes.
type HealthHandler struct {
	ready  ReadinessCheck
	logger *slog.Logger
}

type healthResponse struct {
	Status   string `json:"status"`
	Database string `json:"database,omitempty"`
}

func NewHealthHandler(ready ReadinessCheck, logger *slog.Logger) *HealthHandler {
	if logger == nil {
		logger = slog.Default()
	}

	return &HealthHandler{ready: ready, logger: logger}
}

// Live reports that the process is running. It performs no downstream calls so
// a database outage does not cause the orchestrator to restart the API.
func (h *HealthHandler) Live(w http.ResponseWriter, _ *http.Request) {
	writeHealth(w, http.StatusOK, healthResponse{Status: "ok"})
}

// Ready reports whether the process can serve traffic. A failed check returns
// 503 without exposing connection strings or migration details.
func (h *HealthHandler) Ready(w http.ResponseWriter, r *http.Request) {
	if h.ready == nil {
		writeHealth(w, http.StatusServiceUnavailable, healthResponse{
			Status:   "unavailable",
			Database: "disconnected",
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	if err := h.ready(ctx); err != nil {
		h.logger.Warn("readiness check failed", "error", err)

		writeHealth(w, http.StatusServiceUnavailable, healthResponse{
			Status:   "unavailable",
			Database: "disconnected",
		})
		return
	}

	writeHealth(w, http.StatusOK, healthResponse{
		Status:   "ok",
		Database: "connected",
	})
}

func writeHealth(w http.ResponseWriter, status int, response healthResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(response)
}
