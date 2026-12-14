// Command track is the command-line client for the Personal Activity Tracker API.
//
// It authenticates either with a personal access token (Bearer auth) or with a
// session obtained via `track auth login` (cookie + CSRF). Configuration is read
// from environment variables and an optional config file at
// $HOME/.tracker/config.json. Session state is stored at
// $HOME/.tracker/state.json.
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	app := newApp()
	if err := app.run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "track:", err)
		os.Exit(1)
	}
}
