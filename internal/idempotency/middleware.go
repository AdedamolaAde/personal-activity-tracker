package idempotency

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/apiresponse"
	generateddb "github.com/AdedamolaAde/personal-activity-tracker/internal/database/db"
	"github.com/AdedamolaAde/personal-activity-tracker/internal/requestmeta"
	"github.com/jackc/pgx/v5/pgtype"
)

// HeaderName is the HTTP header clients use to supply an idempotency key.
const HeaderName = "Idempotency-Key"

// mutating methods are the only ones eligible for idempotent replay.
var mutatingMethods = map[string]bool{
	http.MethodPost:   true,
	http.MethodPatch:  true,
	http.MethodPut:    true,
	http.MethodDelete: true,
}

// ErrNotFound is returned when no idempotency key matches the user and key.
var ErrNotFound = errors.New("idempotency key not found")

// Int32Ptr returns a pointer to the given int32 value.
func Int32Ptr(v int32) *int32 { return &v }

// responseCapture wraps an http.ResponseWriter so the status code and body can
// be inspected after the handler runs, while still being written to the client.
type responseCapture struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
	wrote  bool
}

func (rc *responseCapture) WriteHeader(code int) {
	if rc.wrote {
		return
	}
	rc.status = code
	rc.wrote = true
	rc.ResponseWriter.WriteHeader(code)
}

func (rc *responseCapture) Write(b []byte) (int, error) {
	if !rc.wrote {
		rc.WriteHeader(http.StatusOK)
	}
	rc.body.Write(b)
	return rc.ResponseWriter.Write(b)
}

func (rc *responseCapture) Header() http.Header {
	return rc.ResponseWriter.Header()
}

// Middleware returns an HTTP middleware that provides idempotent replay for
// mutating requests that carry an Idempotency-Key header.
//
// On the first request with a given key for a user, the handler executes
// normally and its response is stored. On subsequent requests with the same
// key, the stored response is replayed without invoking the handler.
//
// If the same key is reused with a different request body, a 409 Conflict is
// returned so callers do not mistake a different request for a retry.
func Middleware(svc *Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Idempotency only applies to mutating requests that supply a key.
			if !mutatingMethods[r.Method] || r.Header.Get(HeaderName) == "" {
				next.ServeHTTP(w, r)
				return
			}

			info := requestmeta.FromContext(r.Context())
			if info == nil || info.UserID == "" {
				// No authenticated user: there is no tenant scope for the key.
				next.ServeHTTP(w, r)
				return
			}

			var userID pgtype.UUID
			if err := userID.Scan(info.UserID); err != nil || !userID.Valid {
				next.ServeHTTP(w, r)
				return
			}

			key := r.Header.Get(HeaderName)

			// Read and hash the request body so we can detect key reuse with a
			// different body. The body is restored so the handler can read it.
			bodyBytes, err := io.ReadAll(r.Body)
			if err != nil {
				apiresponse.WriteError(
					w,
					r,
					http.StatusBadRequest,
					apiresponse.CodeInvalidRequest,
					"unable to read request body",
				)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))

			requestHash := HashRequest(r.Method, r.URL.Path, bodyBytes)

			// Cache hit: replay the stored response without invoking the handler.
			existing, err := svc.Get(r.Context(), userID, key)
			switch {
			case err == nil:
				// Verify the request matches what was originally executed.
				if existing.RequestHash != requestHash {
					apiresponse.WriteError(
						w,
						r,
						http.StatusConflict,
						apiresponse.CodeConflict,
						"idempotency key reused with a different request",
					)
					return
				}
				replayResponse(w, existing)
				return
			case errors.Is(err, ErrNotFound):
				// Cache miss: proceed below.
			default:
				// Store error: fail open and let the handler run.
				next.ServeHTTP(w, r)
				return
			}

			// Cache miss: execute the handler and capture its response.
			captured := &responseCapture{ResponseWriter: w}
			next.ServeHTTP(captured, r)

			status := captured.status
			if status == 0 {
				status = http.StatusOK
			}

			_ = svc.Create(
				r.Context(),
				userID,
				key,
				requestHash,
				status,
				captured.body.Bytes(),
			)
			// A failed idempotency write must not clobber the response that was
			// already sent to the client.
		})
	}
}

// HashRequest computes a stable hash of the request method, path, and body for
// idempotency key reuse detection.
func HashRequest(method, path string, body []byte) string {
	sum := sha256.Sum256(append([]byte(method+" "+path+"\n"), body...))
	return hex.EncodeToString(sum[:])
}

func replayResponse(w http.ResponseWriter, existing generateddb.IdempotencyKey) {
	status := http.StatusOK
	if existing.ResponseStatus != nil {
		status = int(*existing.ResponseStatus)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if len(existing.ResponseBody) > 0 {
		_, _ = w.Write(existing.ResponseBody)
	}
}
