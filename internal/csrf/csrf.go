package csrf

import (
	"net/http"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/apiresponse"
)

const (
	// CookieName is the cookie that holds the CSRF token.
	CookieName = "csrf_token"

	// HeaderName is the HTTP header clients use to submit the CSRF token.
	HeaderName = "X-CSRF-Token"
)

// mutating methods are state-changing and require CSRF protection.
var mutatingMethods = map[string]bool{
	http.MethodPost:   true,
	http.MethodPatch:  true,
	http.MethodPut:    true,
	http.MethodDelete: true,
}

// Middleware provides double-submit cookie CSRF protection for
// session-authenticated, state-changing requests.
//
// CSRF only applies to cookie-based (session) authentication. Bearer token
// (personal access token) authentication sends credentials in an Authorization
// header that browsers do not attach automatically, so it is not vulnerable to
// CSRF and is exempt.
//
// On mutating requests that carry a session cookie, the middleware requires an
// X-CSRF-Token header whose value matches the csrf_token cookie. The cookie is
// set by the login handler; clients read it and echo it in the header.
func Middleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Safe methods never require CSRF.
			if !mutatingMethods[r.Method] {
				next.ServeHTTP(w, r)
				return
			}

			// CSRF only applies to cookie-based authentication. Requests
			// without a session cookie use bearer tokens (or are unauthenticated
			// public routes), which are not CSRF-vulnerable.
			if _, err := r.Cookie("session"); err != nil {
				next.ServeHTTP(w, r)
				return
			}

			cookie, err := r.Cookie(CookieName)
			if err != nil {
				apiresponse.WriteError(
					w,
					r,
					http.StatusForbidden,
					apiresponse.CodeForStatus(http.StatusForbidden),
					"csrf token required",
				)
				return
			}

			token := r.Header.Get(HeaderName)
			if token == "" || token != cookie.Value {
				apiresponse.WriteError(
					w,
					r,
					http.StatusForbidden,
					apiresponse.CodeForStatus(http.StatusForbidden),
					"invalid csrf token",
				)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
