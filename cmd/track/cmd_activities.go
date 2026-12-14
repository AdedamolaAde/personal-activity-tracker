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
		name:        "activities",
		description: "activities: list, get, create",
		run:         cmdActivities,
	})
}

func cmdActivities(a *app, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: track activities <list|get|create> [args]")
	}
	switch args[0] {
	case "list":
		return cmdActivityList(a, args[1:])
	case "get":
		return cmdActivityGet(a, args[1:])
	case "create":
		return cmdActivityCreate(a, args[1:])
	default:
		return fmt.Errorf("unknown activities subcommand: %s", args[0])
	}
}

func cmdActivityList(a *app, args []string) error {
	fs := flag.NewFlagSet("activities list", flag.ExitOnError)
	fs.Int("limit", 20, "page size")
	fs.Int("offset", 0, "page offset")
	fs.Usage = func() {
		fmt.Println("Usage: track activities list [--limit N] [--offset M]")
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
	req, err := a.req(http.MethodGet, "/api/v1/activities?"+q.Encode(), nil)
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
		Data []map[string]any `json:"data"`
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
	a.printList(envelope.Data, envelope.Meta.Total, envelope.Meta.Page, envelope.Meta.PageSize)
	return nil
}

func cmdActivityGet(a *app, args []string) error {
	fs := flag.NewFlagSet("activities get", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Println("Usage: track activities get <activity-id>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("activity-id is required")
	}
	req, err := a.req(http.MethodGet, "/api/v1/activities/"+fs.Arg(0), nil)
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

type activityCreateInput struct {
	Title           string   `json:"title"`
	Description     *string  `json:"description,omitempty"`
	ActivityType    *string  `json:"activity_type,omitempty"`
	DurationMinutes *int32   `json:"duration_minutes,omitempty"`
	Source          *string  `json:"source,omitempty"`
	OccurredAt      *string  `json:"occurred_at,omitempty"`
	Tags            []string `json:"tags,omitempty"`
}

func cmdActivityCreate(a *app, args []string) error {
	fs := flag.NewFlagSet("activities create", flag.ExitOnError)
	title := fs.String("title", "", "activity title (required)")
	activityType := fs.String("activity_type", "", "activity type")
	description := fs.String("description", "", "description")
	duration := fs.Int("duration_minutes", 0, "duration in minutes")
	occurredAt := fs.String("occurred_at", "", "occurred at (RFC3339)")
	tags := fs.String("tags", "", "comma-separated tags")
	fs.Usage = func() {
		fmt.Println("Usage: track activities create --title <title> [--activity_type X] [--duration_minutes N] ...")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *title == "" {
		return errors.New("--title is required")
	}
	in := activityCreateInput{Title: *title}
	if *activityType != "" {
		in.ActivityType = optStr(*activityType)
	}
	if *description != "" {
		in.Description = optStr(*description)
	}
	if *duration != 0 {
		d := int32(*duration)
		in.DurationMinutes = &d
	}
	if *occurredAt != "" {
		in.OccurredAt = optStr(*occurredAt)
	}
	if *tags != "" {
		for _, t := range strings.Split(*tags, ",") {
			if t = strings.TrimSpace(t); t != "" {
				in.Tags = append(in.Tags, t)
			}
		}
	}
	body, _ := jsonBody(in)
	req, err := a.req(http.MethodPost, "/api/v1/activities", body)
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
