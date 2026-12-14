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
		name:        "me",
		description  : "me: get/update your profile",
		run:         cmdMe,
	})
}

func cmdMe(a *app, args []string) error {
	if len(args) == 0 {
		return cmdMeGet(a, nil)
	}
	switch args[0] {
	case "get":
		return cmdMeGet(a, args[1:])
	case "update", "patch":
		return cmdMeUpdate(a, args[1:])
	default:
		return fmt.Errorf("unknown me subcommand: %s", args[0])
	}
}

func cmdMeGet(a *app, args []string) error {
	fs := flag.NewFlagSet("me get", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Println("Usage: track me get")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	req, err := a.req(http.MethodGet, "/api/v1/me", nil)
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

type meUpdateInput struct {
	EmailReminders *bool  `json:"email_reminders,omitempty"`
}

func cmdMeUpdate(a *app, args []string) error {
	fs := flag.NewFlagSet("me update", flag.ExitOnError)
	emailReminders := fs.Bool("email_reminders", false, "enable email reminders")
	noEmailReminders := fs.Bool("no_email_reminders", false, "disable email reminders")
	fs.Usage = func() {
		fmt.Println("Usage: track me update [--email_reminders] [--no_email_reminders]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	in := meUpdateInput{}
	if *emailReminders {
		in.EmailReminders = boolPtr(true)
	}
	if *noEmailReminders {
		in.EmailReminders = boolPtr(false)
	}
	body, _ := jsonBody(in)
	req, err := a.req(http.MethodPatch, "/api/v1/me", body)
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

func boolPtr(b bool) *bool { return &b }
