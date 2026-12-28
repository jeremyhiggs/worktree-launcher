// Package rex runs the Rex integration.
package rex

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"worktree-launcher/packages/worktree"
)

// API dispatches a request from the Rex integration's helper protocol.
func API(reader io.Reader) (any, error) {
	var request struct {
		worktree.Input
		Query          string   `json:"query"`
		Candidates     []string `json:"candidates"`
		PID            int      `json:"pid"`
		ReportedThread string   `json:"reported_thread"`
		ShellCWD       string   `json:"shell_cwd"`
	}
	if err := json.NewDecoder(io.LimitReader(reader, 1<<20)).Decode(&request); err != nil {
		return nil, err
	}
	switch request.Operation {
	case "match_repositories":
		return matchRepositories(request.Query, request.Candidates), nil
	case "codex_cwd":
		return map[string]string{"cwd": resumedCodexDirectory(request.PID, request.ReportedThread, request.ShellCWD)}, nil
	}
	return api(request.Input)
}

// GitTimeout leaves time for the Git check before Rex's 30-second limit.
const GitTimeout = 15 * time.Second

func WorktreeRoot(configured string) worktree.RootFunc {
	return func() (string, error) {
		if configured != "" {
			return worktree.ConfiguredRoot(configured)
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		home, err = worktree.ResolvePath(home)
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".rex", "worktrees"), nil
	}
}

func Project(path, root string) (worktree.Project, error) {
	if root != "" {
		if root, err := worktree.ValidateRoot(root); err == nil {
			if p, err := worktree.LookupProject(path, root); err == nil && p.Path != root && worktree.ValidateProject(p) == nil {
				return p, nil
			}
		}
	}
	return worktree.LookupProject(path, "")
}

func rexPlan(in worktree.Input) (worktree.Request, error) {
	if in.Action != "new" && in.Action != "existing" {
		return worktree.Request{}, errors.New("Select an existing branch or create a new branch.")
	}
	if in.Path != "" {
		p, err := Project(in.Path, in.Config.ProjectRoot)
		if err != nil {
			return worktree.Request{}, err
		}
		in.Project = p
	}
	if in.Remote != "" {
		if err := worktree.ValidateRemote(in.Project, in.Remote); err != nil {
			return worktree.Request{}, err
		}
	}
	if in.Action == "new" && in.Ref == "" {
		var err error
		in.Ref, err = worktree.Git(in.Path, "symbolic-ref", "--quiet", "HEAD")
		if err != nil {
			return worktree.Request{}, errors.New("The selected checkout has no current branch. Supply a base branch.")
		}
	}
	refs, err := worktree.Choices(in.Project)
	if err != nil {
		return worktree.Request{}, err
	}
	selected, err := worktree.SelectRef(refs, in.Ref)
	if err != nil {
		return worktree.Request{}, err
	}
	return worktree.Plan(in, selected, refs, WorktreeRoot(in.Config.WorktreeRoot))
}

// Rex owns session creation. The shared CLI handles only Git and launch argv
// on this route, so no request here can connect to or start Herdr.
func api(in worktree.Input) (any, error) {
	if in.Path != "" && !filepath.IsAbs(in.Path) {
		return nil, errors.New("Supply an absolute checkout path on the Rex server.")
	}
	switch in.Operation {
	case "capabilities":
		_, gitErr := exec.LookPath("git")
		_, wtErr := exec.LookPath("wt")
		host, _ := os.Hostname()
		agents := []string{}
		for _, program := range worktree.Programs(nil) {
			if program.Key != "shell" && program.Installed {
				agents = append(agents, program.Name)
			}
		}
		return map[string]any{"protocol": 1, "host": host, "git": gitErr == nil, "worktrunk": wtErr == nil, "agents": agents}, nil
	case "discover", "choices", "remotes", "identities", "programs":
		return worktree.Query(in)
	case "project":
		return Project(in.Path, in.Config.ProjectRoot)
	case "workspaces":
		if in.Path == "" {
			return nil, errors.New("Supply an absolute checkout path on the Rex server.")
		}
		checkouts, err := worktree.CheckoutStatuses(in.Path)
		if err != nil {
			return nil, err
		}
		host, _ := os.Hostname()
		return map[string]any{"host": host, "checkouts": checkouts}, nil
	case "selection":
		if in.Explicit {
			in.Config.ProjectRoot = ""
		}
		value, err := worktree.Query(in)
		if err != nil && in.Config.ProjectRoot != "" {
			in.Config.ProjectRoot = ""
			value, err = worktree.Query(in)
		}
		if err != nil {
			return nil, err
		}
		checkout, err := worktree.Git(in.Path, "rev-parse", "--show-toplevel")
		if err != nil {
			return nil, err
		}
		checkout, err = worktree.ResolvePath(checkout)
		if err != nil {
			return nil, err
		}
		selection := value.(map[string]any)
		selection["checkout"] = checkout
		return selection, nil
	case "fetch", "relay_fetch":
		timeout := GitTimeout
		if in.Operation == "relay_fetch" {
			// A Rex client relay waits ten seconds. Leave time for cleanup and ref listing.
			timeout = 7 * time.Second
		}
		return worktree.Fetch(in.Project, in.Remote, timeout)
	case "plan":
		return rexPlan(in)
	case "create":
		if _, _, err := worktree.LaunchProgram(in.Launch); err != nil {
			return nil, err
		}
		if !in.Request.Reuse {
			if _, err := exec.LookPath("wt"); err != nil {
				return nil, errors.New("Worktrunk (wt) is unavailable on the Rex server's PATH.")
			}
		}
		return worktree.Create(in.Request, WorktreeRoot(in.Config.WorktreeRoot), GitTimeout)
	case "launch":
		key, argv, err := worktree.LaunchProgram(in.Launch)
		return map[string]any{"program": key, "argv": argv}, err
	default:
		return nil, fmt.Errorf("Unknown Rex launcher operation: %s", in.Operation)
	}
}
