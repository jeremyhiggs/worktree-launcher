package main

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	launcher "worktree-launcher"
	"worktree-launcher/apps/herdr"
	"worktree-launcher/apps/rex"
	"worktree-launcher/packages/worktree"
)

//go:embed help.md
var launchHelp string

//go:embed register-help.md
var registrationHelp string

var help = registrationHelp + "\n" + launchHelp

//go:embed skill.md
var skill string

//go:embed third-party-notices.txt
var thirdPartyNotices string

const targetExamples = "herdr:SESSION, herdr:/path/to/core.sock, or rex:unix:///path/to/rex.sock"

func run(args []string) (any, bool, error) {
	if len(args) > 0 && args[0] == "rex-plugin-info" {
		rexPath := ""
		if len(args) == 3 && args[1] == "--rex" && args[2] != "" {
			rexPath = args[2]
		} else if len(args) != 1 {
			return nil, true, errors.New("Usage: worktree-launcher rex-plugin-info [--rex FILE]")
		}
		info, err := rex.PluginInfo(rexPath)
		return info, true, err
	}
	if len(args) > 0 && args[0] == "register" {
		if len(args) == 1 || args[1] == "--help" || args[1] == "-h" {
			fmt.Print(registrationHelp)
			return nil, false, nil
		}
		switch args[1] {
		case "herdr":
			return nil, false, herdr.Register(args[2:])
		case "rex":
			return nil, false, rex.Register(args[2:])
		default:
			return nil, false, errors.New("Choose herdr or rex. Run worktree-launcher register --help.")
		}
	}
	values := map[string]string{}
	flags := map[string]bool{}
	positionals := []string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "--") {
			key, value, has := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
			switch key {
			case "help", "skill", "version", "licenses", "json", "attach", "dry-run":
				if has {
					return nil, false, fmt.Errorf("Option --%s takes no value", key)
				}
				flags[key] = true
			case "checkout", "base", "execute", "request", "fetch", "prompt", "target":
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
		fmt.Printf("worktree-launcher %s\n", launcher.Version())
		return nil, false, nil
	}
	if flags["licenses"] {
		fmt.Print(thirdPartyNotices)
		return nil, false, nil
	}
	if len(positionals) > 0 && (positionals[0] == "rex-api" || positionals[0] == "rex-match-repositories") {
		if len(positionals) != 1 || len(values) != 1 || values["request"] != "-" || len(flags) != 0 {
			return nil, true, fmt.Errorf("Usage: worktree-launcher %s --request -", positionals[0])
		}
		if positionals[0] == "rex-match-repositories" {
			result, err := rex.RepositoryMatches(os.Stdin)
			return result, true, err
		}
		result, err := rex.API(os.Stdin)
		return result, true, err
	}
	isAPI := len(positionals) > 0 && positionals[0] == "api"
	if isAPI {
		if _, supplied := values["target"]; supplied {
			return nil, true, errors.New("--target applies only to terminal commands.")
		}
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
	jsonOutput := flags["json"]
	if len(positionals) > 0 && positionals[0] != "new" && positionals[0] != "open" {
		return nil, jsonOutput, errors.New("Choose new or open. Run worktree-launcher --help for usage.")
	}
	reader := bufio.NewReader(os.Stdin)
	target, supplied := values["target"]
	if !supplied {
		useHerdr := os.Getenv("HC_SOCKET") != "" || os.Getenv("HC_SESSION") != ""
		block := os.Getenv("REX_BLOCK")
		if useHerdr && block == "" {
			return herdr.Run(values, flags, positionals, help, reader)
		}
		if !useHerdr && block != "" {
			return rex.Run(values, flags, positionals, block, "")
		}
		reason := "No Herdr or Rex context was detected."
		if useHerdr {
			reason = "Both Herdr and Rex contexts are set."
		}
		missing := worktree.Fail("context_missing", reason, "Supply --target with "+targetExamples+". For first-time setup, run worktree-launcher register --help.")
		if jsonOutput || !herdr.IsTerminal(os.Stdin) {
			return nil, jsonOutput, missing
		}
		fmt.Fprintln(os.Stderr, reason)
		fmt.Fprintln(os.Stderr, "For first-time setup, run worktree-launcher register --help.")
		fmt.Fprintf(os.Stderr, "Launch target (%s): ", targetExamples)
		line, err := reader.ReadString('\n')
		target = strings.TrimSpace(line)
		if err != nil || target == "" {
			return nil, jsonOutput, missing
		}
	}
	backend, address, _ := strings.Cut(target, ":")
	switch backend {
	case "herdr":
		if err := herdr.SelectCore(address); err != nil {
			return nil, jsonOutput, err
		}
		return herdr.Run(values, flags, positionals, help, reader)
	case "rex":
		return rex.Run(values, flags, positionals, "", address)
	default:
		return nil, jsonOutput, errors.New("Use --target with " + targetExamples + ".")
	}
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
