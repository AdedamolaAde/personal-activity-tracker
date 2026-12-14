package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// app holds the CLI's global configuration and HTTP client.
type app struct {
	baseURL    string
	token      string
	cookieJar  *cookiejar.Jar
	client     *http.Client
	csrfToken  string
	verbose    bool
	outputJSON bool
}

// newApp loads configuration from environment variables and the config file.
func newApp() *app {
	a := &app{}

	a.baseURL = strings.TrimSuffix(os.Getenv("TRACKER_API_URL"), "/")
	if a.baseURL == "" {
		a.baseURL = "http://localhost:8080"
	}

	a.token = os.Getenv("TRACKER_TOKEN")

	// Load state (session cookies, CSRF token, saved token) if present.
	if err := a.loadState(); err != nil && !errors.Is(err, os.ErrNotExist) {
		// Ignore state load errors; the user may still authenticate via flags/env.
		fmt.Fprintf(os.Stderr, "warning: load state: %v\n", err)
	}

	// Environment token overrides anything saved in state.
	if a.token == "" {
		a.token = os.Getenv("TRACKER_TOKEN")
	}

	return appWithClient(a)
}

func appWithClient(a *app) *app {
	jar, err := cookiejar.New(nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, "track: create cookie jar:", err)
		os.Exit(1)
	}
	a.cookieJar = jar
	a.client = &http.Client{Jar: jar}
	return a
}

// statePath returns the path to the CLI state file.
func statePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".tracker")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return filepath.Join(dir, "state.json"), nil
}

// configPath returns the path to the CLI config file.
func configPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".tracker", "config.json"), nil
}

// state is the persisted client state.
type state struct {
	Token     string            `json:"token,omitempty"`
	CSRFToken string            `json:"csrf_token,omitempty"`
	Cookies   []*http.Cookie    `json:"cookies,omitempty"`
}

func (a *app) loadState() error {
	path, err := statePath()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var s state
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	if s.Token != "" {
		a.token = s.Token
	}
	if s.CSRFToken != "" {
		a.csrfToken = s.CSRFToken
	}
	if len(s.Cookies) > 0 {
		u, err := url.Parse(a.baseURL)
		if err != nil {
			return err
		}
		a.cookieJar.SetCookies(u, s.Cookies)
	}
	return nil
}

func (a *app) saveState() error {
	path, err := statePath()
	if err != nil {
		return err
	}
	u, err := url.Parse(a.baseURL)
	if err != nil {
		return err
	}
	s := state{
		Token:     a.token,
		CSRFToken: a.csrfToken,
		Cookies:   a.cookieJar.Cookies(u),
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// req creates an authenticated HTTP request.
func (a *app) req(method, path string, body io.Reader) (*http.Request, error) {
	u, err := url.JoinPath(a.baseURL, path)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(method, u, body)
	if err != nil {
		return nil, err
	}
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	if a.csrfToken != "" {
		req.Header.Set("X-CSRF-Token", a.csrfToken)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	return req, nil
}

// do performs the request and returns the response. It returns a non-nil error
// for non-2xx responses, including the response body in the message.
func (a *app) do(req *http.Request) (*http.Response, error) {
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return nil, &HTTPError{
			StatusCode: resp.StatusCode,
			Body:       strings.TrimSpace(string(body)),
			Header:     resp.Header,
		}
	}
	return resp, nil
}

// HTTPError represents a non-2xx API response.
type HTTPError struct {
	StatusCode int
	Body       string
	Header     http.Header
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("API error %d: %s", e.StatusCode, e.Body)
}

// jsonBody marshals v to JSON and returns a bytes.Reader.
func jsonBody(v any) (*strings.Reader, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return strings.NewReader(string(b)), nil
}

// printList renders a paginated list response. data must be a slice of
// map[string]any.
func (a *app) printList(data []map[string]any, total int64, page, pageSize int32) {
	if a.outputJSON {
		type listOut struct {
			Data    []map[string]any `json:"data"`
			Total   int64            `json:"total"`
			Page    int32            `json:"page"`
			PageSize int32           `json:"page_size"`
		}
		out := listOut{Data: data, Total: total, Page: page, PageSize: pageSize}
		b, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(b))
		return
	}
	if len(data) == 0 {
		fmt.Println("(no items)")
		return
	}
	// Collect keys in insertion order of the first row.
	keys := make([]string, 0, len(data[0]))
	for k := range data[0] {
		keys = append(keys, k)
	}
	// Print header.
	for i, k := range keys {
		if i > 0 {
			fmt.Print("\t")
		}
		fmt.Print(k)
	}
	fmt.Println()
	// Print rows.
	for _, row := range data {
		for i, k := range keys {
			if i > 0 {
				fmt.Print("\t")
			}
			fmt.Print(formatValue(row[k]))
		}
		fmt.Println()
	}
	fmt.Printf("\ntotal=%d page=%d page_size=%d\n", total, page, pageSize)
}

func formatValue(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case string:
		return val
	case []any:
		if len(val) == 0 {
			return "[]"
		}
		parts := make([]string, 0, len(val))
		for _, item := range val {
			parts = append(parts, formatValue(item))
		}
		return "[" + strings.Join(parts, ",") + "]"
	case map[string]any:
		b, _ := json.Marshal(val)
		return string(b)
	case float64:
		return fmt.Sprintf("%g", val)
	case bool:
		return fmt.Sprintf("%t", val)
	default:
		return fmt.Sprintf("%v", val)
	}
}

// printDetail renders a single object as key/value lines.
func (a *app) printDetail(data map[string]any) {
	if a.outputJSON {
		b, _ := json.MarshalIndent(data, "", "  ")
		fmt.Println(string(b))
		return
	}
	for k, v := range data {
		fmt.Printf("%s: %s\n", k, formatValue(v))
	}
}

// parsePage parses the limit and offset query flags.
func parsePage(fs *flag.FlagSet) (limit, offset int32, err error) {
	lStr := fs.Lookup("limit").Value.String()
	oStr := fs.Lookup("offset").Value.String()
	l, err := strconv.Atoi(lStr)
	if err != nil {
		return 0, 0, err
	}
	o, err := strconv.Atoi(oStr)
	if err != nil {
		return 0, 0, err
	}
	if l < 0 || o < 0 {
		return 0, 0, errors.New("limit and offset must be non-negative")
	}
	return int32(l), int32(o), nil
}

// readBody reads and closes the response body, returning the bytes.
func readBody(resp *http.Response) ([]byte, error) {
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

// nowISO returns the current time in RFC3339 format.
func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}
