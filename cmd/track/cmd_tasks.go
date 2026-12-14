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
		name:        "tasks",
		description: "tasks: list, get, create, update, archive",
		run:         cmdTasks,
	})
}

func cmdTasks(a *app, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: track tasks <list|get|create|update|archive> [args]")
	}
	switch args[0] {
	case "list":
		return cmdTaskList(a, args[1:])
	case "get":
		return cmdTaskGet(a, args[1:])
	case "create":
		return cmdTaskCreate(a, args[1:])
	case "update":
		return cmdTaskUpdate(a, args[1:])
	case "archive":
		return cmdTaskArchive(a, args[1:])
	default:
		return fmt.Errorf("unknown tasks subcommand: %s", args[0])
	}
}

type taskRow struct {
	ID          string  `json:"id"`
	ProjectID   *string `json:"project_id"`
	ApplicationID *string `json:"application_id"`
	Title       string  `json:"title"`
	Status      string  `json:"status"`
	Priority    string  `json:"priority"`
	DueAt       *string `json:"due_at"`
	Version     int32   `json:"version"`
}

func cmdTaskList(a *app, args []string) error {
	fs := flag.NewFlagSet("tasks list", flag.ExitOnError)
	status := fs.String("status", "", "filter by status")
	priority := fs.String("priority", "", "filter by priority")
	projectID := fs.String("project_id", "", "filter by project ID")
	applicationID := fs.String("application_id", "", "filter by application ID")
	fs.Int("limit", 20, "page size")
	fs.Int("offset", 0, "page offset")
	fs.Usage = func() {
		fmt.Println("Usage: track tasks list [--status X] [--priority Y] [--limit N] [--offset M]")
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
	if *projectID != "" {
		q.Set("project_id", *projectID)
	}
	if *applicationID != "" {
		q.Set("application_id", *applicationID)
	}
	req, err := a.req(http.MethodGet, "/api/v1/tasks?"+q.Encode(), nil)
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
		Data []taskRow `json:"data"`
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
			"id":            t.ID,
			"project_id":    formatPtr(t.ProjectID),
			"application_id": formatPtr(t.ApplicationID),
			"title":         t.Title,
			"status":        t.Status,
			"priority":      t.Priority,
			"due_at":        formatPtr(t.DueAt),
			"version":       t.Version,
		})
	}
	a.printList(rows, envelope.Meta.Total, envelope.Meta.Page, envelope.Meta.PageSize)
	return nil
}

func cmdTaskGet(a *app, args []string) error {
	fs := flag.NewFlagSet("tasks get", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Println("Usage: track tasks get <task-id>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("task-id is required")
	}
	req, err := a.req(http.MethodGet, "/api/v1/tasks/"+fs.Arg(0), nil)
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
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	a.printDetail(envelope.Data)
	return nil
}

type taskCreateInput struct {
	ProjectID   *string `json:"project_id,omitempty"`
	ApplicationID *string `json:"application_id,omitempty"`
	Title       string  `json:"title"`
	Description *string `json:"description,omitempty"`
	Status      *string `json:"status,omitempty"`
	Priority    *string `json:"priority,omitempty"`
	DueAt       *string `json:"due_at,omitempty"`
}

func cmdTaskCreate(a *app, args []string) error {
	fs := flag.NewFlagSet("tasks create", flag.ExitOnError)
	title := fs.String("title", "", "task title (required)")
	projectID := fs.String("project_id", "", "project ID")
	applicationID := fs.String("application_id", "", "application ID")
	status := fs.String("status", "", "task status")
	priority := fs.String("priority", "", "task priority")
	dueAt := fs.String("due_at", "", "due date (RFC3339)")
	description := fs.String("description", "", "description")
	fs.Usage = func() {
		fmt.Println("Usage: track tasks create --title <title> [--status X] [--priority Y] [--due_at <rfc3339>]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *title == "" {
		return errors.New("--title is required")
	}
	in := taskCreateInput{
		Title:         *title,
		ProjectID:     optStr(*projectID),
		ApplicationID: optStr(*applicationID),
		Status:        optStr(*status),
		Priority:      optStr(*priority),
		DueAt:         optStr(*dueAt),
		Description:   optStr(*description),
	}
	body, _ := jsonBody(in)
	req, err := a.req(http.MethodPost, "/api/v1/tasks", body)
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
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	a.printDetail(envelope.Data)
	return nil
}

type taskUpdateInput struct {
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
	Status      *string `json:"status,omitempty"`
	Priority    *string `json:"priority,omitempty"`
	DueAt       *string `json:"due_at,omitempty"`
	ProjectID   *string `json:"project_id,omitempty"`
	ApplicationID *string `json:"application_id,omitempty"`
}

func cmdTaskUpdate(a *app, args []string) error {
	fs := flag.NewFlagSet("tasks update", flag.ExitOnError)
	ifMatch := fs.String("if_match", "", "ETag (required)")
	title := fs.String("title", "", "task title")
	status := fs.String("status", "", "task status")
	priority := fs.String("priority", "", "task priority")
	dueAt := fs.String("due_at", "", "due date (RFC3339)")
	description := fs.String("description", "", "description")
	clearDue := fs.Bool("clear_due", false, "clear due date")
	fs.Usage = func() {
		fmt.Println("Usage: track tasks update <task-id> --if_match <etag> [--status X] ...")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("task-id is required")
	}
	if *ifMatch == "" {
		return errors.New("--if_match is required")
	}
	in := taskUpdateInput{}
	if *title != "" {
		in.Title = optStr(*title)
	}
	if *status != "" {
		in.Status = optStr(*status)
	}
	if *priority != "" {
		in.Priority = optStr(*priority)
	}
	if *description != "" {
		in.Description = optStr(*description)
	}
	if *clearDue {
		in.DueAt = nil
	} else if *dueAt != "" {
		in.DueAt = optStr(*dueAt)
	}
	body, _ := jsonBody(in)
	req, err := a.req(http.MethodPatch, "/api/v1/tasks/"+fs.Arg(0), body)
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
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	a.printDetail(envelope.Data)
	return nil
}

func cmdTaskArchive(a *app, args []string) error {
	fs := flag.NewFlagSet("tasks archive", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Println("Usage: track tasks archive <task-id>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("task-id is required")
	}
	req, err := a.req(http.MethodDelete, "/api/v1/tasks/"+fs.Arg(0), nil)
	if err != nil {
		return err
	}
	resp, err := a.do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	fmt.Println("Task archived.")
	return nil
}
