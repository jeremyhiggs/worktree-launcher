package rex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func rexExecutable() (string, error) {
	binary, err := exec.LookPath("rex")
	if err == nil || !errors.Is(err, exec.ErrNotFound) || runtime.GOOS != "darwin" {
		return binary, err
	}
	if home, err := os.UserHomeDir(); err == nil {
		return exec.LookPath(filepath.Join(home, "Library/Application Support/com.superlogical.rex/RexServer/Versions/Current/Rex Server.app/Contents/MacOS/rex"))
	}
	return "", err
}

func runRex(ctx context.Context, binary string, stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, binary, append([]string{"--autostart=false"}, args...)...)
	cmd.Stdin = bytes.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil && stderr.Len() > 0 {
		err = errors.New(strings.TrimSpace(stderr.String()))
	}
	return out, err
}

func invokeWorktreeAction(invoke func([]byte, ...string) ([]byte, error), operation string, payload map[string]any, target ...string) ([]byte, error) {
	input, err := json.Marshal(map[string]any{"operation": operation, "input": payload})
	if err != nil {
		return nil, err
	}
	return invoke(input, append([]string{"do", launcherAction, "--args", "-", "--json"}, target...)...)
}

func Run(values map[string]string, flags map[string]bool, positionals []string, block, target string) (any, bool, error) {
	jsonOutput := flags["json"]
	if len(positionals) != 2 || positionals[1] == "" {
		return nil, jsonOutput, errors.New("Usage: worktree-launcher new|open BRANCH [options]. For first-time setup, run worktree-launcher register --help.")
	}
	if flags["attach"] {
		return nil, jsonOutput, errors.New("--attach is available for Herdr sessions. Switch to the new tab in Rex.")
	}
	action := "create"
	if positionals[0] == "open" {
		action = "open"
		if values["base"] != "" {
			return nil, jsonOutput, errors.New("--base applies only to new branches.")
		}
	}
	server, session, hasSession := strings.Cut(target, "#")
	if block == "" && (!strings.HasPrefix(server, "unix:///") || hasSession && session == "") {
		return nil, jsonOutput, errors.New("Use --target rex:unix:///path/to/rex.sock, optionally followed by #SESSION_ID.")
	}
	if checkout, supplied := values["checkout"]; supplied && checkout == "" {
		return nil, jsonOutput, errors.New("--checkout PATH requires a nonempty path.")
	}
	checkout, err := filepath.Abs(values["checkout"])
	if err != nil {
		return nil, jsonOutput, err
	}
	payload := map[string]any{"checkout": checkout, "branch": positionals[1], "dry_run": flags["dry-run"]}
	if hasSession {
		payload["target_session"] = session
	}
	for _, key := range []string{"base", "execute", "prompt", "fetch"} {
		if value, supplied := values[key]; supplied {
			payload[key] = value
		}
	}
	binary, err := rexExecutable()
	if err != nil {
		return nil, jsonOutput, fmt.Errorf("Rex CLI unavailable: %w", err)
	}
	var args []string
	if server != "" {
		args = []string{"--server", server}
	}
	invoke := func(stdin []byte, subcommand ...string) ([]byte, error) {
		return runRex(context.Background(), binary, stdin, append(args, subcommand...)...)
	}
	identity, err := invoke(nil, "whoami", "--json")
	if err != nil {
		return nil, jsonOutput, err
	}
	if _, err := checkedRexServer(identity, func(connected rexServer) bool {
		return server == "" || connected.Endpoint == server
	}, "Rex did not connect to the requested server endpoint."); err != nil {
		return nil, jsonOutput, err
	}
	var selection []string
	if block != "" {
		selection = []string{"-b", block}
	} else if session != "" {
		selection = []string{"-s", session}
	}
	out, err := invokeWorktreeAction(invoke, action, payload, selection...)
	if err != nil {
		return nil, jsonOutput, err
	}
	var result struct {
		Path    string `json:"path"`
		Branch  string `json:"branch"`
		Session string `json:"session_id"`
		Ref     string `json:"ref"`
		Action  string `json:"worktree_action"`
		Program string `json:"program"`
		Fetch   string `json:"fetch"`
	}
	if err := json.Unmarshal(out, &result); err != nil || result.Path == "" || !flags["dry-run"] && result.Session == "" {
		return nil, jsonOutput, errors.New("Rex did not return a worktree launch result. Check the worktree and Rex session before retrying.")
	}
	if jsonOutput {
		return json.RawMessage(out), true, nil
	}
	if flags["dry-run"] {
		fmt.Printf("Dry run: %s worktree %s from %s at %s and open %s in Rex.\n", result.Action, result.Branch, result.Ref, result.Path, result.Program)
		if result.Session != "" {
			fmt.Printf("Rex session: %s\n", result.Session)
		}
		if result.Fetch != "" {
			fmt.Printf("Would fetch %s first. Preview uses current local refs.\n", result.Fetch)
		}
	} else {
		fmt.Printf("Opened %s at %s in Rex session %s.\n", result.Branch, result.Path, result.Session)
	}
	return nil, false, nil
}
