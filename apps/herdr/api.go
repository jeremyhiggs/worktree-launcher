// Package herdr runs the Herdr integration.
package herdr

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"worktree-launcher/packages/worktree"
)

func worktreeRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	home, err = worktree.ResolvePath(home)
	if err != nil {
		return "", err
	}
	root := os.Getenv("HERDR_WORKTREE_ROOT")
	if root == "" {
		configHome := os.Getenv("XDG_CONFIG_HOME")
		if configHome == "" {
			configHome = filepath.Join(home, ".config")
		}
		if !filepath.IsAbs(configHome) {
			return "", errors.New("XDG_CONFIG_HOME must be an absolute directory.")
		}
		data, readErr := os.ReadFile(filepath.Join(configHome, "worktree-launcher", "config.json"))
		if errors.Is(readErr, os.ErrNotExist) {
			data, readErr = os.ReadFile(filepath.Join(configHome, "herdr-worktree-launcher", "config.json"))
		}
		if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
			return "", fmt.Errorf("Cannot read Worktree Launcher config: %w", readErr)
		}
		if readErr == nil {
			var config struct {
				WorktreeRoot string `json:"worktree_root"`
			}
			if err = json.Unmarshal(data, &config); err != nil {
				return "", fmt.Errorf("Invalid Worktree Launcher config: %w", err)
			}
			root = config.WorktreeRoot
		}
	}
	if root == "" {
		return filepath.Join(home, ".herdr", "worktrees"), nil
	}
	return worktree.ConfiguredRoot(root)
}

func destination(p worktree.Project, name string) (string, error) {
	return worktree.Destination(p, name, worktreeRoot)
}

func prepare(in worktree.Input) (worktree.Request, error) {
	return worktree.Prepare(in, worktreeRoot)
}

func create(r worktree.Request) (worktree.Result, error) {
	if err := preflight(r.CoreID); err != nil {
		return worktree.Result{}, err
	}
	if _, _, err := worktree.LaunchProgram(r.Launch); err != nil {
		return worktree.Result{}, worktree.Fail("launch_invalid", err.Error(), "Choose an available agent and a valid initial prompt. No worktree operation was started.")
	}
	if _, err := core("terminal.list", map[string]any{}); err != nil {
		return worktree.Result{}, worktree.Fail("core_unavailable", err.Error(), "No worktree operation was started.")
	}
	return worktree.Create(r, worktreeRoot, 5*time.Minute)
}

func fetch(p worktree.Project, remote string) ([]worktree.Ref, error) {
	return worktree.Fetch(p, remote, 5*time.Minute)
}

func API(in worktree.Input) (any, error) {
	switch in.Operation {
	case "context":
		home, err := os.UserHomeDir()
		coreID, _ := runningCoreID()
		return map[string]any{"userHome": home, "protocol": 1, "machine": nil, "core_id": coreID, "initial_prompt": true}, err
	case "fetch":
		return fetch(in.Project, in.Remote)
	case "destination":
		return destination(in.Project, in.Name)
	case "prepare":
		return prepare(in)
	case "create":
		return create(in.Request)
	case "inspect":
		return worktree.Inspect(in.Request, in.Recover), nil
	case "open":
		return openCheckout(in.Request)
	default:
		return worktree.Query(in)
	}
}
