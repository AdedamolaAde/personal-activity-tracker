package tracker

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/apiresponse"
)

var errInvalidIfMatch = errors.New(`must be a quoted version ETag such as "3"`)

// requireIfMatch parses the If-Match header into the expected record version.
// A missing header returns 428 and a malformed header returns 400.
func requireIfMatch(w http.ResponseWriter, r *http.Request) (int32, bool) {
	raw := strings.TrimSpace(r.Header.Get("If-Match"))
	if raw == "" {
		apiresponse.WriteError(
			w,
			r,
			http.StatusPreconditionRequired,
			apiresponse.CodePreconditionRequired,
			"If-Match header is required",
		)
		return 0, false
	}

	version, err := parseETagVersion(raw)
	if err != nil {
		apiresponse.WriteErrorFields(
			w,
			r,
			http.StatusBadRequest,
			apiresponse.CodeInvalidRequest,
			"invalid If-Match header",
			map[string]string{"If-Match": err.Error()},
		)
		return 0, false
	}

	return version, true
}

func parseETagVersion(raw string) (int32, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) < 3 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return 0, errInvalidIfMatch
	}

	inner := raw[1 : len(raw)-1]
	if inner == "" || strings.ContainsAny(inner, `",`) {
		return 0, errInvalidIfMatch
	}

	version, err := strconv.ParseInt(inner, 10, 32)
	if err != nil || version < 1 {
		return 0, errInvalidIfMatch
	}

	return int32(version), nil
}

func formatETag(version int32) string {
	return fmt.Sprintf(`"%d"`, version)
}

func setETag(w http.ResponseWriter, version int32) {
	w.Header().Set("ETag", formatETag(version))
}
