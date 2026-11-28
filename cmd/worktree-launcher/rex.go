package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Leave time for Git reconciliation before the Rex action's 30-second limit.
const rexGitTimeout = 15 * time.Second

func rexWorktreeRoot(configured string) worktreeRootFunc {
	return func() (string, error) {
		if configured != "" {
			return configuredWorktreeRoot(configured)
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		home, err = real(home)
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".rex", "worktrees"), nil
	}
}

func rexProject(path, root string) (Project, error) {
	if root != "" {
		if root, err := validateRoot(root); err == nil {
			if p, err := project(path, root); err == nil && p.Path != root && validateProject(p) == nil {
				return p, nil
			}
		}
	}
	return project(path, "")
}

func rexPlan(in input) (Request, error) {
	if in.Action != "new" && in.Action != "existing" {
		return Request{}, errors.New("Select an existing branch or create a new branch.")
	}
	if in.Path != "" {
		p, err := rexProject(in.Path, in.Config.ProjectRoot)
		if err != nil {
			return Request{}, err
		}
		in.Project = p
	}
	if in.Remote != "" {
		if err := validateRemote(in.Project, in.Remote); err != nil {
			return Request{}, err
		}
	}
	if in.Action == "new" && in.Ref == "" {
		var err error
		in.Ref, err = git(in.Path, "symbolic-ref", "--quiet", "HEAD")
		if err != nil {
			return Request{}, errors.New("The selected checkout has no current branch. Supply a base branch.")
		}
	}
	refs, err := choices(in.Project)
	if err != nil {
		return Request{}, err
	}
	selected, err := selectRef(refs, in.Ref)
	if err != nil {
		return Request{}, err
	}
	return planWorktree(in, selected, refs, rexWorktreeRoot(in.Config.WorktreeRoot))
}

// Rex owns session creation. The shared CLI handles only Git and launch argv
// on this route, so no request here can connect to or start Herdr.
func rexAPI(in input) (any, error) {
	if in.Path != "" && !filepath.IsAbs(in.Path) {
		return nil, errors.New("Supply an absolute checkout path on the Rex server.")
	}
	switch in.Operation {
	case "discover", "choices", "remotes", "identities", "programs":
		return api(in)
	case "project":
		return rexProject(in.Path, in.Config.ProjectRoot)
	case "selection":
		if in.Explicit {
			in.Config.ProjectRoot = ""
		}
		value, err := api(in)
		if err != nil {
			return nil, err
		}
		checkout, err := git(in.Path, "rev-parse", "--show-toplevel")
		if err != nil {
			return nil, err
		}
		checkout, err = real(checkout)
		if err != nil {
			return nil, err
		}
		selection := value.(map[string]any)
		selection["checkout"] = checkout
		return selection, nil
	case "fetch":
		return fetchRefs(in.Project, in.Remote, rexGitTimeout)
	case "plan":
		return rexPlan(in)
	case "panel-open":
		if in.Panel == nil || in.Request.Path == "" {
			return nil, errors.New("Open the Worktree Launcher from Rex and review the destination first.")
		}
		if err := in.Panel.setup(); err != nil {
			return nil, err
		}
		return in.Panel.submit(in, in.Request.Path)
	case "create":
		if _, _, err := launchProgram(in.Launch); err != nil {
			return nil, err
		}
		if !in.Request.Reuse {
			if _, err := exec.LookPath("wt"); err != nil {
				return nil, errors.New("Worktrunk (wt) is unavailable on the Rex server's PATH.")
			}
		}
		return createWorktree(in.Request, rexWorktreeRoot(in.Config.WorktreeRoot), rexGitTimeout)
	case "launch":
		key, argv, err := launchProgram(in.Launch)
		return map[string]any{"program": key, "argv": argv}, err
	default:
		return nil, fmt.Errorf("Unknown Rex launcher operation: %s", in.Operation)
	}
}
