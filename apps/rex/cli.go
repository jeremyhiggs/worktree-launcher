package rex

import (
	"bytes"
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

func Run(values map[string]string, flags map[string]bool, positionals []string, block, target string) (any, bool, error) {
	jsonOutput := flags["json"]
	if len(positionals) != 2 || positionals[1] == "" {
		return nil, jsonOutput, errors.New("Usage: worktree-launcher new|open BRANCH [options]. For first-time setup, run worktree-launcher register --help. For prompts, use Worktree Launcher: Launch… in Rex.")
	}
	if flags["attach"] {
		return nil, jsonOutput, errors.New("--attach is available for Herdr sessions. Switch to the new tab in Rex.")
	}
	action := "worktrees_create"
	if positionals[0] == "open" {
		action = "worktrees_open"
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
	input, err := json.Marshal(payload)
	if err != nil {
		return nil, jsonOutput, err
	}
	binary, err := rexExecutable()
	if err != nil {
		return nil, jsonOutput, fmt.Errorf("Rex CLI unavailable: %w", err)
	}
	args := []string{"--autostart=false"}
	if server != "" {
		args = append(args, "--server", server)
	}
	invoke := func(stdin []byte, subcommand ...string) ([]byte, error) {
		cmd := exec.Command(binary, append(args, subcommand...)...)
		cmd.Stdin = bytes.NewReader(stdin)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil && stderr.Len() > 0 {
			err = errors.New(strings.TrimSpace(stderr.String()))
		}
		return out, err
	}
	if server != "" {
		out, err := invoke(nil, "whoami", "--json")
		if err != nil {
			return nil, jsonOutput, err
		}
		var identity struct {
			Endpoint string `json:"endpoint"`
		}
		if err := json.Unmarshal(out, &identity); err != nil || identity.Endpoint != server {
			return nil, jsonOutput, errors.New("Rex did not connect to the requested server endpoint.")
		}
	}
	command := []string{"do", action, "--args", "-", "--json"}
	if block != "" {
		command = append(command, "-b", block)
	} else if session != "" {
		command = append(command, "-s", session)
	}
	out, err := invoke(input, command...)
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
