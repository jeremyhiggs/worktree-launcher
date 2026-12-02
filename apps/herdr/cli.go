package herdr

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"worktree-launcher/packages/worktree"
)

func SelectCore(target string) error {
	if target == "" || !filepath.IsAbs(target) && strings.Contains(target, "/") {
		return errors.New("Use --target herdr:SESSION or herdr:/path/to/core.sock.")
	}
	selected, other := "HC_SESSION", "HC_SOCKET"
	if filepath.IsAbs(target) {
		selected, other = other, selected
	}
	if err := os.Unsetenv(other); err != nil {
		return err
	}
	return os.Setenv(selected, target)
}

func IsTerminal(file *os.File) bool {
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func Run(values map[string]string, flags map[string]bool, positionals []string, help string, reader *bufio.Reader) (any, bool, error) {
	jsonOutput := flags["json"]
	if flags["attach"] && (jsonOutput || !IsTerminal(os.Stdin)) {
		return nil, jsonOutput, errors.New("--attach requires an interactive terminal without --json.")
	}
	interactive := len(positionals) == 0 && IsTerminal(os.Stdin) && !jsonOutput
	if _, supplied := values["prompt"]; supplied && (values["execute"] == "shell" || values["execute"] == "" && !interactive) {
		return nil, jsonOutput, errors.New("--prompt requires an agent selected with --execute.")
	}
	if len(positionals) > 2 || len(positionals) == 0 && !interactive {
		return nil, jsonOutput, errors.New(help)
	}
	ask := func(label, fallback string) (string, error) {
		if !IsTerminal(os.Stdin) || jsonOutput {
			return "", fmt.Errorf("%s Supply it as an argument.", label)
		}
		fmt.Fprint(os.Stderr, label)
		if fallback != "" {
			fmt.Fprintf(os.Stderr, " [%s]", fallback)
		}
		fmt.Fprint(os.Stderr, ": ")
		line, err := reader.ReadString('\n')
		if err != nil {
			return "", err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			line = fallback
		}
		return line, nil
	}
	var err error
	checkout, explicitCheckout := values["checkout"]
	if explicitCheckout && checkout == "" {
		return nil, jsonOutput, errors.New("--checkout PATH requires a nonempty path.")
	}
	if !explicitCheckout {
		checkout, err = os.Getwd()
		if err != nil {
			return nil, jsonOutput, err
		}
	}
	if interactive && !explicitCheckout {
		checkout, err = ask("Checkout path", checkout)
		if err != nil {
			return nil, jsonOutput, err
		}
	}
	action := ""
	name := ""
	if len(positionals) > 0 {
		action = positionals[0]
	} else {
		action, err = ask("Action (new/open)", "new")
		if err != nil {
			return nil, jsonOutput, err
		}
	}
	if action != "new" && action != "open" {
		return nil, jsonOutput, errors.New("Choose new or open.")
	}
	if action == "open" && values["base"] != "" {
		return nil, jsonOutput, errors.New("--base applies only to new branches.")
	}
	if len(positionals) > 1 {
		name = positionals[1]
	} else {
		name, err = ask("Branch", "")
		if err != nil {
			return nil, jsonOutput, err
		}
	}
	if name == "" {
		return nil, jsonOutput, errors.New("Supply a branch name.")
	}
	if flags["dry-run"] {
		err = dependencies()
	} else {
		err = preflight("")
	}
	if err != nil {
		return nil, jsonOutput, err
	}
	p, err := worktree.LookupProject(checkout, "")
	if err != nil {
		return nil, jsonOutput, err
	}
	var refs []worktree.Ref
	if remote, requested := values["fetch"]; requested {
		if flags["dry-run"] {
			if err = worktree.ValidateRemote(p, remote); err == nil {
				refs, err = worktree.Choices(p)
			}
		} else {
			refs, err = fetch(p, remote)
		}
	} else {
		refs, err = worktree.Choices(p)
	}
	if err != nil {
		return nil, jsonOutput, err
	}
	base := values["base"]
	if action == "new" && base == "" {
		base, err = worktree.Git(checkout, "symbolic-ref", "--quiet", "HEAD")
		if err != nil {
			return nil, jsonOutput, errors.New("Selected checkout is detached. Supply --base.")
		}
		if interactive {
			base, err = ask("Base branch", strings.TrimPrefix(base, "refs/heads/"))
			if err != nil {
				return nil, jsonOutput, err
			}
		}
	}
	key := values["execute"]
	if key == "" {
		key = "shell"
		if interactive {
			available := []string{}
			for _, p := range worktree.Programs(nil) {
				if p.Installed {
					available = append(available, p.Key)
				}
			}
			key, err = ask("Program ("+strings.Join(available, ", ")+")", key)
			if err != nil {
				return nil, jsonOutput, err
			}
		}
	}
	launch := worktree.Launch{Key: key, Label: key, Prompt: values["prompt"]}
	_, argv, err := worktree.LaunchProgram(launch)
	if err != nil {
		return nil, jsonOutput, err
	}
	selected, err := worktree.SelectRef(refs, func() string {
		if action == "new" {
			return base
		}
		return name
	}())
	if err != nil {
		if flags["dry-run"] && values["fetch"] != "" {
			return nil, jsonOutput, fmt.Errorf("%w Dry-run did not fetch; branch checks use current local refs.", err)
		}
		return nil, jsonOutput, err
	}
	in := worktree.Input{Project: p, Action: "existing", Ref: selected.Ref, Checkout: selected.Checkout}
	if action == "new" {
		in.Action = "new"
		in.Name = name
		in.Checkout = nil
	}
	r, err := prepare(in)
	if err != nil {
		return nil, jsonOutput, err
	}
	r.Launch = launch
	if flags["dry-run"] {
		id, err := worktree.Identify(checkout)
		if err != nil {
			return nil, jsonOutput, err
		}
		worktreeAction := "create"
		if r.Reuse {
			worktreeAction = "reuse"
		}
		plan := map[string]any{
			"dry_run": true, "checkout": id.Top, "project": p.Path, "action": action,
			"branch": r.Name, "ref": r.Ref, "commit": r.Commit, "path": r.Path,
			"worktree_action": worktreeAction, "program": key, "argv": argv,
			"fetch": values["fetch"], "refs_state": "local", "session_action": "new_terminal_and_tab",
			"space_action": "reuse_matching_or_create", "ensure_primary_space": r.Path != p.Path, "core_checked": false, "attach": flags["attach"],
		}
		if jsonOutput {
			return plan, true, nil
		}
		fmt.Printf("Dry run (no changes)\nCheckout: %s\nProject: %s\nAction: %s\nBranch: %s\nSource: %s (%s)\nWorktree: %s %s\nProgram: %s %q\n", id.Top, p.Path, action, r.Name, r.Ref, r.Commit, worktreeAction, r.Path, key, argv)
		if remote := values["fetch"]; remote != "" {
			fmt.Printf("Fetch: would fetch %s before resolving branches; this preview uses current local refs.\n", remote)
		}
		fmt.Println("Session: open a fresh terminal and tab; reuse a matching checkout space or create one.")
		if r.Path != p.Path {
			fmt.Printf("Primary space: ensure a shell space for %s.\n", p.Path)
		}
		if flags["attach"] {
			fmt.Println("Attach: attach this terminal after opening the session.")
		}
		fmt.Println("Core: not contacted; a real run requires HC_SOCKET or HC_SESSION and a running core.")
		return nil, false, nil
	}
	r.Attempt = uuid()
	result, err := create(r)
	if err != nil {
		return nil, jsonOutput, err
	}
	if result.Kind != "created" || result.Error != "" {
		return nil, jsonOutput, fmt.Errorf("%s; checkout preserved if present at %s. Inspect Git before retrying.", result.Error, result.Path)
	}
	opened, err := openCheckout(r)
	if err != nil {
		return nil, jsonOutput, err
	}
	if jsonOutput {
		return opened, true, nil
	}
	fmt.Printf("Worktree: %s\nTerminal: %s\nAttach: hc attach %s\n", opened.Path, opened.Terminal, opened.Terminal)
	if flags["attach"] {
		cmd := exec.Command("hc", "attach", opened.Terminal)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err = cmd.Run(); err != nil {
			return nil, false, err
		}
	}
	return nil, false, nil
}
