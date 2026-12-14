package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
)

// command is a single CLI subcommand.
type command struct {
	name        string
	description string
	run         func(app *app, args []string) error
}

// app.run dispatches to the registered subcommand.
func (a *app) run(args []string) error {
	if len(args) == 0 {
		return a.printHelp()
	}

	name := args[0]
	rest := args[1:]

	for name == "-" || strings.HasPrefix(name, "-") {
		// Handle global flags before the subcommand.
		switch name {
		case "--help", "-h":
			return a.printHelp()
		case "--version", "-v":
			fmt.Println("track version 0.1.0")
			return nil
		case "--url":
			if len(rest) == 0 {
				return errors.New("--url requires a value")
			}
			a.baseURL = rest[0]
			rest = rest[1:]
		case "--token":
			if len(rest) == 0 {
				return errors.New("--token requires a value")
			}
			a.token = rest[0]
			rest = rest[1:]
		case "--json":
			a.outputJSON = true
		case "--verbose":
			a.verbose = true
		default:
			return fmt.Errorf("unknown flag: %s", name)
		}
		if len(rest) == 0 {
			return a.printHelp()
		}
		name = rest[0]
		rest = rest[1:]
	}

	for _, cmd := range commands {
		if cmd.name == name {
			return cmd.run(a, rest)
		}
	}

	return fmt.Errorf("unknown command: %s\n\n%s", name, a.printHelpStr())
}

func (a *app) printHelp() error {
	fmt.Print(a.printHelpStr())
	return nil
}

func (a *app) printHelpStr() string {
	var sb strings.Builder
	sb.WriteString("track - Personal Activity Tracker CLI\n\n")
	sb.WriteString("Usage:\n")
	sb.WriteString("  track [--url <base>] [--token <token>] [--json] <command> [args]\n\n")
	sb.WriteString("Global flags:\n")
	sb.WriteString("  --url <base>    API base URL (default: $TRACKER_API_URL or http://localhost:8080)\n")
	sb.WriteString("  --token <tok>   Bearer token (default: $TRACKER_TOKEN)\n")
	sb.WriteString("  --json          Emit JSON output\n")
	sb.WriteString("  --help, -h      Show this help\n\n")
	sb.WriteString("Commands:\n")
	for _, cmd := range commands {
		sb.WriteString(fmt.Sprintf("  %-22s %s\n", cmd.name, cmd.description))
	}
	sb.WriteString("\nRun 'track <command> --help' for command-specific help.\n")
	sb.WriteString("\nEnvironment:\n")
	sb.WriteString("  TRACKER_API_URL        API base URL\n")
	sb.WriteString("  TRACKER_TOKEN          Bearer token for authentication\n")
	sb.WriteString("  COOKIE_SECURE          Set to true for Secure session cookies\n")
	return sb.String()
}

var commands []command

func register(cmd command) {
	commands = append(commands, cmd)
}
