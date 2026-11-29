package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	launcher "worktree-launcher"
	"worktree-launcher/apps/herdr"
	"worktree-launcher/apps/rex"
	"worktree-launcher/packages/worktree"
)

//go:embed help.txt
var help string

//go:embed skill.md
var skill string

func run(args []string) (any, bool, error) {
	values := map[string]string{}
	flags := map[string]bool{}
	positionals := []string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "--") {
			key, value, has := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
			switch key {
			case "help", "skill", "version", "json", "attach", "dry-run":
				if has {
					return nil, false, fmt.Errorf("Option --%s takes no value", key)
				}
				flags[key] = true
			case "checkout", "base", "execute", "request", "fetch", "prompt":
				if !has {
					i++
					if i >= len(args) {
						return nil, false, fmt.Errorf("Missing value for --%s", key)
					}
					value = args[i]
				}
				values[key] = value
			default:
				return nil, false, fmt.Errorf("Unknown option: --%s", key)
			}
		} else if arg == "-h" {
			flags["help"] = true
		} else if strings.HasPrefix(arg, "-") {
			return nil, false, fmt.Errorf("Unknown option: %s", arg)
		} else {
			positionals = append(positionals, arg)
		}
	}
	if flags["help"] {
		fmt.Print(help)
		return nil, false, nil
	}
	if flags["skill"] {
		fmt.Print(skill)
		return nil, false, nil
	}
	if flags["version"] {
		name := "worktree-launcher"
		if filepath.Base(os.Args[0]) == "herdr-worktree-launcher" {
			name = "herdr-worktree-launcher"
		}
		fmt.Printf("%s %s\n", name, launcher.Version())
		return nil, false, nil
	}
	if len(positionals) == 1 && positionals[0] == "rex-panel" && len(values) == 1 && len(flags) == 0 {
		return nil, false, rex.RunPanel([]byte(values["request"]))
	}
	if len(positionals) > 0 && positionals[0] == "rex-api" {
		if len(positionals) != 1 || len(values) != 1 || values["request"] != "-" || len(flags) != 0 {
			return nil, true, errors.New("Usage: worktree-launcher rex-api --request -")
		}
		result, err := rex.API(os.Stdin)
		return result, true, err
	}
	isAPI := len(positionals) > 0 && positionals[0] == "api"
	if isAPI {
		if _, ok := values["prompt"]; ok {
			return nil, true, errors.New("For API requests, set request.launch.prompt instead of --prompt.")
		}
		if flags["dry-run"] {
			return nil, true, errors.New("--dry-run applies only to new and open commands, not API operations.")
		}
		if _, ok := values["fetch"]; ok {
			return nil, true, errors.New("For API requests, use the fetch operation before prepare/create.")
		}
		if len(positionals) != 1 || values["request"] == "" {
			return nil, true, errors.New("Usage: worktree-launcher api --request '<JSON>'")
		}
		var in worktree.Input
		if err := json.Unmarshal([]byte(values["request"]), &in); err != nil {
			return nil, true, err
		}
		result, err := herdr.API(in)
		return result, true, err
	}
	return herdr.Run(values, flags, positionals, help)
}

func main() {
	result, jsonOutput, err := run(os.Args[1:])
	if err != nil {
		var detail *worktree.Failure
		if !errors.As(err, &detail) {
			detail = &worktree.Failure{Kind: "operation_failed", Message: err.Error()}
		} else {
			detail = &worktree.Failure{Kind: detail.Kind, Message: err.Error(), Hint: detail.Hint}
		}
		if jsonOutput || len(os.Args) > 1 && os.Args[1] == "api" {
			_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"error": detail})
		}
		fmt.Fprintln(os.Stderr, detail.Message)
		if detail.Hint != "" {
			fmt.Fprintln(os.Stderr, detail.Hint)
		}
		os.Exit(1)
	}
	if jsonOutput {
		_ = json.NewEncoder(os.Stdout).Encode(result)
	}
}
