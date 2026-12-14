package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

func init() {
	register(command{
		name:        "projects",
		description: "projects: list, get, create, update, archive",
		run:         cmdProjects,
	})
}

func cmdProjects(a *app, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: track projects <list|get|create|update|archive> [args]")
	}
	switch args[0] {
	case "list":
		return cmdProjectList(a, args[1:])
	case "get":
		return cmdProjectGet(a, args[1:])
	case "create":
		return cmdProjectCreate(a, args[1:])
	case "update":
		return cmdProjectUpdate(a, args[1:])
	case "archive":
		return cmdProjectArchive(a, args[1:])
	default:
		return fmt.Errorf("unknown projects subcommand: %s", args[0])
	}
}

type projectRow struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Status      string  `json:"status"`
	RepositoryUrl *string `json:"repository_url"`
	LiveUrl     *string `json:"live_url"`
	Version     int32   `json:"version"`
}

func cmdProjectList(a *app, args []string) error {
	fs := flag.NewFlagSet("projects list", flag.ExitOnError)
	status := fs.String("status", "", "filter by status")
	search := fs.String("search", "", "search name")
	fs.Int("limit", 20, "page size")
	fs.Int("offset", 0, "page offset")
	fs.Usage = func() {
		fmt.Println("Usage: track projects list [--status X] [--search Z] [--limit N] [--offset M]")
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
	if *search != "" {
		q.Set("search", *search)
	}
	req, err := a.req(http.MethodGet, "/api/v1/projects?"+q.Encode(), nil)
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
		Data []projectRow `json:"data"`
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
	for _, p := range envelope.Data {
		rows = append(rows, map[string]any{
			"id":           p.ID,
			"name":         p.Name,
			"status":       p.Status,
			"repository_url": formatPtr(p.RepositoryUrl),
			"live_url":     formatPtr(p.LiveUrl),
			"version":      p.Version,
		})
	}
	a.printList(rows, envelope.Meta.Total, envelope.Meta.Page, envelope.Meta.PageSize)
	return nil
}

func cmdProjectGet(a *app, args []string) error {
	fs := flag.NewFlagSet("projects get", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Println("Usage: track projects get <project-id>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("project-id is required")
	}
	req, err := a.req(http.MethodGet, "/api/v1/projects/"+fs.Arg(0), nil)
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

type projectCreateInput struct {
	Name         string  `json:"name"`
	Description  *string `json:"description,omitempty"`
	Status       *string `json:"status,omitempty"`
	RepositoryUrl *string `json:"repository_url,omitempty"`
	LiveUrl      *string `json:"live_url,omitempty"`
	StartedAt    *string `json:"started_at,omitempty"`
	TargetDate   *string `json:"target_date,omitempty"`
	CompletedAt  *string `json:"completed_at,omitempty"`
	Tags         []string `json:"tags,omitempty"`
}

func cmdProjectCreate(a *app, args []string) error {
	fs := flag.NewFlagSet("projects create", flag.ExitOnError)
	name := fs.String("name", "", "project name (required)")
	status := fs.String("status", "", "project status")
	description := fs.String("description", "", "description")
	repositoryURL := fs.String("repository_url", "", "repository URL")
	liveURL := fs.String("live_url", "", "live URL")
	tags := fs.String("tags", "", "comma-separated tags")
	fs.Usage = func() {
		fmt.Println("Usage: track projects create --name <name> [--status X] [--repository_url Y] ...")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *name == "" {
		return errors.New("--name is required")
	}
	in := projectCreateInput{
		Name:         *name,
		Status:       optStr(*status),
		Description:  optStr(*description),
		RepositoryUrl: optStr(*repositoryURL),
		LiveUrl:      optStr(*liveURL),
	}
	if *tags != "" {
		for _, t := range strings.Split(*tags, ",") {
			if t = strings.TrimSpace(t); t != "" {
				in.Tags = append(in.Tags, t)
			}
		}
	}
	body, _ := jsonBody(in)
	req, err := a.req(http.MethodPost, "/api/v1/projects", body)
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

type projectUpdateInput struct {
	Name         *string `json:"name,omitempty"`
	Description  *string `json:"description,omitempty"`
	Status       *string `json:"status,omitempty"`
	RepositoryUrl *string `json:"repository_url,omitempty"`
	LiveUrl      *string `json:"live_url,omitempty"`
	StartedAt    *string `json:"started_at,omitempty"`
	TargetDate   *string `json:"target_date,omitempty"`
	CompletedAt  *string `json:"completed_at,omitempty"`
	Tags         []string `json:"tags,omitempty"`
}

func cmdProjectUpdate(a *app, args []string) error {
	fs := flag.NewFlagSet("projects update", flag.ExitOnError)
	ifMatch := fs.String("if_match", "", "ETag (required)")
	name := fs.String("name", "", "project name")
	status := fs.String("status", "", "project status")
	description := fs.String("description", "", "description")
	repositoryURL := fs.String("repository_url", "", "repository URL")
	liveURL := fs.String("live_url", "", "live URL")
	tags := fs.String("tags", "", "comma-separated tags (replaces all)")
	clearTags := fs.Bool("clear_tags", false, "clear all tags")
	fs.Usage = func() {
		fmt.Println("Usage: track projects update <project-id> --if_match <etag> [--name X] ...")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("project-id is required")
	}
	if *ifMatch == "" {
		return errors.New("--if_match is required")
	}
	in := projectUpdateInput{}
	if *name != "" {
		in.Name = optStr(*name)
	}
	if *status != "" {
		in.Status = optStr(*status)
	}
	if *description != "" {
		in.Description = optStr(*description)
	}
	if *repositoryURL != "" {
		in.RepositoryUrl = optStr(*repositoryURL)
	}
	if *liveURL != "" {
		in.LiveUrl = optStr(*liveURL)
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
	req, err := a.req(http.MethodPatch, "/api/v1/projects/"+fs.Arg(0), body)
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

func cmdProjectArchive(a *app, args []string) error {
	fs := flag.NewFlagSet("projects archive", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Println("Usage: track projects archive <project-id>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("project-id is required")
	}
	req, err := a.req(http.MethodDelete, "/api/v1/projects/"+fs.Arg(0), nil)
	if err != nil {
		return err
	}
	resp, err := a.do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	fmt.Println("Project archived.")
	return nil
}
