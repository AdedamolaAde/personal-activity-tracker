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
		name:        "reminders",
		description: "reminders: list, get, create, acknowledge, cancel",
		run:         cmdReminders,
	})
}

func cmdReminders(a *app, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: track reminders <list|get|create|acknowledge|cancel> [args]")
	}
	switch args[0] {
	case "list":
		return cmdReminderList(a, args[1:])
	case "get":
		return cmdReminderGet(a, args[1:])
	case "create":
		return cmdReminderCreate(a, args[1:])
	case "acknowledge":
		return cmdReminderAcknowledge(a, args[1:])
	case "cancel":
		return cmdReminderCancel(a, args[1:])
	default:
		return fmt.Errorf("unknown reminders subcommand: %s", args[0])
	}
}

type reminderRow struct {
	ID          string  `json:"id"`
	ApplicationID *string `json:"application_id"`
	TaskID      *string `json:"task_id"`
	Channel     string  `json:"channel"`
	Status      string  `json:"status"`
	RemindAt    *string `json:"remind_at"`
	DeliverAfter *string `json:"deliver_after"`
	Attempts    int32   `json:"attempts"`
}

func cmdReminderList(a *app, args []string) error {
	fs := flag.NewFlagSet("reminders list", flag.ExitOnError)
	status := fs.String("status", "", "filter by status")
	channel := fs.String("channel", "", "filter by channel")
	applicationID := fs.String("application_id", "", "filter by application ID")
	taskID := fs.String("task_id", "", "filter by task ID")
	fs.Int("limit", 20, "page size")
	fs.Int("offset", 0, "page offset")
	fs.Usage = func() {
		fmt.Println("Usage: track reminders list [--status X] [--channel Y] [--limit N] [--offset M]")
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
	if *channel != "" {
		q.Set("channel", *channel)
	}
	if *applicationID != "" {
		q.Set("application_id", *applicationID)
	}
	if *taskID != "" {
		q.Set("task_id", *taskID)
	}
	req, err := a.req(http.MethodGet, "/api/v1/reminders?"+q.Encode(), nil)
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
		Data []reminderRow `json:"data"`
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
	for _, r := range envelope.Data {
		rows = append(rows, map[string]any{
			"id":            r.ID,
			"application_id": formatPtr(r.ApplicationID),
			"task_id":       formatPtr(r.TaskID),
			"channel":       r.Channel,
			"status":        r.Status,
			"remind_at":     formatPtr(r.RemindAt),
			"deliver_after": formatPtr(r.DeliverAfter),
			"attempts":      r.Attempts,
		})
	}
	a.printList(rows, envelope.Meta.Total, envelope.Meta.Page, envelope.Meta.PageSize)
	return nil
}

func cmdReminderGet(a *app, args []string) error {
	fs := flag.NewFlagSet("reminders get", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Println("Usage: track reminders get <reminder-id>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("reminder-id is required")
	}
	req, err := a.req(http.MethodGet, "/api/v1/reminders/"+fs.Arg(0), nil)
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

type reminderCreateInput struct {
	TaskID      *string `json:"task_id,omitempty"`
	ApplicationID *string `json:"application_id,omitempty"`
	RemindAt    string  `json:"remind_at"`
	Channel     *string `json:"channel,omitempty"`
	DeliverAfter *string `json:"deliver_after,omitempty"`
}

func cmdReminderCreate(a *app, args []string) error {
	fs := flag.NewFlagSet("reminders create", flag.ExitOnError)
	remindAt := fs.String("remind_at", "", "remind at (RFC3339, required)")
	channel := fs.String("channel", "", "in_app|email")
	taskID := fs.String("task_id", "", "task ID")
	applicationID := fs.String("application_id", "", "application ID")
	deliverAfter := fs.String("deliver_after", "", "deliver after (RFC3339)")
	fs.Usage = func() {
		fmt.Println("Usage: track reminders create --remind_at <rfc3339> [--channel X] [--task_id Y] ...")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *remindAt == "" {
		return errors.New("--remind_at is required")
	}
	in := reminderCreateInput{
		RemindAt: *remindAt,
		Channel:  optStr(*channel),
		TaskID:   optStr(*taskID),
		ApplicationID: optStr(*applicationID),
		DeliverAfter: optStr(*deliverAfter),
	}
	body, _ := jsonBody(in)
	req, err := a.req(http.MethodPost, "/api/v1/reminders", body)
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

func cmdReminderAcknowledge(a *app, args []string) error {
	fs := flag.NewFlagSet("reminders acknowledge", flag.ExitOnError)
	acknowledged := fs.Bool("acknowledged", true, "acknowledged state")
	fs.Usage = func() {
		fmt.Println("Usage: track reminders acknowledge <reminder-id> [--acknowledged]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("reminder-id is required")
	}
	body, _ := jsonBody(map[string]any{"acknowledged": *acknowledged})
	req, err := a.req(http.MethodPatch, "/api/v1/reminders/"+fs.Arg(0), body)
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

func cmdReminderCancel(a *app, args []string) error {
	fs := flag.NewFlagSet("reminders cancel", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Println("Usage: track reminders cancel <reminder-id>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("reminder-id is required")
	}
	req, err := a.req(http.MethodDelete, "/api/v1/reminders/"+fs.Arg(0), nil)
	if err != nil {
		return err
	}
	resp, err := a.do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	fmt.Println("Reminder cancelled.")
	return nil
}
