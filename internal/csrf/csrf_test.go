package csrf

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMiddlewarePassesThroughSafeMethods(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})

	mw := Middleware()(next)

	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodOptions} {
		called = false
		req := httptest.NewRequest(method, "/api/v1/applications", nil)
		recorder := httptest.NewRecorder()
		mw.ServeHTTP(recorder, req)
		if !called {
			t.Fatalf("handler should be called for %s", method)
		}
		if recorder.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", recorder.Code)
		}
	}
}

func TestMiddlewarePassesThroughWithoutSessionCookie(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})

	mw := Middleware()(next)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/applications", nil)
	// No session cookie, no CSRF cookie - should pass through (bearer auth)
	recorder := httptest.NewRecorder()
	mw.ServeHTTP(recorder, req)
	if !called {
		t.Fatal("handler should be called without session cookie")
	}
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
}

func TestMiddlewareRejectsMissingCSRFToken(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})

	mw := Middleware()(next)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/applications", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "some-session-token"})
	// No csrf_token cookie - session exists but no CSRF protection set up
	recorder := httptest.NewRecorder()
	mw.ServeHTTP(recorder, req)
	if called {
		t.Fatal("handler should not be called without CSRF cookie")
	}
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", recorder.Code)
	}
}

func TestMiddlewareRejectsMismatchedCSRFToken(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})

	mw := Middleware()(next)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/applications", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "some-session-token"})
	req.AddCookie(&http.Cookie{Name: CookieName, Value: "cookie-value"})
	req.Header.Set(HeaderName, "different-value")
	recorder := httptest.NewRecorder()
	mw.ServeHTTP(recorder, req)
	if called {
		t.Fatal("handler should not be called with mismatched CSRF token")
	}
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", recorder.Code)
	}
}

func TestMiddlewareAcceptsMatchingCSRFToken(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})

	mw := Middleware()(next)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/applications", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "some-session-token"})
	req.AddCookie(&http.Cookie{Name: CookieName, Value: "matching-token"})
	req.Header.Set(HeaderName, "matching-token")
	recorder := httptest.NewRecorder()
	mw.ServeHTTP(recorder, req)
	if !called {
		t.Fatal("handler should be called with matching CSRF token")
	}
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
}

func TestMiddlewareIgnoresMissingCSRFHeaderButCookiePresent(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})

	mw := Middleware()(next)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/applications", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "some-session-token"})
	req.AddCookie(&http.Cookie{Name: CookieName, Value: "some-token"})
	// No X-CSRF-Token header at all
	recorder := httptest.NewRecorder()
	mw.ServeHTTP(recorder, req)
	if called {
		t.Fatal("handler should not be called without CSRF header")
	}
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", recorder.Code)
	}
}
