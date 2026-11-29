package rex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"worktree-launcher/packages/worktree"
)

// RunPanel opens the graphical launcher built for this platform.
func RunPanel(request []byte) error {
	var options rexPanelOptions
	if err := json.Unmarshal(request, &options); err != nil {
		return fmt.Errorf("Invalid Rex panel options: %w", err)
	}
	return runRexPanel(options)
}

type rexPanelOptions struct {
	worktree.Config
	Path       string            `json:"path"`
	Current    string            `json:"current"`
	Rex        string            `json:"rex"`
	InstanceID string            `json:"instance_id"`
	SessionID  string            `json:"session_id"`
	ClientID   string            `json:"client_id"`
	Palette    map[string]string `json:"palette"`
}

func (options *rexPanelOptions) setup() error {
	if options.SessionID == "" || options.InstanceID == "" {
		return errors.New("Open the Worktree Launcher panel from a running Rex session.")
	}
	if options.Path != "" {
		if err := os.Setenv("PATH", options.Path+string(os.PathListSeparator)+os.Getenv("PATH")); err != nil {
			return err
		}
	}
	if options.Rex == "" {
		options.Rex = "rex"
	}
	return nil
}

type rexPanelOpenResult struct {
	Name    string `json:"name"`
	Focused bool   `json:"focused"`
}

func (options rexPanelOptions) submit(in worktree.Input, destination string) (rexPanelOpenResult, error) {
	in.Config = options.Config
	plan, err := rexPlan(in)
	if err != nil {
		return rexPanelOpenResult{}, err
	}
	if plan.Path != destination {
		return rexPanelOpenResult{}, errors.New("The destination changed. Review it before opening.")
	}
	focused, err := options.openWorktree(plan, in.Launch)
	return rexPanelOpenResult{Name: plan.Name, Focused: focused}, err
}

func (options rexPanelOptions) openWorktree(plan worktree.Request, launch worktree.Launch) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	run := func(stdin []byte, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, options.Rex, append([]string{"--autostart=false"}, args...)...)
		cmd.Stdin = bytes.NewReader(stdin)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil && stderr.Len() > 0 {
			err = errors.New(strings.TrimSpace(stderr.String()))
		}
		return out, err
	}
	out, err := run(nil, "whoami", "--json")
	if err != nil {
		return false, err
	}
	var server struct {
		Endpoint   string `json:"endpoint"`
		InstanceID string `json:"instance_id"`
	}
	if err := json.Unmarshal(out, &server); err != nil || server.InstanceID != options.InstanceID || !strings.HasPrefix(server.Endpoint, "unix:///") {
		return false, errors.New("The Rex server changed or is unavailable. Reopen the panel.")
	}
	action := "worktrees_open"
	if plan.Action == "new" {
		action = "worktrees_create"
	}
	args, err := json.Marshal(map[string]any{"prepared": plan, "execute": launch.Key, "prompt": launch.Prompt})
	if err != nil {
		return false, err
	}
	out, err = run(args, "--server", server.Endpoint, "do", action, "-s", options.SessionID, "--args", "-", "--json")
	if err != nil {
		return false, err
	}
	var opened struct {
		Session string `json:"session_id"`
		Window  string `json:"window_id"`
	}
	if err := json.Unmarshal(out, &opened); err != nil || opened.Session == "" || opened.Window == "" {
		return false, fmt.Errorf("Checkout available at %s. Rex opening could not be confirmed.", plan.Path)
	}
	if options.ClientID == "" {
		return false, nil
	}
	_, err = run(nil, "--server", server.Endpoint, "-C", options.ClientID, "do", "session.select",
		"session_id="+opened.Session, "window_id="+opened.Window, "--json")
	return err == nil, nil
}
