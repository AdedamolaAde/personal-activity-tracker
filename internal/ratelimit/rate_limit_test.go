package ratelimit

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLimiterAllowsWithinLimit(t *testing.T) {
	l := NewLimiter(3, time.Minute)

	for i := 0; i < 3; i++ {
		allowed, _ := l.Allow("key-1")
		if !allowed {
			t.Fatalf("request %d should be allowed", i+1)
		}
	}

	allowed, retryAfter := l.Allow("key-1")
	if allowed {
		t.Fatal("4th request should be rejected")
	}
	if retryAfter <= 0 {
		t.Fatal("expected positive retry-after")
	}
}

func TestLimiterDifferentKeysIndependent(t *testing.T) {
	l := NewLimiter(1, time.Minute)

	allowed, _ := l.Allow("key-a")
	if !allowed {
		t.Fatal("key-a should be allowed")
	}

	allowed, _ = l.Allow("key-b")
	if !allowed {
		t.Fatal("key-b should be allowed independently")
	}

	allowed, _ = l.Allow("key-a")
	if allowed {
		t.Fatal("key-a should be rejected after limit")
	}
}

func TestLimiterResetsAfterWindow(t *testing.T) {
	l := NewLimiter(1, 50*time.Millisecond)

	allowed, _ := l.Allow("key-1")
	if !allowed {
		t.Fatal("first request should be allowed")
	}

	allowed, _ = l.Allow("key-1")
	if allowed {
		t.Fatal("second request should be rejected")
	}

	time.Sleep(100 * time.Millisecond)

	allowed, _ = l.Allow("key-1")
	if !allowed {
		t.Fatal("request after window reset should be allowed")
	}
}

func TestClientIPFromRemoteAddr(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	r.RemoteAddr = "192.168.1.100:12345"

	ip := ClientIP(r)
	if ip != "192.168.1.100" {
		t.Fatalf("expected 192.168.1.100, got %q", ip)
	}
}

func TestClientIPFromXForwardedFor(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	r.RemoteAddr = "10.0.0.1:443"
	r.Header.Set("X-Forwarded-For", "203.0.113.5, 198.51.100.2")

	ip := ClientIP(r)
	if ip != "203.0.113.5" {
		t.Fatalf("expected 203.0.113.5, got %q", ip)
	}
}

func TestMiddlewareRejectsOverLimit(t *testing.T) {
	l := NewLimiter(1, time.Minute)
	called := false

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})

	mw := Middleware(l, func(r *http.Request) string {
		return "endpoint:" + ClientIP(r)
	})(next)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req.RemoteAddr = "192.168.1.1:1234"

	recorder := httptest.NewRecorder()
	mw.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}

	called = false
	recorder = httptest.NewRecorder()
	mw.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", recorder.Code)
	}
	if called {
		t.Fatal("handler should not be called when rate limited")
	}
}

func TestMiddlewareAllowsUnderLimit(t *testing.T) {
	l := NewLimiter(5, time.Minute)
	called := false

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})

	mw := Middleware(l, func(r *http.Request) string {
		return "endpoint:" + ClientIP(r)
	})(next)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req.RemoteAddr = "192.168.1.1:1234"

	recorder := httptest.NewRecorder()
	mw.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	if !called {
		t.Fatal("handler should be called when under limit")
	}
}

var _ = errors.Is
var _ = strings.HasPrefix
