package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListSendsBearerPaginationAndFilters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/applications" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Fatalf("Authorization = %q", got)
		}
		if got := r.URL.Query().Get("limit"); got != "25" {
			t.Fatalf("limit = %q", got)
		}
		if got := r.URL.Query().Get("offset"); got != "50" {
			t.Fatalf("offset = %q", got)
		}
		if got := r.URL.Query().Get("status"); got != "applied" {
			t.Fatalf("status = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"application-1"}],"meta":{"request_id":"request-1","page":3,"page_size":25,"total":51}}`)
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	err := run(
		[]string{"list", "applications", "--limit", "25", "--offset", "50", "--filter", "status=applied"},
		strings.NewReader(""),
		&stdout,
		&stderr,
		func(key string) string {
			switch key {
			case "TRACKER_API_URL":
				return server.URL
			case "TRACKER_TOKEN":
				return "test-token"
			default:
				return ""
			}
		},
	)
	if err != nil {
		t.Fatalf("run returned error: %v", err)
	}
	var response map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &response); err != nil {
		t.Fatalf("output is not JSON: %v", err)
	}
	meta := response["meta"].(map[string]any)
	if meta["total"] != float64(51) {
		t.Fatalf("pagination metadata was not preserved: %#v", meta)
	}
}

func TestUpdateFetchesAndSendsETag(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/tasks/task-1" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("ETag", `"7"`)
			fmt.Fprint(w, `{"data":{"id":"task-1","version":7},"meta":{"request_id":"read"}}`)
		case http.MethodPatch:
			if got := r.Header.Get("If-Match"); got != `"7"` {
				t.Errorf("If-Match = %q", got)
			}
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode patch body: %v", err)
			}
			if body["status"] != "done" {
				t.Errorf("patch body = %#v", body)
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":{"id":"task-1","version":8},"meta":{"request_id":"write"}}`)
		default:
			t.Errorf("unexpected method: %s", r.Method)
		}
	}))
	defer server.Close()

	var stdout bytes.Buffer
	err := run(
		[]string{"update", "tasks", "task-1", "--data", `{"status":"done"}`},
		strings.NewReader(""),
		&stdout,
		&bytes.Buffer{},
		func(key string) string {
			if key == "TRACKER_API_URL" {
				return server.URL
			}
			return ""
		},
	)
	if err != nil {
		t.Fatalf("run returned error: %v", err)
	}
	if !strings.Contains(stdout.String(), `"version": 8`) {
		t.Fatalf("output does not contain updated response: %s", stdout.String())
	}
}

func TestUpdateRefusesWithoutETag(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":{"id":"task-1"},"meta":{"request_id":"read"}}`)
	}))
	defer server.Close()

	err := run(
		[]string{"update", "tasks", "task-1", "--data", `{"status":"done"}`},
		strings.NewReader(""),
		&bytes.Buffer{},
		&bytes.Buffer{},
		func(key string) string {
			if key == "TRACKER_API_URL" {
				return server.URL
			}
			return ""
		},
	)
	if err == nil || !strings.Contains(err.Error(), "refusing an unsafe update") {
		t.Fatalf("expected unsafe update to be refused, got %v", err)
	}
}

func TestCreateTokenLogsInWithSessionAndCSRF(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/login":
			if r.Method != http.MethodPost {
				t.Errorf("login method = %s", r.Method)
			}
			var credentials map[string]string
			if err := json.NewDecoder(r.Body).Decode(&credentials); err != nil {
				t.Errorf("decode login body: %v", err)
			}
			if credentials["email"] != "user@example.com" || credentials["password"] != "secret" {
				t.Errorf("login credentials = %#v", credentials)
			}
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "session-value", Path: "/"})
			http.SetCookie(w, &http.Cookie{Name: "csrf_token", Value: "csrf-value", Path: "/"})
			fmt.Fprint(w, `{"data":{"id":"user-1"},"meta":{"request_id":"login"}}`)
		case "/api/v1/auth/tokens":
			if r.Method != http.MethodPost {
				t.Errorf("token method = %s", r.Method)
			}
			if got := r.Header.Get("X-CSRF-Token"); got != "csrf-value" {
				t.Errorf("CSRF header = %q", got)
			}
			cookie, err := r.Cookie("session")
			if err != nil || cookie.Value != "session-value" {
				t.Errorf("session cookie = %#v, error = %v", cookie, err)
			}
			var request map[string]any
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Errorf("decode token body: %v", err)
			}
			if request["name"] != "cli" {
				t.Errorf("token request = %#v", request)
			}
			fmt.Fprint(w, `{"data":{"token":"one-time-token"},"meta":{"request_id":"created"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	var stdout bytes.Buffer
	err := run(
		[]string{"auth", "token", "create", "--name", "cli", "--scopes", "applications:read"},
		strings.NewReader(""),
		&stdout,
		&bytes.Buffer{},
		func(key string) string {
			switch key {
			case "TRACKER_API_URL":
				return server.URL
			case "TRACKER_EMAIL":
				return "user@example.com"
			case "TRACKER_PASSWORD":
				return "secret"
			default:
				return ""
			}
		},
	)
	if err != nil {
		t.Fatalf("run returned error: %v", err)
	}
	if !strings.Contains(stdout.String(), "one-time-token") {
		t.Fatalf("token response was not printed: %s", stdout.String())
	}
}

func TestAPIErrorIncludesRequestIDAndFields(t *testing.T) {
	err := formatAPIError(
		http.StatusBadRequest,
		[]byte(`{"error":{"code":"VALIDATION_FAILED","message":"invalid request","fields":{"name":"required"},"request_id":"request-2"}}`),
	)
	for _, expected := range []string{"HTTP 400", "VALIDATION_FAILED", "name", "request-2"} {
		if !strings.Contains(err.Error(), expected) {
			t.Errorf("error %q does not include %q", err, expected)
		}
	}
}
