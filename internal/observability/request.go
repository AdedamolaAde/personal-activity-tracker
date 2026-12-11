// Package observability provides request IDs, structured request logging,
// panic recovery, health probes, Prometheus metrics, and graceful server
// shutdown.
package observability

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/apiresponse"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/requestmeta"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

const (
	requestIDHeader          = "X-Request-ID"
	maxIncomingRequestIDSize = 128
)

// RequestID accepts a client-supplied X-Request-ID when it is safe to log and
// otherwise generates one. The effective id is returned in the response header.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := sanitizeRequestID(r.Header.Get(requestIDHeader))
		if requestID == "" {
			requestID = generateRequestID()
		}

		info := &requestmeta.Info{RequestID: requestID}
		ctx := requestmeta.NewContext(r.Context(), info)

		w.Header().Set(requestIDHeader, requestID)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequestLogger writes one structured log line per request. It deliberately
// logs the matched route and request id but never query strings, bodies,
// emails, or tokens.
func RequestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			wrapped := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

			next.ServeHTTP(wrapped, r)

			status := wrapped.Status()
			if status == 0 {
				status = http.StatusOK
			}

			attributes := []any{
				"request_id", requestIDFromRequest(r),
				"method", r.Method,
				"route", routePattern(r),
				"status", status,
				"duration_ms", float64(time.Since(start).Microseconds()) / 1000,
			}

			if info := requestmeta.FromContext(r.Context()); info != nil && info.UserID != "" {
				attributes = append(attributes, "user_id", info.UserID)
			}

			logger.Info("http request", attributes...)
		})
	}
}

// Recoverer converts a panic into a JSON 500 response and a structured error
// log. It leaves http.ErrAbortHandler untouched because that value is used
// deliberately to abort a response.
func Recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				recovered := recover()
				if recovered == nil {
					return
				}

				if recovered == http.ErrAbortHandler {
					panic(recovered)
				}

				logger.Error(
					"http panic",
					"request_id", requestIDFromRequest(r),
					"method", r.Method,
					"route", routePattern(r),
					"panic", recovered,
					"stack", string(debug.Stack()),
				)

				apiresponse.WriteError(
					w,
					r,
					http.StatusInternalServerError,
					apiresponse.CodeInternalError,
					"internal server error",
				)
			}()

			next.ServeHTTP(w, r)
		})
	}
}

func requestIDFromRequest(r *http.Request) string {
	if info := requestmeta.FromContext(r.Context()); info != nil {
		return info.RequestID
	}

	return ""
}

func routePattern(r *http.Request) string {
	if routeContext := chi.RouteContext(r.Context()); routeContext != nil {
		if pattern := routeContext.RoutePattern(); pattern != "" {
			return pattern
		}
	}

	// Unmatched requests still need a bounded label. The raw path could
	// contain identifiers, so use a constant instead of the requested URL.
	return "unmatched"
}

func sanitizeRequestID(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > maxIncomingRequestIDSize {
		return ""
	}

	for _, char := range value {
		switch {
		case char >= 'a' && char <= 'z':
		case char >= 'A' && char <= 'Z':
		case char >= '0' && char <= '9':
		case char == '-', char == '_', char == '.':
		default:
			return ""
		}
	}

	return value
}

func generateRequestID() string {
	buffer := make([]byte, 12)

	if _, err := rand.Read(buffer); err != nil {
		return time.Now().UTC().Format("20060102150405.000000000")
	}

	return hex.EncodeToString(buffer)
}
