package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
)

func init() {
	register(command{
		name:        "insights",
		description: "insights: funnel, heatmap, time-in-stage, streaks",
		run:         cmdInsights,
	})
}

func cmdInsights(a *app, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: track insights <funnel|heatmap|time-in-stage|streaks> [args]")
	}
	switch args[0] {
	case "funnel":
		return cmdInsightsFunnel(a, args[1:])
	case "heatmap":
		return cmdInsightsHeatmap(a, args[1:])
	case "time-in-stage":
		return cmdInsightsTimeInStage(a, args[1:])
	case "streaks":
		return cmdInsightsStreaks(a, args[1:])
	default:
		return fmt.Errorf("unknown insights subcommand: %s", args[0])
	}
}

func cmdInsightsFunnel(a *app, args []string) error {
	fs := flag.NewFlagSet("insights funnel", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Println("Usage: track insights funnel")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	req, err := a.req(http.MethodGet, "/api/v1/insights/funnel", nil)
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
		Data struct {
			Entries []map[string]any `json:"entries"`
			Total   int64            `json:"total"`
		} `json:"data"`
		Meta struct {
			RequestID string `json:"request_id"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	if a.outputJSON {
		fmt.Println(string(data))
		return nil
	}
	if len(envelope.Data.Entries) == 0 {
		fmt.Println("(no applications)")
		return nil
	}
	// Collect keys.
	keys := []string{"status", "count"}
	for i, k := range keys {
		if i > 0 {
			fmt.Print("\t")
		}
		fmt.Print(k)
	}
	fmt.Println()
	for _, e := range envelope.Data.Entries {
		for i, k := range keys {
			if i > 0 {
				fmt.Print("\t")
			}
			fmt.Print(formatValue(e[k]))
		}
		fmt.Println()
	}
	fmt.Printf("\ntotal=%d\n", envelope.Data.Total)
	return nil
}

func cmdInsightsHeatmap(a *app, args []string) error {
	fs := flag.NewFlagSet("insights heatmap", flag.ExitOnError)
	from := fs.String("from", "", "start date (RFC3339, required)")
	to := fs.String("to", "", "end date (RFC3339, required)")
	fs.Usage = func() {
		fmt.Println("Usage: track insights heatmap --from <rfc3339> --to <rfc3339>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *from == "" || *to == "" {
		return errors.New("--from and --to are required")
	}
	q := url.Values{}
	q.Set("from", *from)
	q.Set("to", *to)
	req, err := a.req(http.MethodGet, "/api/v1/insights/heatmap?"+q.Encode(), nil)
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
		Data struct {
			From    string              `json:"from"`
			To      string              `json:"to"`
			Entries []map[string]any    `json:"entries"`
		} `json:"data"`
		Meta struct {
			RequestID string `json:"request_id"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	if a.outputJSON {
		fmt.Println(string(data))
		return nil
	}
	if len(envelope.Data.Entries) == 0 {
		fmt.Println("(no activity)")
		return nil
	}
	keys := []string{"day", "activity_count"}
	for i, k := range keys {
		if i > 0 {
			fmt.Print("\t")
		}
		fmt.Print(k)
	}
	fmt.Println()
	for _, e := range envelope.Data.Entries {
		for i, k := range keys {
			if i > 0 {
				fmt.Print("\t")
			}
			fmt.Print(formatValue(e[k]))
		}
		fmt.Println()
	}
	return nil
}

func cmdInsightsTimeInStage(a *app, args []string) error {
	fs := flag.NewFlagSet("insights time-in-stage", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Println("Usage: track insights time-in-stage")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	req, err := a.req(http.MethodGet, "/api/v1/insights/time-in-stage", nil)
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
		Data struct {
			Entries []map[string]any `json:"entries"`
		} `json:"data"`
		Meta struct {
			RequestID string `json:"request_id"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	if a.outputJSON {
		fmt.Println(string(data))
		return nil
	}
	if len(envelope.Data.Entries) == 0 {
		fmt.Println("(no status transitions)")
		return nil
	}
	keys := []string{"status", "transitions", "avg_days"}
	for i, k := range keys {
		if i > 0 {
			fmt.Print("\t")
		}
		fmt.Print(k)
	}
	fmt.Println()
	for _, e := range envelope.Data.Entries {
		for i, k := range keys {
			if i > 0 {
				fmt.Print("\t")
			}
			fmt.Print(formatValue(e[k]))
		}
		fmt.Println()
	}
	return nil
}

func cmdInsightsStreaks(a *app, args []string) error {
	fs := flag.NewFlagSet("insights streaks", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Println("Usage: track insights streaks")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	req, err := a.req(http.MethodGet, "/api/v1/insights/streaks", nil)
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
		Data struct {
			Entries []map[string]any `json:"entries"`
		} `json:"data"`
		Meta struct {
			RequestID string `json:"request_id"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	if a.outputJSON {
		fmt.Println(string(data))
		return nil
	}
	if len(envelope.Data.Entries) == 0 {
		fmt.Println("(no streaks)")
		return nil
	}
	keys := []string{"length", "start_date", "end_date"}
	for i, k := range keys {
		if i > 0 {
			fmt.Print("\t")
		}
		fmt.Print(k)
	}
	fmt.Println()
	for _, e := range envelope.Data.Entries {
		for i, k := range keys {
			if i > 0 {
				fmt.Print("\t")
			}
			fmt.Print(formatValue(e[k]))
		}
		fmt.Println()
	}
	return nil
}
