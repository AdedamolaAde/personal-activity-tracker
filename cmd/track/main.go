package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const defaultAPIURL = "http://localhost:8080"

var resources = map[string]string{
	"applications": "/api/v1/applications",
	"tasks":        "/api/v1/tasks",
	"activities":   "/api/v1/activities",
	"companies":    "/api/v1/companies",
	"projects":     "/api/v1/projects",
	"reminders":    "/api/v1/reminders",
	"profile":      "/api/v1/me",
}

type apiClient struct {
	baseURL string
	token   string
	http    *http.Client
}

type apiErrorEnvelope struct {
	Error struct {
		Code      string            `json:"code"`
		Message   string            `json:"message"`
		Fields    map[string]string `json:"fields"`
		RequestID string            `json:"request_id"`
	} `json:"error"`
}

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Getenv); err != nil {
		fmt.Fprintln(os.Stderr, "track:", err)
		os.Exit(1)
	}
}

func run(
	args []string,
	stdin io.Reader,
	stdout, stderr io.Writer,
	getenv func(string) string,
) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		printUsage(stdout)
		return nil
	}

	apiURL := getenv("TRACKER_API_URL")
	if apiURL == "" {
		apiURL = defaultAPIURL
	}
	token := getenv("TRACKER_TOKEN")

	for len(args) > 0 {
		switch {
		case args[0] == "--api-url" || args[0] == "-api-url":
			if len(args) < 2 {
				return errors.New("--api-url requires a value")
			}
			apiURL, args = args[1], args[2:]
		case strings.HasPrefix(args[0], "--api-url="):
			apiURL, args = strings.TrimPrefix(args[0], "--api-url="), args[1:]
		case args[0] == "--token":
			if len(args) < 2 {
				return errors.New("--token requires a value")
			}
			token, args = args[1], args[2:]
		case strings.HasPrefix(args[0], "--token="):
			token, args = strings.TrimPrefix(args[0], "--token="), args[1:]
		default:
			goto parsedGlobals
		}
	}

parsedGlobals:
	if len(args) == 0 {
		return errors.New("missing command; run 'track help' for usage")
	}
	base, err := validateBaseURL(apiURL)
	if err != nil {
		return err
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return fmt.Errorf("create cookie jar: %w", err)
	}
	client := &apiClient{
		baseURL: base,
		token:   token,
		http: &http.Client{
			Timeout: 30 * time.Second,
			Jar:     jar,
		},
	}

	switch args[0] {
	case "list":
		return runList(client, args[1:], stdout)
	case "get":
		return runGet(client, args[1:], stdout)
	case "create":
		return runCreate(client, args[1:], stdin, stdout)
	case "update":
		return runUpdate(client, args[1:], stdin, stdout)
	case "delete":
		return runDelete(client, args[1:], stdout)
	case "request":
		return runRequest(client, args[1:], stdin, stdout)
	case "auth":
		return runAuth(client, args[1:], stdout, getenv)
	default:
		return fmt.Errorf("unknown command %q; run 'track help' for usage", args[0])
	}
}

func runList(client *apiClient, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: track list RESOURCE [--limit N] [--offset N] [--filter key=value]")
	}
	endpoint, ok := resources[args[0]]
	if !ok || args[0] == "profile" {
		return fmt.Errorf("%q is not a listable resource", args[0])
	}
	options, err := parseOptions(args[1:], map[string]bool{
		"limit": true, "offset": true, "filter": true,
	})
	if err != nil {
		return err
	}
	query := url.Values{}
	for _, key := range []string{"limit", "offset"} {
		values := options[key]
		if len(values) > 1 {
			return fmt.Errorf("--%s may only be specified once", key)
		}
		if len(values) == 1 {
			value, parseErr := strconv.Atoi(values[0])
			if parseErr != nil || value < 0 || (key == "limit" && value == 0) {
				if key == "offset" {
					return errors.New("--offset must be a non-negative integer")
				}
				return errors.New("--limit must be a positive integer")
			}
			query.Set(key, values[0])
		}
	}
	for _, filter := range options["filter"] {
		key, value, found := strings.Cut(filter, "=")
		if !found || strings.TrimSpace(key) == "" {
			return fmt.Errorf("invalid --filter %q: expected key=value", filter)
		}
		query.Set(strings.TrimSpace(key), value)
	}
	if encoded := query.Encode(); encoded != "" {
		endpoint += "?" + encoded
	}
	return performAndPrint(client, http.MethodGet, endpoint, nil, nil, stdout)
}

func runGet(client *apiClient, args []string, stdout io.Writer) error {
	if len(args) == 1 && args[0] == "profile" {
		return performAndPrint(client, http.MethodGet, resources["profile"], nil, nil, stdout)
	}
	if len(args) != 2 {
		return errors.New("usage: track get RESOURCE ID (or: track get profile)")
	}
	endpoint, ok := resources[args[0]]
	if !ok {
		return fmt.Errorf("unknown resource %q", args[0])
	}
	if args[0] == "profile" {
		return errors.New("usage: track get profile")
	}
	return performAndPrint(client, http.MethodGet, endpoint+"/"+url.PathEscape(args[1]), nil, nil, stdout)
}

func runCreate(client *apiClient, args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: track create RESOURCE --data JSON")
	}
	endpoint, ok := resources[args[0]]
	if !ok || args[0] == "profile" || args[0] == "reminders" {
		return fmt.Errorf("%q cannot be created with this command", args[0])
	}
	options, err := parseOptions(args[1:], map[string]bool{"data": true, "file": true})
	if err != nil {
		return err
	}
	body, err := readPayload(options, stdin)
	if err != nil {
		return err
	}
	return performAndPrint(client, http.MethodPost, endpoint, body, nil, stdout)
}

func runUpdate(client *apiClient, args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) < 2 {
		return errors.New("usage: track update RESOURCE ID --data JSON")
	}
	endpoint, ok := resources[args[0]]
	if !ok || args[0] == "profile" || args[0] == "activities" || args[0] == "reminders" {
		return fmt.Errorf("%q cannot be updated with this command", args[0])
	}
	resourceURL := endpoint + "/" + url.PathEscape(args[1])
	options, err := parseOptions(args[2:], map[string]bool{"data": true, "file": true})
	if err != nil {
		return err
	}
	body, err := readPayload(options, stdin)
	if err != nil {
		return err
	}
	_, response, err := client.do(context.Background(), http.MethodGet, resourceURL, nil, nil)
	if err != nil {
		return err
	}
	etag := response.Header.Get("ETag")
	if etag == "" {
		return errors.New("server did not return an ETag for this resource; refusing an unsafe update")
	}
	return performAndPrint(client, http.MethodPatch, resourceURL, body, http.Header{
		"If-Match": []string{etag},
	}, stdout)
}

func runDelete(client *apiClient, args []string, stdout io.Writer) error {
	if len(args) != 2 {
		return errors.New("usage: track delete RESOURCE ID")
	}
	endpoint, ok := resources[args[0]]
	if !ok || args[0] == "profile" || args[0] == "activities" {
		return fmt.Errorf("%q cannot be deleted with this command", args[0])
	}
	return performAndPrint(
		client,
		http.MethodDelete,
		endpoint+"/"+url.PathEscape(args[1]),
		nil,
		nil,
		stdout,
	)
}

func runRequest(client *apiClient, args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) < 2 {
		return errors.New("usage: track request METHOD /api/v1/path [--data JSON|--file PATH]")
	}
	method := strings.ToUpper(args[0])
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete:
	default:
		return fmt.Errorf("unsupported HTTP method %q", args[0])
	}
	if !strings.HasPrefix(args[1], "/") {
		return errors.New("request path must begin with '/'")
	}
	options, err := parseOptions(args[2:], map[string]bool{"data": true, "file": true})
	if err != nil {
		return err
	}
	var body []byte
	if len(options["data"]) > 0 || len(options["file"]) > 0 {
		body, err = readPayload(options, stdin)
		if err != nil {
			return err
		}
	}
	return performAndPrint(client, method, args[1], body, nil, stdout)
}

func runAuth(
	client *apiClient,
	args []string,
	stdout io.Writer,
	getenv func(string) string,
) error {
	if len(args) < 2 || args[0] != "token" || args[1] != "create" {
		return errors.New("usage: track auth token create --name NAME --scopes scope1,scope2")
	}
	options, err := parseOptions(args[2:], map[string]bool{"name": true, "scopes": true})
	if err != nil {
		return err
	}
	name, err := singleOption(options, "name")
	if err != nil || strings.TrimSpace(name) == "" {
		return errors.New("--name is required")
	}
	scopesValue, err := singleOption(options, "scopes")
	if err != nil || strings.TrimSpace(scopesValue) == "" {
		return errors.New("--scopes is required; choose one or more API scopes")
	}
	email, password := getenv("TRACKER_EMAIL"), getenv("TRACKER_PASSWORD")
	if email == "" || password == "" {
		return errors.New("set TRACKER_EMAIL and TRACKER_PASSWORD to create a token")
	}
	scopes := make([]string, 0)
	for _, scope := range strings.Split(scopesValue, ",") {
		scope = strings.TrimSpace(scope)
		if scope == "" {
			return errors.New("--scopes must be a comma-separated list without empty entries")
		}
		scopes = append(scopes, scope)
	}

	loginBody, err := json.Marshal(map[string]string{"email": email, "password": password})
	if err != nil {
		return err
	}
	if _, _, err := client.do(context.Background(), http.MethodPost, "/api/v1/auth/login", loginBody, nil); err != nil {
		return fmt.Errorf("login: %w", err)
	}
	csrfCookie := findCookie(client.http.Jar, client.baseURL, "csrf_token")
	if csrfCookie == "" {
		return errors.New("login succeeded but the server did not issue a CSRF cookie")
	}
	createBody, err := json.Marshal(map[string]any{"name": name, "scopes": scopes})
	if err != nil {
		return err
	}
	headers := http.Header{"X-CSRF-Token": []string{csrfCookie}}
	return performAndPrint(client, http.MethodPost, "/api/v1/auth/tokens", createBody, headers, stdout)
}

func findCookie(jar http.CookieJar, baseURL, name string) string {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return ""
	}
	for _, cookie := range jar.Cookies(parsed) {
		if cookie.Name == name {
			return cookie.Value
		}
	}
	return ""
}

func parseOptions(args []string, allowed map[string]bool) (map[string][]string, error) {
	options := make(map[string][]string)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "--") {
			return nil, fmt.Errorf("unexpected argument %q", arg)
		}
		name, value, hasValue := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		if !allowed[name] {
			return nil, fmt.Errorf("unknown option %q", arg)
		}
		if !hasValue {
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				return nil, fmt.Errorf("--%s requires a value", name)
			}
			i++
			value = args[i]
		}
		options[name] = append(options[name], value)
	}
	return options, nil
}

func singleOption(options map[string][]string, name string) (string, error) {
	values := options[name]
	if len(values) != 1 {
		if len(values) == 0 {
			return "", fmt.Errorf("--%s is required", name)
		}
		return "", fmt.Errorf("--%s may only be specified once", name)
	}
	return values[0], nil
}

func readPayload(options map[string][]string, stdin io.Reader) ([]byte, error) {
	if len(options["data"])+len(options["file"]) != 1 {
		return nil, errors.New("provide exactly one of --data or --file")
	}
	var (
		payload []byte
		err     error
	)
	if value := options["data"]; len(value) == 1 {
		payload = []byte(value[0])
	} else if len(options["file"]) == 1 {
		if options["file"][0] == "-" {
			payload, err = io.ReadAll(stdin)
		} else {
			payload, err = os.ReadFile(options["file"][0])
		}
	} else {
		return nil, errors.New("--data and --file may only be specified once")
	}
	if err != nil {
		return nil, fmt.Errorf("read request body: %w", err)
	}
	if !json.Valid(payload) {
		return nil, errors.New("request body must be valid JSON")
	}
	return payload, nil
}

func performAndPrint(
	client *apiClient,
	method, endpoint string,
	body []byte,
	headers http.Header,
	stdout io.Writer,
) error {
	responseBody, _, err := client.do(context.Background(), method, endpoint, body, headers)
	if err != nil {
		return err
	}
	if len(responseBody) == 0 {
		return nil
	}
	var formatted bytes.Buffer
	if err := json.Indent(&formatted, responseBody, "", "  "); err != nil {
		_, writeErr := fmt.Fprintln(stdout, string(responseBody))
		if writeErr != nil {
			return fmt.Errorf("write response: %w", writeErr)
		}
		return nil
	}
	if _, err := stdout.Write(append(formatted.Bytes(), '\n')); err != nil {
		return fmt.Errorf("write response: %w", err)
	}
	return nil
}

func (c *apiClient) do(
	ctx context.Context,
	method, endpoint string,
	body []byte,
	headers http.Header,
) ([]byte, *http.Response, error) {
	if !strings.HasPrefix(endpoint, "/") {
		return nil, nil, errors.New("API path must begin with '/'")
	}
	requestURL := c.baseURL + endpoint
	request, err := http.NewRequestWithContext(ctx, method, requestURL, bytes.NewReader(body))
	if err != nil {
		return nil, nil, fmt.Errorf("create request: %w", err)
	}
	if c.token != "" {
		request.Header.Set("Authorization", "Bearer "+c.token)
	}
	if len(body) > 0 {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("Accept", "application/json")
	for key, values := range headers {
		for _, value := range values {
			request.Header.Add(key, value)
		}
	}
	response, err := c.http.Do(request)
	if err != nil {
		return nil, nil, fmt.Errorf("request to %s failed: %w", request.URL, err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, response, fmt.Errorf("read response: %w", err)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, response, formatAPIError(response.StatusCode, responseBody)
	}
	return responseBody, response, nil
}

func formatAPIError(status int, body []byte) error {
	var envelope apiErrorEnvelope
	if err := json.Unmarshal(body, &envelope); err == nil && envelope.Error.Message != "" {
		message := fmt.Sprintf("HTTP %d %s: %s", status, envelope.Error.Code, envelope.Error.Message)
		if len(envelope.Error.Fields) > 0 {
			fields, marshalErr := json.Marshal(envelope.Error.Fields)
			if marshalErr == nil {
				message += " (fields: " + string(fields) + ")"
			}
		}
		if envelope.Error.RequestID != "" {
			message += " [request_id: " + envelope.Error.RequestID + "]"
		}
		return errors.New(message)
	}
	return fmt.Errorf("HTTP %d: %s", status, strings.TrimSpace(string(body)))
}

func validateBaseURL(value string) (string, error) {
	parsed, err := url.Parse(strings.TrimRight(value, "/"))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", fmt.Errorf("invalid API URL %q: expected an http:// or https:// URL", value)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("API URL must not include a query string or fragment")
	}
	return strings.TrimRight(value, "/"), nil
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, `Personal Activity Tracker API CLI

Usage:
  track [--api-url URL] [--token TOKEN] list RESOURCE [--limit N] [--offset N] [--filter key=value]
  track [--api-url URL] [--token TOKEN] get RESOURCE ID
  track [--api-url URL] [--token TOKEN] create RESOURCE (--data JSON | --file PATH)
  track [--api-url URL] [--token TOKEN] update RESOURCE ID (--data JSON | --file PATH)
  track [--api-url URL] [--token TOKEN] delete RESOURCE ID
  track [--api-url URL] [--token TOKEN] request METHOD /api/v1/path [--data JSON | --file PATH]
  track [--api-url URL] auth token create --name NAME --scopes scope1,scope2

Resources: applications, tasks, activities, companies, projects, reminders, profile.
TRACKER_API_URL defaults to http://localhost:8080; TRACKER_TOKEN supplies a personal access token.
Updates fetch the current ETag and send it as If-Match. List uses the API's limit/offset parameters.
For token creation, set TRACKER_EMAIL and TRACKER_PASSWORD; the raw token is returned once.`)
}
