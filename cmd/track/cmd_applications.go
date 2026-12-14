package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func init() {
	register(command{
		name:        "applications",
		description: "applications: list, get, create, update, archive, events",
		run:         cmdApplications,
	})
}

func cmdApplications(a *app, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: track applications <list|get|create|update|archive|events> [args]")
	}
	switch args[0] {
	case "list":
		return cmdAppList(a, args[1:])
	case "get":
		return cmdAppGet(a, args[1:])
	case "create":
		return cmdAppCreate(a, args[1:])
	case "update":
		return cmdAppUpdate(a, args[1:])
	case "archive":
		return cmdAppArchive(a, args[1:])
	case "events":
		return cmdAppEvents(a, args[1:])
	default:
		return fmt.Errorf("unknown applications subcommand: %s", args[0])
	}
}

type appListRow struct {
	ID          string  `json:"id"`
	CompanyID   *string `json:"company_id"`
	RoleTitle   string  `json:"role_title"`
	Status      string  `json:"status"`
	Priority    string  `json:"priority"`
	WorkMode    *string `json:"work_mode"`
	Location    *string `json:"location"`
	Version     int32   `json:"version"`
	DateSaved   *string `json:"date_saved"`
	UpdatedAt   *string `json:"updated_at"`
}

func cmdAppList(a *app, args []string) error {
	fs := flag.NewFlagSet("applications list", flag.ExitOnError)
	status := fs.String("status", "", "filter by status")
	priority := fs.String("priority", "", "filter by priority")
	companyID := fs.String("company_id", "", "filter by company ID")
	search := fs.String("search", "", "search name/location/notes")
	deadlineFrom := fs.String("deadline_from", "", "filter by deadline from (RFC3339)")
	deadlineTo := fs.String("deadline_to", "", "filter by deadline to (RFC3339)")
	fs.Int("limit", 20, "page size")
	fs.Int("offset", 0, "page offset")
	fs.Usage = func() {
		fmt.Println("Usage: track applications list [--status X] [--priority Y] [--search Z] [--limit N] [--offset M]")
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
	if *status != "" {
		q.Set("status", *status)
	}
	if *priority != "" {
		q.Set("priority", *priority)
	}
	if *companyID != "" {
		q.Set("company_id", *companyID)
	}
	if *search != "" {
		q.Set("search", *search)
	}
	if *deadlineFrom != "" {
		q.Set("deadline_from", *deadlineFrom)
	}
	if *deadlineTo != "" {
		q.Set("deadline_to", *deadlineTo)
	}
	req, err := a.req(http.MethodGet, "/api/v1/applications?"+q.Encode(), nil)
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
		Data []appListRow `json:"data"`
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
	for _, app := range envelope.Data {
		rows = append(rows, map[string]any{
			"id":         app.ID,
			"company_id": formatPtr(app.CompanyID),
			"role_title": app.RoleTitle,
			"status":     app.Status,
			"priority":   app.Priority,
			"work_mode":  formatPtr(app.WorkMode),
			"location":   formatPtr(app.Location),
			"version":    app.Version,
			"date_saved": formatPtr(app.DateSaved),
			"updated_at": formatPtr(app.UpdatedAt),
		})
	}
	a.printList(rows, envelope.Meta.Total, envelope.Meta.Page, envelope.Meta.PageSize)
	return nil
}

func cmdAppGet(a *app, args []string) error {
	fs := flag.NewFlagSet("applications get", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Println("Usage: track applications get <application-id>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("application-id is required")
	}
	req, err := a.req(http.MethodGet, "/api/v1/applications/"+fs.Arg(0), nil)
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
		Data map[string]any `json:"data"`
		Meta struct {
			RequestID string `json:"request_id"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	a.printDetail(envelope.Data)
	return nil
}

type appCreateInput struct {
	CompanyID      *string  `json:"company_id,omitempty"`
	RoleTitle      string   `json:"role_title"`
	EmploymentType *string  `json:"employment_type,omitempty"`
	WorkMode       *string  `json:"work_mode,omitempty"`
	Location       *string  `json:"location,omitempty"`
	JobURL         *string  `json:"job_url,omitempty"`
	Source         *string  `json:"source,omitempty"`
	Status         *string  `json:"status,omitempty"`
	Priority       *string  `json:"priority,omitempty"`
	DeadlineAt     *string  `json:"deadline_at,omitempty"`
	AppliedAt      *string  `json:"applied_at,omitempty"`
	NextFollowUpAt *string  `json:"next_follow_up_at,omitempty"`
	ContactName    *string  `json:"contact_name,omitempty"`
	ContactEmail   *string  `json:"contact_email,omitempty"`
	Notes          *string  `json:"notes,omitempty"`
	Tags           []string `json:"tags,omitempty"`
	Metadata       any      `json:"metadata,omitempty"`
}

func cmdAppCreate(a *app, args []string) error {
	fs := flag.NewFlagSet("applications create", flag.ExitOnError)
	roleTitle := fs.String("role_title", "", "job title (required)")
	companyID := fs.String("company_id", "", "company ID")
	status := fs.String("status", "", "application status")
	priority := fs.String("priority", "", "application priority")
	workMode := fs.String("work_mode", "", "work mode")
	location := fs.String("location", "", "location")
	jobURL := fs.String("job_url", "", "job URL")
	notes := fs.String("notes", "", "notes")
	tags := fs.String("tags", "", "comma-separated tags")
	deadlineAt := fs.String("deadline_at", "", "deadline (RFC3339)")
	fs.Usage = func() {
		fmt.Println("Usage: track applications create --role_title <title> [--status X] [--priority Y] [--tags a,b] ...")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *roleTitle == "" {
		return errors.New("--role_title is required")
	}
	in := appCreateInput{
		RoleTitle:   *roleTitle,
		CompanyID:   optStr(*companyID),
		Status:      optStr(*status),
		Priority:    optStr(*priority),
		WorkMode:    optStr(*workMode),
		Location:    optStr(*location),
		JobURL:      optStr(*jobURL),
		Notes:       optStr(*notes),
		DeadlineAt:  optStr(*deadlineAt),
	}
	if *tags != "" {
		for _, t := range strings.Split(*tags, ",") {
			if t = strings.TrimSpace(t); t != "" {
				in.Tags = append(in.Tags, t)
			}
		}
	}
	body, _ := jsonBody(in)
	req, err := a.req(http.MethodPost, "/api/v1/applications", body)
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
		Data map[string]any `json:"data"`
		Meta struct {
			RequestID string `json:"request_id"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	a.printDetail(envelope.Data)
	return nil
}

type appUpdateInput struct {
	RoleTitle      *string  `json:"role_title,omitempty"`
	EmploymentType *string  `json:"employment_type,omitempty"`
	WorkMode       *string  `json:"work_mode,omitempty"`
	Location       *string  `json:"location,omitempty"`
	JobURL         *string  `json:"job_url,omitempty"`
	Source         *string  `json:"source,omitempty"`
	Status         *string  `json:"status,omitempty"`
	Priority       *string  `json:"priority,omitempty"`
	DeadlineAt     *string  `json:"deadline_at,omitempty"`
	AppliedAt      *string  `json:"applied_at,omitempty"`
	NextFollowUpAt *string  `json:"next_follow_up_at,omitempty"`
	ContactName    *string  `json:"contact_name,omitempty"`
	ContactEmail   *string  `json:"contact_email,omitempty"`
	Notes          *string  `json:"notes,omitempty"`
	Tags           []string `json:"tags,omitempty"`
	Metadata       any      `json:"metadata,omitempty"`
}

func cmdAppUpdate(a *app, args []string) error {
	fs := flag.NewFlagSet("applications update", flag.ExitOnError)
	ifMatch := fs.String("if_match", "", "ETag for optimistic concurrency (required)")
	roleTitle := fs.String("role_title", "", "job title")
	status := fs.String("status", "", "application status")
	priority := fs.String("priority", "", "application priority")
	workMode := fs.String("work_mode", "", "work mode")
	location := fs.String("location", "", "location")
	jobURL := fs.String("job_url", "", "job URL")
	notes := fs.String("notes", "", "notes")
	tags := fs.String("tags", "", "comma-separated tags (replaces all)")
	deadlineAt := fs.String("deadline_at", "", "deadline (RFC3339)")
	clearTags := fs.Bool("clear_tags", false, "clear all tags")
	fs.Usage = func() {
		fmt.Println("Usage: track applications update <application-id> --if_match <etag> [--status X] ...")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("application-id is required")
	}
	if *ifMatch == "" {
		return errors.New("--if_match is required")
	}
	in := appUpdateInput{}
	if *roleTitle != "" {
		in.RoleTitle = optStr(*roleTitle)
	}
	if *status != "" {
		in.Status = optStr(*status)
	}
	if *priority != "" {
		in.Priority = optStr(*priority)
	}
	if *workMode != "" {
		in.WorkMode = optStr(*workMode)
	}
	if *location != "" {
		in.Location = optStr(*location)
	}
	if *jobURL != "" {
		in.JobURL = optStr(*jobURL)
	}
	if *notes != "" {
		in.Notes = optStr(*notes)
	}
	if *deadlineAt != "" {
		in.DeadlineAt = optStr(*deadlineAt)
	}
	if *clearTags {
		in.Tags = []string{}
	} else if *tags != "" {
		for _, t := range strings.Split(*tags, ",") {
			if t = strings.TrimSpace(t); t != "" {
				in.Tags = append(in.Tags, t)
			}
		}
	}
	body, _ := jsonBody(in)
	req, err := a.req(http.MethodPatch, "/api/v1/applications/"+fs.Arg(0), body)
	if err != nil {
		return err
	}
	req.Header.Set("If-Match", *ifMatch)
	resp, err := a.do(req)
	if err != nil {
		return err
	}
	data, err := readBody(resp)
	if err != nil {
		return err
	}
	var envelope struct {
		Data map[string]any `json:"data"`
		Meta struct {
			RequestID string `json:"request_id"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	a.printDetail(envelope.Data)
	return nil
}

func cmdAppArchive(a *app, args []string) error {
	fs := flag.NewFlagSet("applications archive", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Println("Usage: track applications archive <application-id>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("application-id is required")
	}
	req, err := a.req(http.MethodDelete, "/api/v1/applications/"+fs.Arg(0), nil)
	if err != nil {
		return err
	}
	resp, err := a.do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	fmt.Println("Application archived.")
	return nil
}

type appEventInput struct {
	EventType   string `json:"event_type"`
	Description string `json:"description"`
	OccurredAt  string `json:"occurred_at,omitempty"`
}

func cmdAppEvents(a *app, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: track applications events <create> [args]")
	}
	switch args[0] {
	case "create":
		return cmdAppEventCreate(a, args[1:])
	default:
		return fmt.Errorf("unknown events subcommand: %s", args[0])
	}
}

func cmdAppEventCreate(a *app, args []string) error {
	fs := flag.NewFlagSet("applications events create", flag.ExitOnError)
	eventType := fs.String("event_type", "", "note_added|follow_up|interview|assessment|other (required)")
	description := fs.String("description", "", "event description (required)")
	occurredAt := fs.String("occurred_at", "", "occurred at (RFC3339, default now)")
	fs.Usage = func() {
		fmt.Println("Usage: track applications events create <application-id> --event_type note_added --description <text> [--occurred_at <rfc3339>]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("application-id is required")
	}
	if *eventType == "" {
		return errors.New("--event_type is required")
	}
	if *description == "" {
		return errors.New("--description is required")
	}
	in := appEventInput{
		EventType:   *eventType,
		Description: *description,
	}
	if *occurredAt != "" {
		in.OccurredAt = *occurredAt
	}
	body, _ := jsonBody(in)
	req, err := a.req(http.MethodPost, "/api/v1/applications/"+fs.Arg(0)+"/events", body)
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
		Data map[string]any `json:"data"`
		Meta struct {
			RequestID string `json:"request_id"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	a.printDetail(envelope.Data)
	return nil
}

func optStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
