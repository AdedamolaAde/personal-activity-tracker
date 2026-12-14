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
		name:        "companies",
		description: "companies: list, get, create, update, archive",
		run:         cmdCompanies,
	})
}

func cmdCompanies(a *app, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: track companies <list|get|create|update|archive> [args]")
	}
	switch args[0] {
	case "list":
		return cmdCompanyList(a, args[1:])
	case "get":
		return cmdCompanyGet(a, args[1:])
	case "create":
		return cmdCompanyCreate(a, args[1:])
	case "update":
		return cmdCompanyUpdate(a, args[1:])
	case "archive":
		return cmdCompanyArchive(a, args[1:])
	default:
		return fmt.Errorf("unknown companies subcommand: %s", args[0])
	}
}

type companyRow struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	WatchStatus string  `json:"watch_status"`
	Industry    *string `json:"industry"`
	Location    *string `json:"location"`
	Version     int32   `json:"version"`
}

func cmdCompanyList(a *app, args []string) error {
	fs := flag.NewFlagSet("companies list", flag.ExitOnError)
	watchStatus := fs.String("watch_status", "", "filter by watch status")
	search := fs.String("search", "", "search name")
	tag := fs.String("tag", "", "filter by tag")
	fs.Int("limit", 20, "page size")
	fs.Int("offset", 0, "page offset")
	fs.Usage = func() {
		fmt.Println("Usage: track companies list [--watch_status X] [--search Z] [--tag T] [--limit N] [--offset M]")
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
	if *watchStatus != "" {
		q.Set("watch_status", *watchStatus)
	}
	if *search != "" {
		q.Set("search", *search)
	}
	if *tag != "" {
		q.Set("tag", *tag)
	}
	req, err := a.req(http.MethodGet, "/api/v1/companies?"+q.Encode(), nil)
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
		Data []companyRow `json:"data"`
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
	for _, c := range envelope.Data {
		rows = append(rows, map[string]any{
			"id":           c.ID,
			"name":         c.Name,
			"watch_status": c.WatchStatus,
			"industry":     formatPtr(c.Industry),
			"location":     formatPtr(c.Location),
			"version":      c.Version,
		})
	}
	a.printList(rows, envelope.Meta.Total, envelope.Meta.Page, envelope.Meta.PageSize)
	return nil
}

func cmdCompanyGet(a *app, args []string) error {
	fs := flag.NewFlagSet("companies get", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Println("Usage: track companies get <company-id>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("company-id is required")
	}
	req, err := a.req(http.MethodGet, "/api/v1/companies/"+fs.Arg(0), nil)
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

type companyCreateInput struct {
	Name        string  `json:"name"`
	WebsiteURL  *string `json:"website_url,omitempty"`
	CareersURL  *string `json:"careers_url,omitempty"`
	LinkedInURL *string `json:"linkedin_url,omitempty"`
	Industry    *string `json:"industry,omitempty"`
	Location    *string `json:"location,omitempty"`
	Notes       *string `json:"notes,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	WatchStatus *string `json:"watch_status,omitempty"`
}

func cmdCompanyCreate(a *app, args []string) error {
	fs := flag.NewFlagSet("companies create", flag.ExitOnError)
	name := fs.String("name", "", "company name (required)")
	watchStatus := fs.String("watch_status", "", "watch status")
	industry := fs.String("industry", "", "industry")
	location := fs.String("location", "", "location")
	websiteURL := fs.String("website_url", "", "website URL")
	tags := fs.String("tags", "", "comma-separated tags")
	notes := fs.String("notes", "", "notes")
	fs.Usage = func() {
		fmt.Println("Usage: track companies create --name <name> [--watch_status X] [--industry Y] ...")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *name == "" {
		return errors.New("--name is required")
	}
	in := companyCreateInput{
		Name:        *name,
		WatchStatus: optStr(*watchStatus),
		Industry:    optStr(*industry),
		Location:    optStr(*location),
		WebsiteURL: optStr(*websiteURL),
		Notes:       optStr(*notes),
	}
	if *tags != "" {
		for _, t := range strings.Split(*tags, ",") {
			if t = strings.TrimSpace(t); t != "" {
				in.Tags = append(in.Tags, t)
			}
		}
	}
	body, _ := jsonBody(in)
	req, err := a.req(http.MethodPost, "/api/v1/companies", body)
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

type companyUpdateInput struct {
	Name        *string `json:"name,omitempty"`
	WebsiteURL  *string `json:"website_url,omitempty"`
	CareersURL  *string `json:"careers_url,omitempty"`
	LinkedInURL *string `json:"linkedin_url,omitempty"`
	Industry    *string `json:"industry,omitempty"`
	Location    *string `json:"location,omitempty"`
	Notes       *string `json:"notes,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	WatchStatus *string `json:"watch_status,omitempty"`
}

func cmdCompanyUpdate(a *app, args []string) error {
	fs := flag.NewFlagSet("companies update", flag.ExitOnError)
	ifMatch := fs.String("if_match", "", "ETag (required)")
	name := fs.String("name", "", "company name")
	watchStatus := fs.String("watch_status", "", "watch status")
	industry := fs.String("industry", "", "industry")
	location := fs.String("location", "", "location")
	websiteURL := fs.String("website_url", "", "website URL")
	tags := fs.String("tags", "", "comma-separated tags (replaces all)")
	clearTags := fs.Bool("clear_tags", false, "clear all tags")
	notes := fs.String("notes", "", "notes")
	fs.Usage = func() {
		fmt.Println("Usage: track companies update <company-id> --if_match <etag> [--name X] ...")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("company-id is required")
	}
	if *ifMatch == "" {
		return errors.New("--if_match is required")
	}
	in := companyUpdateInput{}
	if *name != "" {
		in.Name = optStr(*name)
	}
	if *watchStatus != "" {
		in.WatchStatus = optStr(*watchStatus)
	}
	if *industry != "" {
		in.Industry = optStr(*industry)
	}
	if *location != "" {
		in.Location = optStr(*location)
	}
	if *websiteURL != "" {
		in.WebsiteURL = optStr(*websiteURL)
	}
	if *notes != "" {
		in.Notes = optStr(*notes)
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
	req, err := a.req(http.MethodPatch, "/api/v1/companies/"+fs.Arg(0), body)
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

func cmdCompanyArchive(a *app, args []string) error {
	fs := flag.NewFlagSet("companies archive", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Println("Usage: track companies archive <company-id>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("company-id is required")
	}
	req, err := a.req(http.MethodDelete, "/api/v1/companies/"+fs.Arg(0), nil)
	if err != nil {
		return err
	}
	resp, err := a.do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	fmt.Println("Company archived.")
	return nil
}
