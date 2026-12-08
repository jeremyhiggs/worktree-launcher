//go:build rex_gui

package main

import (
	"encoding/json"
	"fmt"
	"os"

	"worktree-launcher/apps/rex"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 && args[0] == "--check" {
		return nil
	}
	if len(args) != 3 || args[0] != "rex-panel" || args[1] != "--request" {
		return fmt.Errorf("Usage: WorktreeLauncherPanel rex-panel --request '<JSON>'")
	}
	var options rex.PanelOptions
	if err := json.Unmarshal([]byte(args[2]), &options); err != nil {
		return fmt.Errorf("Invalid Rex panel options: %w", err)
	}
	return runRexPanel(options)
}
