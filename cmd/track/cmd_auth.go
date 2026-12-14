package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
)

func init() {
	register(command{
		name:        "auth",
		description: "authentication: login, logout, register, tokens",
		run:         cmdAuth,
	})
}

func cmdAuth(a *app, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: track auth <login|logout|register|token> [args]")
	}
	switch args[0] {
	case "login":
		return cmdAuthLogin(a, args[1:])
	case "logout":
		return cmdAuthLogout(a, args[1:])
	case "register":
		return cmdAuthRegister(a, args[1:])
	case "token", "tokens":
		return cmdAuthToken(a, args[1:])
	case "me":
		return cmdMe(a, args[1:])
	default:
		return fmt.Errorf("unknown auth subcommand: %s", args[0])
	}
}

type loginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func cmdAuthLogin(a *app, args []string) error {
	fs := flag.NewFlagSet("login", flag.ExitOnError)
	email := fs.String("email", "", "account email")
	password := fs.String("password", "", "account password")
	fs.Usage = func() {
		fmt.Println("Usage: track auth login --email <email> --password <password>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *email == "" || *password == "" {
		return errors.New("--email and --password are required")
	}

	body, _ := jsonBody(loginInput{Email: *email, Password: *password})
	req, err := a.req(http.MethodPost, "/api/v1/auth/login", body)
	if err != nil {
		return err
	}
	resp, err := a.do(req)
	if err != nil {
		return err
	}
	// Capture the CSRF token and session cookie set by the server.
	a.csrfToken = ""
	if c := resp.Header.Get("Set-Cookie"); c != "" {
		// The cookie jar already stored it, but we also parse the CSRF token.
		for _, part := range strings.Split(c, ";") {
			part = strings.TrimSpace(part)
			if strings.HasPrefix(part, "csrf_token=") {
				a.csrfToken = strings.TrimPrefix(part, "csrf_token=")
			}
		}
	}
	if err := a.saveState(); err != nil {
		return err
	}
	fmt.Println("Logged in successfully.")
	return nil
}

func cmdAuthLogout(a *app, args []string) error {
	req, err := a.req(http.MethodPost, "/api/v1/auth/logout", nil)
	if err != nil {
		return err
	}
	if _, err := a.do(req); err != nil {
		return err
	}
	a.token = ""
	a.csrfToken = ""
	a.cookieJar = nil // clear cookies
	// Recreate jar.
	jar, _ := cookiejar.New(nil)
	a.cookieJar = jar
	if err := a.saveState(); err != nil {
		return err
	}
	fmt.Println("Logged out.")
	return nil
}

type registerInput struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

func cmdAuthRegister(a *app, args []string) error {
	fs := flag.NewFlagSet("register", flag.ExitOnError)
	email := fs.String("email", "", "account email")
	password := fs.String("password", "", "account password (min 12 chars)")
	displayName := fs.String("display_name", "", "display name")
	fs.Usage = func() {
		fmt.Println("Usage: track auth register --email <email> --password <password> [--display_name <name>]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *email == "" || *password == "" {
		return errors.New("--email and --password are required")
	}

	body, _ := jsonBody(registerInput{
		Email:       *email,
		Password:    *password,
		DisplayName: *displayName,
	})
	req, err := a.req(http.MethodPost, "/api/v1/auth/register", body)
	if err != nil {
		return err
	}
	resp, err := a.do(req)
	if err != nil {
		return err
	}
	data, err := readBody(resp)
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

// tokenListItem is a simplified access token for display.
type tokenListItem struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Scopes    []string `json:"scopes"`
	CreatedAt string   `json:"created_at"`
	ExpiresAt *string  `json:"expires_at"`
	RevokedAt *string  `json:"revoked_at"`
}

func cmdAuthToken(a *app, args []string) error {
	if len(args) == 0 {
		return cmdAuthTokenList(a, nil)
	}
	switch args[0] {
	case "list":
		return cmdAuthTokenList(a, args[1:])
	case "create":
		return cmdAuthTokenCreate(a, args[1:])
	case "revoke":
		return cmdAuthTokenRevoke(a, args[1:])
	default:
		return fmt.Errorf("unknown token subcommand: %s", args[0])
	}
}

func cmdAuthTokenList(a *app, args []string) error {
	fs := flag.NewFlagSet("token list", flag.ExitOnError)
	fs.Int("limit", 20, "page size")
	fs.Int("offset", 0, "page offset")
	fs.Usage = func() {
		fmt.Println("Usage: track auth token list [--limit N] [--offset N]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	limit32, offset32, err := parsePage(fs)
	if err != nil {
		return err
	}
	q := url.Values{}
	q.Set("limit", fmt.Sprintf("%d", limit32))
	q.Set("offset", fmt.Sprintf("%d", offset32))
	req, err := a.req(http.MethodGet, "/api/v1/auth/tokens?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	resp, err := a.do(req)
	if err != nil {
		return err
	}
	data, err := readBody(resp)
	if err != nil {
		return err
	}
	var envelope struct {
		Data []tokenListItem `json:"data"`
		Meta struct {
			Page      int32  `json:"page"`
			PageSize  int32  `json:"page_size"`
			Total     int64  `json:"total"`
			RequestID string `json:"request_id"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	rows := make([]map[string]any, 0, len(envelope.Data))
	for _, t := range envelope.Data {
		rows = append(rows, map[string]any{
			"id":         t.ID,
			"name":       t.Name,
			"scopes":     strings.Join(t.Scopes, ","),
			"created_at": t.CreatedAt,
			"expires_at": formatPtr(t.ExpiresAt),
			"revoked_at": formatPtr(t.RevokedAt),
		})
	}
	a.printList(rows, envelope.Meta.Total, envelope.Meta.Page, envelope.Meta.PageSize)
	return nil
}

type tokenCreateInput struct {
	Name      string   `json:"name"`
	Scopes    []string `json:"scopes"`
	ExpiresAt *string  `json:"expires_at,omitempty"`
}

func cmdAuthTokenCreate(a *app, args []string) error {
	fs := flag.NewFlagSet("token create", flag.ExitOnError)
	name := fs.String("name", "", "token name")
	scopes := fs.String("scopes", "", "comma-separated scopes (e.g. applications:read,applications:write)")
	expiresAt := fs.String("expires_at", "", "optional RFC3339 expiry")
	fs.Usage = func() {
		fmt.Println("Usage: track auth token create --name <name> [--scopes <s1,s2>] [--expires_at <rfc3339>]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *name == "" {
		return errors.New("--name is required")
	}
	var scopeList []string
	if *scopes != "" {
		for _, s := range strings.Split(*scopes, ",") {
			if s = strings.TrimSpace(s); s != "" {
				scopeList = append(scopeList, s)
			}
		}
	}
	body, _ := jsonBody(tokenCreateInput{
		Name:      *name,
		Scopes:    scopeList,
		ExpiresAt: expiresAt,
	})
	req, err := a.req(http.MethodPost, "/api/v1/auth/tokens", body)
	if err != nil {
		return err
	}
	resp, err := a.do(req)
	if err != nil {
		return err
	}
	data, err := readBody(resp)
	if err != nil {
		return err
	}
	var created struct {
		Data struct {
			Token string `json:"token"`
			ID    string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &created); err != nil {
		return err
	}
	fmt.Printf("Token created (id=%s). Save it now — it will not be shown again:\n  %s\n", created.Data.ID, created.Data.Token)
	return nil
}

func cmdAuthTokenRevoke(a *app, args []string) error {
	fs := flag.NewFlagSet("token revoke", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Println("Usage: track auth token revoke <token-id>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("token-id is required")
	}
	req, err := a.req(http.MethodDelete, "/api/v1/auth/tokens/"+fs.Arg(0), nil)
	if err != nil {
		return err
	}
	if _, err := a.do(req); err != nil {
		return err
	}
	fmt.Println("Token revoked.")
	return nil
}

func formatPtr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
