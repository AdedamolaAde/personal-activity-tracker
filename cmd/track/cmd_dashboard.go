package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/url"
)

func init() {
	register(command{
		name:        "dashboard",
		description: "dashboard: your dashboard read model",
		run:         cmdDashboard,
	})
	register(command{
		name:        "agenda",
		description: "agenda: your combined agenda",
		run:         cmdAgenda,
	})
}

func cmdDashboard(a *app, args []string) error {
	fs := flag.NewFlagSet("dashboard", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Println("Usage: track dashboard")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	req, err := a.req(http.MethodGet, "/api/v1/dashboard", nil)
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
	if a.outputJSON {
		fmt.Println(string(data))
		return nil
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
	dataMap := envelope.Data
	// Print summary.
	if summary, ok := dataMap["summary"].(map[string]any); ok {
		fmt.Println("=== Dashboard Summary ===")
		for k, v := range summary {
			fmt.Printf("  %s: %s\n", k, formatValue(v))
		}
		fmt.Println()
	}
	// Print upcoming reminders.
	if reminders, ok := dataMap["upcoming_reminders"].([]any); ok && len(reminders) > 0 {
		fmt.Println("=== Upcoming Reminders ===")
		for _, r := range reminders {
			if m, ok := r.(map[string]any); ok {
				fmt.Printf("  %s: %s (status=%s)\n", formatValue(m["title"]), formatValue(m["remind_at"]), formatValue(m["status"]))
			}
		}
		fmt.Println()
	}
	// Print recent activities.
	if activities, ok := dataMap["recent_activities"].([]any); ok && len(activities) > 0 {
		fmt.Println("=== Recent Activities ===")
		for _, act := range activities {
			if m, ok := act.(map[string]any); ok {
				fmt.Printf("  %s: %s (occurred_at=%s)\n", formatValue(m["title"]), formatValue(m["description"]), formatValue(m["occurred_at"]))
			}
		}
	}
	return nil
}

func cmdAgenda(a *app, args []string) error {
	fs := flag.NewFlagSet("agenda", flag.ExitOnError)
	from := fs.String("from", "", "from date (RFC3339)")
	to := fs.String("to", "", "to date (RFC3339)")
	limit := fs.Int("limit", 20, "page size")
	_ = limit
	offset := fs.Int("offset", 0, "page offset")
	_ = offset
	fs.Usage = func() {
		fmt.Println("Usage: track agenda [--from <rfc3339>] [--to <rfc3339>] [--limit N] [--offset M]")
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
	if *from != "" {
		q.Set("from", *from)
	}
	if *to != "" {
		q.Set("to", *to)
	}
	req, err := a.req(http.MethodGet, "/api/v1/agenda?"+q.Encode(), nil)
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
	if a.outputJSON {
		fmt.Println(string(data))
		return nil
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
