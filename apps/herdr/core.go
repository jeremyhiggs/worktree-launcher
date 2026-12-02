package herdr

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"worktree-launcher/packages/worktree"
)

func dependencies() error {
	for _, program := range []string{"git", "wt", "hc"} {
		if _, err := exec.LookPath(program); err != nil {
			return worktree.Fail("dependency_missing", program+" is not on PATH.", "Install "+program+" and add it to PATH. Worktree management requires Worktrunk's wt.")
		}
	}
	return nil
}
func preflight(expectedCore string) error {
	if os.Getenv("HC_SOCKET") == "" && os.Getenv("HC_SESSION") == "" && expectedCore == "" {
		return worktree.Fail("context_missing", "Set HC_SOCKET or HC_SESSION to an already running local core before creating or opening a checkout.", "The launcher never starts or selects a default core.")
	}
	if err := dependencies(); err != nil {
		return err
	}
	coreID, err := runningCoreID()
	if err != nil {
		return err
	}
	if expectedCore != "" && coreID != expectedCore {
		return worktree.Fail("core_unavailable", "The Herdr core connection changed. No worktree or session operation was started.", "Refresh Worktree Launcher to use the app's current core.")
	}
	return nil
}
func runningCoreID() (string, error) {
	out, err := worktree.Command("", "hc", "server", "status", "--json")
	if err != nil {
		return "", worktree.Fail("core_unavailable", "The selected core is not running: "+err.Error(), "Start the intended core separately, then reopen Worktree Launcher or set HC_SOCKET or HC_SESSION.")
	}
	var status struct {
		PID  int `json:"pid"`
		Core struct {
			ID string `json:"id"`
		} `json:"core"`
	}
	if json.Unmarshal(out, &status) != nil || status.PID <= 0 || status.Core.ID == "" {
		return "", worktree.Fail("core_unavailable", "hc server status did not prove that the selected core is already running.", "Check HC_SOCKET or HC_SESSION and hc server status --json.")
	}
	return status.Core.ID, nil
}

func uuid() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	s := hex.EncodeToString(b)
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}

func core(method string, params any) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "hc", "connect")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	defer func() { _ = stdin.Close(); _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	if err = json.NewEncoder(stdin).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}); err != nil {
		return nil, err
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 4096), 8*1024*1024)
	for scanner.Scan() {
		var response struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
				Data    struct {
					Message string `json:"message"`
					Hint    string `json:"hint"`
				} `json:"data"`
			} `json:"error"`
		}
		if json.Unmarshal(scanner.Bytes(), &response) != nil {
			continue
		}
		if response.ID != 1 {
			continue
		}
		if response.Error != nil {
			message := response.Error.Data.Message
			if message == "" {
				message = response.Error.Message
			}
			return nil, worktree.Fail("core_error", message, response.Error.Data.Hint)
		}
		return response.Result, nil
	}
	if ctx.Err() != nil {
		return nil, errors.New("Herdr core did not respond within 30 seconds.")
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	return nil, fmt.Errorf("Herdr core connection closed: %s", strings.TrimSpace(stderr.String()))
}

type terminal struct {
	Address    string `json:"address"`
	State      string `json:"state"`
	Cwd        string `json:"cwd"`
	Foreground struct {
		Cwd string `json:"cwd"`
	} `json:"foreground"`
	Labels map[string]string `json:"labels"`
}
type OpenResult struct {
	Path     string `json:"path"`
	Terminal string `json:"terminal"`
	Space    string `json:"space"`
	Tab      string `json:"tab"`
	Program  string `json:"program"`
}

func openCheckout(r worktree.Request) (OpenResult, error) {
	if err := preflight(r.CoreID); err != nil {
		return OpenResult{}, err
	}
	result := worktree.Inspect(r, true)
	if result.Kind != "created" {
		return OpenResult{}, errors.New(result.Error)
	}
	key, argv, err := worktree.LaunchProgram(r.Launch)
	if err != nil {
		return OpenResult{}, err
	}
	promptID := ""
	if r.Launch.Prompt != "" {
		sum := sha256.Sum256([]byte(r.Launch.Prompt))
		promptID = hex.EncodeToString(sum[:])
	}
	data, err := core("terminal.list", map[string]any{})
	if err != nil {
		return OpenResult{}, err
	}
	var list struct {
		Terminals []terminal `json:"terminals"`
	}
	if err = json.Unmarshal(data, &list); err != nil {
		return OpenResult{}, err
	}
	start := func(cwd string, argv []string, labels map[string]string) (terminal, error) {
		data, err := core("terminal.run", map[string]any{"cwd": cwd, "argv": argv, "no_parent": true, "keep": true, "labels": labels})
		if err != nil {
			return terminal{}, fmt.Errorf("%w; checkout preserved at %s. Retry opening this checkout.", err, r.Path)
		}
		var t terminal
		if err = json.Unmarshal(data, &t); err != nil {
			return terminal{}, fmt.Errorf("%w; checkout preserved at %s", err, r.Path)
		}
		if t.Address == "" || strings.Contains(t.Address, "/") || t.State != "live" {
			return terminal{}, fmt.Errorf("Terminal did not stay running; checkout preserved at %s", r.Path)
		}
		return t, nil
	}
	space := ""
	tab := uuid()
	canonicalFound := r.Path == r.Project.Path
	var retry *OpenResult
	identities := map[string]worktree.Identity{}
	for _, t := range list.Terminals {
		if t.State != "live" || t.Address == "" || strings.Contains(t.Address, "/") {
			continue
		}
		cwd := t.Foreground.Cwd
		if cwd == "" {
			cwd = t.Cwd
		}
		if cwd == "" {
			continue
		}
		id, known := identities[cwd]
		if !known {
			id, _ = worktree.Identify(cwd)
			identities[cwd] = id
		}
		if id.ID != r.Project.ID {
			continue
		}
		if id.Top == r.Project.Path && t.Labels["herdr.space"] != "" && t.Labels["herdr.tab"] != "" {
			canonicalFound = true
		}
		if id.Top != r.Path {
			continue
		}
		if r.Attempt != "" && t.Labels["herdr-worktree-launcher.attempt"] == r.Attempt && t.Labels["herdr-worktree-launcher.program"] == key && t.Labels["herdr-worktree-launcher.prompt"] == promptID {
			if t.Labels["herdr.space"] != "" && t.Labels["herdr.tab"] != "" {
				retry = &OpenResult{r.Path, t.Address, t.Labels["herdr.space"], t.Labels["herdr.tab"], key}
			}
		}
		if space == "" {
			space = t.Labels["herdr.space"]
		}
	}
	if !canonicalFound {
		_, err := start(r.Project.Path, []string{}, map[string]string{"herdr.space": uuid(), "herdr.tab": uuid(), "herdr-worktree-launcher.program": "shell"})
		if err != nil {
			return OpenResult{}, err
		}
	}
	if retry != nil {
		return *retry, nil
	}
	if space == "" {
		space = uuid()
	}
	labels := map[string]string{"herdr.space": space, "herdr.tab": tab, "herdr-worktree-launcher.program": key}
	if promptID != "" {
		labels["herdr-worktree-launcher.prompt"] = promptID
	}
	if r.Attempt != "" {
		labels["herdr-worktree-launcher.attempt"] = r.Attempt
	}
	t, err := start(r.Path, argv, labels)
	if err != nil {
		return OpenResult{}, err
	}
	return OpenResult{r.Path, t.Address, space, tab, key}, nil
}
