package herdr

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"worktree-launcher/packages/testfixture"
	"worktree-launcher/packages/worktree"
)

type fixtureCore struct {
	Terminals []terminal       `json:"terminals"`
	Calls     []map[string]any `json:"calls"`
}

// The test binary doubles as a tiny hc executable. Production still uses only
// git, wt and hc; no script interpreter is needed by these fixtures.
func TestMain(m *testing.M) {
	if os.Getenv("WL_FIXTURE_HOLD_PIPE") == "1" {
		time.Sleep(20 * time.Second)
		os.Exit(0)
	}
	if os.Getenv("WL_FIXTURE_WT_FAILURE") != "" && filepath.Base(os.Args[0]) == "wt" {
		args := os.Args[1:]
		if os.Getenv("WL_FIXTURE_WT_FAILURE") == "held-pipes" {
			binary, _ := os.Executable()
			child := exec.Command(binary)
			child.Env = append(os.Environ(), "WL_FIXTURE_HOLD_PIPE=1")
			child.Stdout, child.Stderr = os.Stdout, os.Stderr
			if err := child.Start(); err != nil {
				os.Exit(2)
			}
			_ = os.WriteFile(os.Getenv("WL_FIXTURE_CHILD_PID"), []byte(fmt.Sprint(child.Process.Pid)), 0600)
			os.Exit(0)
		}
		if os.Getenv("WL_FIXTURE_WT_FAILURE") == "branch-only" {
			for i, arg := range args {
				if arg == "--create" && i+1 < len(args) {
					cmd := exec.Command("git", "branch", args[i+1], "main")
					if err := cmd.Run(); err != nil {
						os.Exit(2)
					}
				}
			}
		} else {
			cmd := exec.Command(os.Getenv("WL_FIXTURE_REAL_WT"), args...)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if err := cmd.Run(); err != nil {
				os.Exit(2)
			}
		}
		fmt.Fprintln(os.Stderr, "fixture failure after mutation")
		os.Exit(1)
	}
	if os.Getenv("WL_FIXTURE_CORE") != "" && filepath.Base(os.Args[0]) == "hc" {
		if len(os.Args) > 2 && os.Args[1] == "server" && os.Args[2] == "status" {
			if os.Getenv("WL_FIXTURE_CORE_OFFLINE") != "" {
				fmt.Fprintln(os.Stderr, "fixture core offline")
				os.Exit(1)
			}
			fmt.Println(`{"pid":123,"core":{"id":"fixture-core"}}`)
			os.Exit(0)
		}
		if len(os.Args) < 2 || os.Args[1] != "connect" {
			os.Exit(2)
		}
		var req struct {
			ID     int            `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		if json.NewDecoder(os.Stdin).Decode(&req) != nil {
			os.Exit(2)
		}
		state := fixtureCore{}
		raw, _ := os.ReadFile(os.Getenv("WL_FIXTURE_CORE"))
		_ = json.Unmarshal(raw, &state)
		state.Calls = append(state.Calls, map[string]any{"method": req.Method, "params": req.Params})
		var result any
		switch req.Method {
		case "terminal.list":
			if os.Getenv("WL_FIXTURE_FAIL_LIST") != "" {
				_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"message": "fixture list failed"}})
				os.Exit(0)
			}
			result = map[string]any{"terminals": state.Terminals}
		case "terminal.run":
			if os.Getenv("WL_FIXTURE_FAIL_RUN") != "" {
				_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": map[string]any{"message": "fixture spawn failed"}})
				os.Exit(0)
			}
			raw, _ := json.Marshal(req.Params)
			var term terminal
			_ = json.Unmarshal(raw, &term)
			term.Address = fmt.Sprintf("t%d", len(state.Terminals)+1)
			term.State = "live"
			term.Foreground.Cwd = term.Cwd
			state.Terminals = append(state.Terminals, term)
			result = term
		default:
			os.Exit(2)
		}
		raw, _ = json.Marshal(state)
		_ = os.WriteFile(os.Getenv("WL_FIXTURE_CORE"), raw, 0600)
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type fixture struct {
	testfixture.Checkout
	state string
}

func setup(t *testing.T) fixture {
	t.Helper()
	checkout := testfixture.Setup(t)
	f := fixture{Checkout: checkout, state: filepath.Join(checkout.Root, "core.json")}
	testBinary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(testBinary, filepath.Join(f.Bin, "hc")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HERDR_WORKTREE_ROOT", "")
	t.Setenv("HC_SOCKET", filepath.Join(f.Root, "fixture.sock"))
	t.Setenv("HC_SESSION", "")
	t.Setenv("WL_FIXTURE_CORE", f.state)
	_ = os.WriteFile(f.state, []byte(`{"terminals":[],"calls":[]}`), 0600)
	return f
}

func (f fixture) prepare(t *testing.T, action, ref, name string) worktree.Request {
	t.Helper()
	r, err := prepare(worktree.Input{Project: f.Project, Action: action, Ref: ref, Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func (f fixture) core(t *testing.T) fixtureCore {
	t.Helper()
	raw, err := os.ReadFile(f.state)
	if err != nil {
		t.Fatal(err)
	}
	var state fixtureCore
	if err = json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	return state
}

func TestExplicitCheckoutIgnoresInheritedGitContext(t *testing.T) {
	f := setup(t)
	foreign := filepath.Join(f.Root, "foreign")
	if _, err := worktree.Command(f.Root, "git", "clone", "--quiet", f.Repo, foreign); err != nil {
		t.Fatal(err)
	}
	foreignGit := func(args ...string) string {
		t.Helper()
		out, err := worktree.Git(foreign, args...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if err := os.WriteFile(filepath.Join(foreign, "staged.txt"), []byte("preserve index"), 0600); err != nil {
		t.Fatal(err)
	}
	foreignGit("add", "staged.txt")
	before := foreignGit("status", "--porcelain")
	head := foreignGit("rev-parse", "HEAD")
	trees := foreignGit("worktree", "list", "--porcelain")
	index := filepath.Join(foreign, ".git", "index")
	indexBefore, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	context := map[string]string{
		"GIT_DIR": filepath.Join(foreign, ".git"), "GIT_WORK_TREE": foreign,
		"GIT_COMMON_DIR": filepath.Join(foreign, ".git"), "GIT_INDEX_FILE": index,
		"GIT_OBJECT_DIRECTORY": filepath.Join(foreign, ".git", "objects"),
	}
	for key, value := range context {
		t.Setenv(key, value)
	}
	reader := bufio.NewReader(strings.NewReader(""))
	plan, _, err := Run(map[string]string{"checkout": f.Repo}, map[string]bool{"dry-run": true, "json": true}, []string{"new", "feature/selected"}, "", reader)
	if err != nil {
		t.Fatal(err)
	}
	if p := plan.(map[string]any); p["checkout"] != f.Repo || p["project"] != f.Repo {
		t.Fatalf("explicit checkout was overridden: %+v", p)
	}
	opened, _, err := Run(map[string]string{"checkout": f.Repo}, map[string]bool{"json": true}, []string{"new", "feature/selected"}, "", reader)
	if err != nil {
		t.Fatal(err)
	}
	if got := opened.(OpenResult); got.Path != filepath.Join(f.Home, ".herdr", "worktrees", "sample", "feature-selected") {
		t.Fatalf("wrong worktree opened: %+v", got)
	}
	if f.Git(t, "branch", "--list", "feature/selected") == "" || f.Git(t, "symbolic-ref", "HEAD") != "refs/heads/main" {
		t.Fatal("requested repository did not retain its checkout and gain the new branch")
	}
	indexAfter, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	if foreignGit("branch", "--list", "feature/selected") != "" || foreignGit("status", "--porcelain") != before || foreignGit("rev-parse", "HEAD") != head || foreignGit("worktree", "list", "--porcelain") != trees || !slices.Equal(indexAfter, indexBefore) {
		t.Fatal("inherited Git context changed the foreign repository")
	}
	for key, value := range context {
		if os.Getenv(key) != value {
			t.Fatalf("launcher changed its inherited %s", key)
		}
	}
}

func TestMissingContextAndWorktrunkRefuseBeforeCreation(t *testing.T) {
	f := setup(t)
	r := f.prepare(t, "new", "refs/heads/main", "refused")
	t.Setenv("HC_SOCKET", "")
	if _, err := create(r); err == nil || !strings.Contains(err.Error(), "HC_SOCKET") {
		t.Fatalf("missing context: %v", err)
	}
	if f.Git(t, "branch", "--list", "refused") != "" {
		t.Fatal("branch created without context")
	}
	if _, err := os.Stat(r.Path); !os.IsNotExist(err) {
		t.Fatal("destination created without context")
	}
	t.Setenv("HC_SOCKET", filepath.Join(f.Root, "fixture.sock"))
	if err := os.Remove(filepath.Join(f.Bin, "wt")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", f.Bin)
	if _, err := create(r); err == nil || !strings.Contains(err.Error(), "wt is not on PATH") {
		t.Fatalf("missing wt: %v", err)
	}
	if f.Git(t, "branch", "--list", "refused") != "" {
		t.Fatal("branch created without wt")
	}
}

func TestInitialPromptArguments(t *testing.T) {
	f := setup(t)
	prompt := "--review 'quoted' \"text\"; $(touch nope)\nnext line"
	for _, key := range []string{"claude", "pi", "opencode", "codex", "agy"} {
		_, argv, err := worktree.LaunchProgram(worktree.Launch{Key: key, Argv: []string{"git", "--fixture"}, Prompt: prompt})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{filepath.Join(f.Bin, "git"), "--fixture"}
		switch key {
		case "agy":
			want = append(want, "--prompt-interactive="+prompt)
		case "opencode":
			want = append(want, "--prompt="+prompt)
		default:
			want = append(want, "--", prompt)
		}
		if !slices.Equal(argv, want) {
			t.Fatalf("%s: got %q, want %q", key, argv, want)
		}
	}
	if err := os.Symlink(filepath.Join(f.Bin, "git"), filepath.Join(f.Bin, "agy")); err != nil {
		t.Fatal(err)
	}
	_, agy, err := worktree.LaunchProgram(worktree.Launch{Key: "agy"})
	if err != nil || !slices.Equal(agy, []string{filepath.Join(f.Bin, "agy")}) {
		t.Fatalf("Antigravity executable: %q %v", agy, err)
	}
	if err := os.Symlink(filepath.Join(f.Bin, "git"), filepath.Join(f.Bin, "codex")); err != nil {
		t.Fatal(err)
	}
	_, stock, err := worktree.LaunchProgram(worktree.Launch{Key: "codex"})
	if err != nil || !slices.Equal(stock, []string{filepath.Join(f.Bin, "codex"), "--no-daemon"}) {
		t.Fatalf("stock Codex options: %q %v", stock, err)
	}
	custom := []string{filepath.Join(f.Bin, "codex"), "--remote", "ws://example.invalid:1234"}
	_, configured, err := worktree.LaunchProgram(worktree.Launch{Key: "codex", Argv: custom})
	if err != nil || !slices.Equal(configured, custom) {
		t.Fatalf("configured Codex options changed: %q %v", configured, err)
	}
	_, argv, err := worktree.LaunchProgram(worktree.Launch{Key: "pi", Argv: []string{"git"}, Prompt: "@not-a-file"})
	if err != nil || argv[len(argv)-1] != " @not-a-file" {
		t.Fatalf("Pi must receive a message instead of an @file argument: %q %v", argv, err)
	}
	for _, launch := range []worktree.Launch{{Prompt: "task"}, {Key: "shell", Prompt: "task"}, {Key: "codex", Prompt: "bad\x00prompt"}} {
		r := f.prepare(t, "new", "refs/heads/main", "invalid-prompt")
		r.Launch = launch
		if _, err := create(r); err == nil {
			t.Fatalf("invalid prompt accepted: %+v", launch)
		}
		if f.Git(t, "branch", "--list", r.Name) != "" {
			t.Fatal("invalid prompt created a branch")
		}
	}
}

func TestAppCoreIdentityWithoutInheritedCoreEnvironment(t *testing.T) {
	f := setup(t)
	r := f.prepare(t, "new", "refs/heads/main", "from-app")
	t.Setenv("HC_SOCKET", "")
	t.Setenv("HC_SESSION", "")
	context, err := API(worktree.Input{Operation: "context"})
	if err != nil || context.(map[string]any)["core_id"] != "fixture-core" {
		t.Fatalf("app core context: %+v %v", context, err)
	}
	r.CoreID = context.(map[string]any)["core_id"].(string)
	result, err := API(worktree.Input{Operation: "create", Request: r})
	if err != nil {
		t.Fatalf("app's verified core must work without inherited selectors: %v", err)
	}
	if result.(worktree.Result).Kind != "created" {
		t.Fatalf("app creation: %+v", result)
	}
	r.Attempt = "app-opening"
	if _, err := API(worktree.Input{Operation: "open", Request: r}); err != nil {
		t.Fatalf("app opening: %v", err)
	}
}

func TestAppCoreIdentityMismatchRefusesCreationAndOpening(t *testing.T) {
	f := setup(t)
	for _, inherited := range []bool{true, false} {
		if !inherited {
			t.Setenv("HC_SOCKET", "")
			t.Setenv("HC_SESSION", "")
		}
		r := f.prepare(t, "new", "refs/heads/main", "wrong-core")
		r.CoreID = "another-core"
		_, err := API(worktree.Input{Operation: "create", Request: r})
		var detail *worktree.Failure
		if !errors.As(err, &detail) || detail.Kind != "core_unavailable" {
			t.Fatalf("mismatched core accepted: %v", err)
		}
		if f.Git(t, "branch", "--list", r.Name) != "" {
			t.Fatal("branch created on mismatched core")
		}
		if _, err := os.Stat(r.Path); !os.IsNotExist(err) {
			t.Fatal("destination created on mismatched core")
		}
		r = f.prepare(t, "existing", "refs/heads/main", "")
		r.CoreID = "another-core"
		if _, err = API(worktree.Input{Operation: "open", Request: r}); !errors.As(err, &detail) || detail.Kind != "core_unavailable" {
			t.Fatalf("opening on mismatched core: %v", err)
		}
		if len(f.core(t).Calls) != 0 {
			t.Fatal("terminal RPC attempted on mismatched core")
		}
	}
}

func TestRealWorktrunkCreationReuseAndRecovery(t *testing.T) {
	f := setup(t)
	if err := os.WriteFile(filepath.Join(f.Repo, "staged.txt"), []byte("keep staged"), 0600); err != nil {
		t.Fatal(err)
	}
	f.Git(t, "add", "staged.txt")
	if err := os.WriteFile(filepath.Join(f.Repo, "untracked.txt"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	before := f.Git(t, "status", "--porcelain")
	head := f.Git(t, "rev-parse", "HEAD")
	r := f.prepare(t, "new", "refs/heads/main", "feature/example")
	result, err := create(r)
	if err != nil || result.Kind != "created" || result.Error != "" {
		t.Fatalf("create: %+v %v", result, err)
	}
	if r.Path != filepath.Join(f.Home, ".herdr", "worktrees", "sample", "feature-example") {
		t.Fatal(r.Path)
	}
	if f.Git(t, "status", "--porcelain") != before || f.Git(t, "rev-parse", "HEAD") != head || f.Git(t, "symbolic-ref", "HEAD") != "refs/heads/main" {
		t.Fatal("primary checkout changed")
	}
	again := f.prepare(t, "existing", "refs/heads/feature/example", "")
	if !again.Reuse || again.Path != r.Path {
		t.Fatalf("reuse: %+v", again)
	}
	result, err = create(again)
	if err != nil || result.Kind != "created" {
		t.Fatalf("reuse: %+v %v", result, err)
	}
	if _, err = worktree.Git(r.Path, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "later"); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(f.Repo, "package.json"), []byte(`{"name":"changed"}`), 0600); err != nil {
		t.Fatal(err)
	}
	r.Project.Basename = "old-name"
	if got := worktree.Inspect(r, true); got.Kind != "created" {
		t.Fatalf("recovery must accept later commit/name metadata: %+v", got)
	}
	f.Git(t, "branch", "existing-only", "main")
	existing := f.prepare(t, "existing", "refs/heads/existing-only", "")
	result, err = create(existing)
	if err != nil || result.Kind != "created" || result.Error != "" {
		t.Fatalf("existing creation: %+v %v", result, err)
	}
}

func TestCoreFreshSessionsAttemptRetryAndLocalIdentity(t *testing.T) {
	f := setup(t)
	r := f.prepare(t, "existing", "refs/heads/main", "")
	state := fixtureCore{Terminals: []terminal{{Address: "remote/t1", State: "live", Cwd: f.Repo, Labels: map[string]string{"herdr.space": "remote"}}, {Address: "t2", State: "live", Cwd: f.Repo, Labels: map[string]string{"herdr.space": "stale"}}, {Address: "t3", State: "live", Cwd: f.Root, Labels: map[string]string{"herdr.space": "matching"}}}}
	state.Terminals[1].Foreground.Cwd = f.Root
	state.Terminals[2].Foreground.Cwd = f.Repo
	raw, _ := json.Marshal(state)
	_ = os.WriteFile(f.state, raw, 0600)
	r.Attempt = "attempt-one"
	first, err := openCheckout(r)
	if err != nil {
		t.Fatal(err)
	}
	if first.Space != "matching" {
		t.Fatalf("wrong space: %+v", first)
	}
	retry, err := openCheckout(r)
	if err != nil || retry != first {
		t.Fatalf("retry: %+v %v", retry, err)
	}
	r.Attempt = "attempt-two"
	second, err := openCheckout(r)
	if err != nil {
		t.Fatal(err)
	}
	if second.Terminal == first.Terminal || second.Tab == first.Tab || second.Space != first.Space {
		t.Fatalf("not fresh: %+v %+v", first, second)
	}
	state = f.core(t)
	if len(state.Terminals) != 5 {
		t.Fatal(len(state.Terminals))
	}
	for _, call := range state.Calls {
		params := call["params"].(map[string]any)
		if _, ok := params["on"]; ok {
			t.Fatal("remote routing")
		}
		if call["method"] == "terminal.run" && params["no_parent"] != true {
			t.Fatal("inherited parent")
		}
	}
	t.Setenv("WL_FIXTURE_FAIL_RUN", "1")
	r.Attempt = "attempt-failing"
	if _, err = openCheckout(r); err == nil || !strings.Contains(err.Error(), "checkout preserved at "+r.Path) {
		t.Fatalf("missing preserved path: %v", err)
	}
}

func TestWorktreeOpeningEnsuresCanonicalShellSpaceWithoutDuplicates(t *testing.T) {
	f := setup(t)
	r := f.prepare(t, "new", "refs/heads/main", "nested")
	result, err := create(r)
	if err != nil || result.Kind != "created" || result.Error != "" {
		t.Fatalf("create: %+v %v", result, err)
	}
	r.Attempt = "target-attempt"
	r.Launch = worktree.Launch{Key: "codex", Argv: []string{"git"}, Prompt: "Review the target checkout."}
	first, err := openCheckout(r)
	if err != nil {
		t.Fatal(err)
	}
	state := f.core(t)
	if len(state.Terminals) != 2 {
		t.Fatalf("want canonical and worktree terminals: %+v", state.Terminals)
	}
	canonical, target := state.Terminals[0], state.Terminals[1]
	if canonical.Cwd != f.Repo || canonical.Labels["herdr.space"] == "" || canonical.Labels["herdr.tab"] == "" || canonical.Labels["herdr-worktree-launcher.program"] != "shell" {
		t.Fatalf("canonical shell: %+v", canonical)
	}
	if target.Cwd != r.Path || target.Address != first.Terminal || target.Labels["herdr.space"] == canonical.Labels["herdr.space"] || target.Labels["herdr-worktree-launcher.program"] != "codex" {
		t.Fatalf("target: %+v", target)
	}
	runs := []map[string]any{}
	for _, call := range state.Calls {
		if call["method"] == "terminal.run" {
			runs = append(runs, call["params"].(map[string]any))
		}
	}
	if len(runs) != 2 || len(runs[0]["argv"].([]any)) != 0 || len(runs[1]["argv"].([]any)) != 3 || runs[1]["argv"].([]any)[2] != r.Launch.Prompt {
		t.Fatalf("selected program must run only in target: %+v", runs)
	}
	for _, params := range runs {
		if params["no_parent"] != true || params["keep"] != true {
			t.Fatal(params)
		}
	}
	retry, err := openCheckout(r)
	if err != nil || retry != first || len(f.core(t).Terminals) != 2 {
		t.Fatalf("retry duplicates: %+v %v", retry, err)
	}
	r.Launch.Prompt = "Review a different task."
	second, err := openCheckout(r)
	if err != nil || second.Terminal == first.Terminal || len(f.core(t).Terminals) != 3 {
		t.Fatalf("changed prompt reused the old terminal or duplicated canonical: %+v %v", second, err)
	}
	state = f.core(t)
	state.Terminals[0].State = "finished"
	raw, _ := json.Marshal(state)
	_ = os.WriteFile(f.state, raw, 0600)
	if _, err = openCheckout(r); err != nil {
		t.Fatal(err)
	}
	if len(f.core(t).Terminals) != 4 {
		t.Fatal("retry did not restore missing canonical space")
	}
}

func TestAPIShapesProgramsAndSafePaths(t *testing.T) {
	f := setup(t)
	value, err := API(worktree.Input{Operation: "context"})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(value)
	if !strings.Contains(string(raw), `"protocol":1`) || !strings.Contains(string(raw), `"machine":null`) {
		t.Fatal(string(raw))
	}
	if value.(map[string]any)["initial_prompt"] != true {
		t.Fatal("context must advertise initial prompt support")
	}
	refs, err := worktree.Choices(f.Project)
	if err != nil || len(refs) != 1 || refs[0].Checkout == nil {
		t.Fatalf("refs %+v %v", refs, err)
	}
	r := f.prepare(t, "new", "refs/heads/main", "absent")
	if got := worktree.Inspect(r, true); got.Kind != "absent" {
		t.Fatal(got)
	}
	if err = os.MkdirAll(filepath.Join(f.Home, ".herdr"), 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(f.Root, filepath.Join(f.Home, ".herdr", "worktrees")); err != nil {
		t.Fatal(err)
	}
	if _, err = prepare(worktree.Input{Project: f.Project, Action: "new", Ref: "refs/heads/main", Name: "unsafe"}); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("symlink: %v", err)
	}
	ps := worktree.Programs([]worktree.Program{{Key: "codex", Name: "Custom", Run: []string{"git", "custom"}}})
	if ps[4].Name != "Custom" || !ps[4].Installed || ps[4].Run[1] != "custom" {
		t.Fatal(ps)
	}
}

func TestSelectionValidatesOnlyTheCurrentProjectAgainstItsRoot(t *testing.T) {
	f := setup(t)
	in := worktree.Input{Operation: "selection", Path: f.Repo}
	in.Config.ProjectRoot = filepath.Dir(f.Repo)
	value, err := API(in)
	if err != nil {
		t.Fatal(err)
	}
	selected := value.(map[string]any)
	p := selected["project"].(worktree.Project)
	if p.ID != f.Project.ID || p.Root != in.Config.ProjectRoot || p.Explicit || p.Label != filepath.Base(f.Repo) || selected["ref"] != "refs/heads/main" {
		t.Fatalf("selection: %+v", selected)
	}
	for _, root := range []string{f.Home, f.Repo} {
		in.Config.ProjectRoot = root
		if _, err = API(in); err == nil {
			t.Fatalf("accepted project outside discovery scope %q", root)
		}
	}
	blocked := filepath.Join(filepath.Dir(f.Repo), "node_modules", "excluded")
	if _, err = worktree.Command("", "git", "init", "-b", "main", blocked); err != nil {
		t.Fatal(err)
	}
	in.Path = blocked
	in.Config.ProjectRoot = filepath.Dir(f.Repo)
	if _, err = API(in); err == nil || !strings.Contains(err.Error(), "excluded") {
		t.Fatalf("accepted excluded current project: %v", err)
	}
}

func TestRemoteBranchTracksAndExistingExternalPathStays(t *testing.T) {
	f := setup(t)
	head := f.Git(t, "rev-parse", "HEAD")
	f.Git(t, "update-ref", "refs/remotes/origin/remote-feature", head)
	r := f.prepare(t, "existing", "refs/remotes/origin/remote-feature", "")
	result, err := create(r)
	if err != nil || result.Kind != "created" || result.Error != "" {
		t.Fatalf("remote create: %+v %v", result, err)
	}
	upstream, err := worktree.Git(r.Path, "for-each-ref", "--format=%(upstream)", "refs/heads/remote-feature")
	if err != nil || upstream != "refs/remotes/origin/remote-feature" {
		t.Fatalf("upstream %q %v", upstream, err)
	}
	f.Git(t, "branch", "external", "main")
	external := filepath.Join(f.Root, "external checkout")
	if _, err = worktree.Command(f.Repo, "wt", "switch", "external", "--path", external, "--no-cd", "--no-hooks", "--format=json"); err != nil {
		t.Fatal(err)
	}
	reuse := f.prepare(t, "existing", "refs/heads/external", "")
	if !reuse.Reuse || reuse.Path != external {
		t.Fatalf("external path moved: %+v", reuse)
	}
	result, err = create(reuse)
	if err != nil || result.Kind != "created" {
		t.Fatalf("external reuse: %+v %v", result, err)
	}
}

func TestNamingReadsPrimaryMetadataAndDiscoverySkipsIgnored(t *testing.T) {
	f := setup(t)
	f.Git(t, "remote", "remove", "origin")
	if err := os.WriteFile(filepath.Join(f.Repo, "package.json"), []byte(`{"name":"@scope/primary-name"}`), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := worktree.LookupProject(f.Repo, "")
	if err != nil || p.Basename != "primary-name" {
		t.Fatalf("package name %+v %v", p, err)
	}
	if err = os.Remove(filepath.Join(f.Repo, "package.json")); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(f.Repo, "pyproject.toml"), []byte("[tool.poetry]\nname = 'poetry-name'\n[project]\nname = \"project-name\" # static\n"), 0600); err != nil {
		t.Fatal(err)
	}
	p, err = worktree.LookupProject(f.Repo, "")
	if err != nil || p.Basename != "project-name" {
		t.Fatalf("python name %+v %v", p, err)
	}
	rows, err := worktree.Discover(filepath.Join(f.Root, "projects"))
	if err != nil || len(rows) != 1 || rows[0].ID != f.Project.ID {
		t.Fatalf("discovery %+v %v", rows, err)
	}
}

func TestDiscoveryLiteralPathsIgnoresBrokenMarkersAndDeduplicates(t *testing.T) {
	f := setup(t)
	root := filepath.Join(f.Root, "projects")
	initRepo := func(path string) {
		t.Helper()
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatal(err)
		}
		if _, err := worktree.Git(path, "init", "-b", "main"); err != nil {
			t.Fatal(err)
		}
	}
	other := filepath.Join(root, "literal ; $(no-shell)", "sample checkout")
	initRepo(other)
	initRepo(filepath.Join(root, "node_modules", "hidden"))
	initRepo(filepath.Join(f.Repo, "ignored"))
	if err := os.WriteFile(filepath.Join(f.Repo, ".gitignore"), []byte("ignored/\n"), 0600); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(root, "broken")
	nested := filepath.Join(broken, "healthy")
	initRepo(nested)
	if err := os.WriteFile(filepath.Join(broken, ".git"), []byte("gitdir: ../missing\n"), 0600); err != nil {
		t.Fatal(err)
	}
	f.Git(t, "branch", "linked")
	linked := filepath.Join(root, "linked")
	if _, err := worktree.Command(f.Repo, "wt", "switch", "linked", "--path", linked, "--no-hooks", "--no-cd", "--format=json"); err != nil {
		t.Fatal(err)
	}
	if _, err := worktree.Git(root, "init", "--bare", "bare.git"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "native-jj", ".jj"), 0755); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	rows, err := worktree.Discover(root)
	t.Logf("four-worker discovery of mixed fixture (3 primary repositories, ignored/pruned/bare/broken/linked entries): %s", time.Since(started))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("discovery %+v", rows)
	}
	seen := map[string]bool{}
	for _, p := range rows {
		seen[p.Path] = true
	}
	for _, path := range []string{f.Repo, other, nested} {
		if !seen[path] {
			t.Fatalf("missing %s: %+v", path, rows)
		}
	}
	alias := filepath.Join(f.Root, "alias")
	if err := os.Symlink(f.Repo, alias); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(f.Repo, "sub")
	if err := os.Mkdir(sub, 0755); err != nil {
		t.Fatal(err)
	}
	result, err := API(worktree.Input{Operation: "identities", Paths: []string{alias, sub, linked, nested, f.Home, "invalid\npath"}})
	if err != nil {
		t.Fatal(err)
	}
	ids := result.(map[string]worktree.Identity)
	if len(ids) != 4 || ids[alias].Top != f.Repo || ids[sub].ID != f.Project.ID || ids[linked].Top != linked || ids[nested].ID == f.Project.ID {
		t.Fatalf("identities %+v", ids)
	}
}

func TestValidationReconciliationAndLiteralBranchNames(t *testing.T) {
	f := setup(t)
	for _, name := range []string{"", "bad name", "-bad", "@{-1}", "main"} {
		if _, err := prepare(worktree.Input{Project: f.Project, Action: "new", Ref: "refs/heads/main", Name: name}); err == nil {
			t.Fatalf("accepted branch %q", name)
		}
	}
	r := f.prepare(t, "new", "refs/heads/main", "feature/$(literal);safe")
	result, err := create(r)
	if err != nil || result.Kind != "created" || result.Error != "" {
		t.Fatalf("literal create %+v %v", result, err)
	}
	if _, err = prepare(worktree.Input{Project: f.Project, Action: "new", Ref: "refs/heads/main", Name: "feature-literal-safe"}); err == nil {
		t.Fatal("slug collision accepted")
	}
	if _, err = worktree.Git(r.Path, "checkout", "-b", "changed-branch"); err != nil {
		t.Fatal(err)
	}
	if result = worktree.Inspect(r, true); result.Kind != "partial" {
		t.Fatalf("wrong branch accepted %+v", result)
	}
	r.Project.ID = "replaced"
	if result = worktree.Inspect(r, true); result.Kind != "partial" {
		t.Fatal("replacement accepted")
	}
	f.Git(t, "branch", "namespace/existing")
	conflict := f.prepare(t, "new", "refs/heads/main", "namespace")
	result, err = create(conflict)
	if err != nil || result.Kind != "absent" || result.Error == "" {
		t.Fatalf("namespace conflict %+v %v", result, err)
	}
	f.Git(t, "branch", "free")
	pending := f.prepare(t, "existing", "refs/heads/free", "")
	elsewhere := filepath.Join(f.Root, "elsewhere")
	if _, err = worktree.Command(f.Repo, "wt", "switch", "free", "--path", elsewhere, "--no-hooks", "--no-cd", "--format=json"); err != nil {
		t.Fatal(err)
	}
	result, err = create(pending)
	if err != nil || result.Kind != "absent" {
		t.Fatalf("moved eligibility %+v %v", result, err)
	}
	if _, err = os.Stat(pending.Path); !os.IsNotExist(err) {
		t.Fatal("created fallback checkout")
	}
}

func TestWorktrunkFailureRetainsCheckoutOrBranchArtifact(t *testing.T) {
	f := setup(t)
	testBinary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(f.Bin, "wt")); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(testBinary, filepath.Join(f.Bin, "wt")); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"nonzero", "branch-only"} {
		t.Setenv("WL_FIXTURE_WT_FAILURE", mode)
		r := f.prepare(t, "new", "refs/heads/main", mode)
		result, err := create(r)
		if err != nil {
			t.Fatal(err)
		}
		expected := "created"
		if mode == "branch-only" {
			expected = "partial"
		}
		if result.Kind != expected || result.WorktreeCreated != (mode == "nonzero") || result.Error == "" {
			t.Fatalf("%s: %+v", mode, result)
		}
		if f.Git(t, "branch", "--list", mode) == "" {
			t.Fatal("branch deleted")
		}
		if mode == "nonzero" {
			if _, err = worktree.Identify(r.Path); err != nil {
				t.Fatal("checkout lost", err)
			}
		}
	}
}

func TestFetchSelectedRemotePreservesDirtyPrimaryAndRejectsStaleProject(t *testing.T) {
	f := setup(t)
	origin := filepath.Join(f.Root, "sample.git")
	upstream := filepath.Join(f.Root, "upstream.git")
	for _, path := range []string{origin, upstream} {
		if _, err := worktree.Command(f.Root, "git", "clone", "--bare", f.Repo, path); err != nil {
			t.Fatal(err)
		}
	}
	f.Git(t, "remote", "set-url", "origin", origin)
	f.Git(t, "remote", "add", "upstream", upstream)
	for _, path := range []string{origin, upstream} {
		if _, err := worktree.Git(path, "branch", "fresh", "main"); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(f.Repo, "tracked"), []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	f.Git(t, "add", "tracked")
	f.Git(t, "commit", "-m", "tracked")
	if err := os.WriteFile(filepath.Join(f.Repo, "tracked"), []byte("staged"), 0600); err != nil {
		t.Fatal(err)
	}
	f.Git(t, "add", "tracked")
	if err := os.WriteFile(filepath.Join(f.Repo, "tracked"), []byte("unstaged"), 0600); err != nil {
		t.Fatal(err)
	}
	before := []string{f.Git(t, "rev-parse", "HEAD"), f.Git(t, "status", "--porcelain"), f.Git(t, "diff"), f.Git(t, "diff", "--cached")}
	value, err := API(worktree.Input{Operation: "fetch", Project: f.Project, Remote: "origin"})
	if err != nil {
		t.Fatal(err)
	}
	refs := value.([]worktree.Ref)
	found := false
	for _, r := range refs {
		if r.Ref == "refs/remotes/origin/fresh" {
			found = true
		}
		if r.Ref == "refs/remotes/upstream/fresh" {
			t.Fatal("fetched unrelated remote")
		}
	}
	if !found {
		t.Fatal("missing fetched branch")
	}
	after := []string{f.Git(t, "rev-parse", "HEAD"), f.Git(t, "status", "--porcelain"), f.Git(t, "diff"), f.Git(t, "diff", "--cached")}
	if fmt.Sprint(before) != fmt.Sprint(after) {
		t.Fatal("fetch changed primary checkout")
	}
	if _, err = API(worktree.Input{Operation: "fetch", Project: f.Project, Remote: "--all"}); err == nil {
		t.Fatal("option accepted as remote")
	}
	stale := f.Project
	stale.ID = "replaced"
	if _, err = API(worktree.Input{Operation: "fetch", Project: stale, Remote: "origin"}); err == nil {
		t.Fatal("stale identity accepted")
	}
	f.Git(t, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	refs, err = worktree.Choices(f.Project)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range refs {
		if r.Ref == "refs/remotes/origin/HEAD" {
			t.Fatal("symbolic ref exposed")
		}
		if r.Ref == "refs/remotes/origin/main" && r.Reason == "" {
			t.Fatal("remote collision allowed")
		}
	}
}

func TestDiscoverySkipsUnreadableContentsInsideARepository(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}
	f := setup(t)
	blocked := filepath.Join(f.Repo, "database-data")
	if err := os.Mkdir(blocked, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(blocked, 0700) })
	rows, err := worktree.Discover(filepath.Join(f.Root, "projects"))
	if err != nil || len(rows) != 1 || rows[0].Path != f.Repo {
		t.Fatalf("repository contents blocked discovery: %+v %v", rows, err)
	}
}

func TestDiscoverySkipsUnsupportedLayoutsWithoutHidingHealthyProjects(t *testing.T) {
	f := setup(t)
	root := filepath.Join(f.Root, "projects")
	bare := filepath.Join(root, "bare-layout", ".bare")
	linked := filepath.Join(root, "bare-layout", "main")
	if err := os.MkdirAll(filepath.Dir(bare), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := worktree.Command(root, "git", "clone", "--bare", f.Repo, bare); err != nil {
		t.Fatal(err)
	}
	if _, err := worktree.Command(root, "git", "--git-dir", bare, "worktree", "add", linked, "main"); err != nil {
		t.Fatal(err)
	}
	unsafe := filepath.Join(root, "unsafe-origin")
	if _, err := worktree.Command(root, "git", "clone", f.Repo, unsafe); err != nil {
		t.Fatal(err)
	}
	if _, err := worktree.Git(unsafe, "remote", "set-url", "origin", ".git"); err != nil {
		t.Fatal(err)
	}
	rows, err := worktree.Discover(root)
	if err != nil || len(rows) != 1 || rows[0].Path != f.Repo {
		t.Fatalf("unsupported layout blocked discovery: %+v %v", rows, err)
	}
	for _, path := range []string{linked, unsafe} {
		if _, err := worktree.LookupProject(path, ""); err == nil {
			t.Fatalf("explicit unsupported checkout should still report an error: %s", path)
		}
	}
}

func TestUnreadableDiscoveryFailsWithoutPartialList(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}
	f := setup(t)
	blocked := filepath.Join(f.Root, "projects", "blocked")
	if err := os.Mkdir(blocked, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(blocked, 0700) })
	if _, err := worktree.Discover(filepath.Join(f.Root, "projects")); err == nil {
		t.Fatal("unreadable directory returned partial list")
	}
	if err := os.Chmod(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(f.Repo, ".git", "config")
	if err := os.Chmod(config, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(config, 0600) })
	if _, err := worktree.Discover(filepath.Join(f.Root, "projects")); err == nil {
		t.Fatal("Git permission failure returned partial list")
	}
}

func TestManifestBoundsOriginFormsAndPrimaryNaming(t *testing.T) {
	f := setup(t)
	for _, url := range []string{"https://code.example.invalid/team/repository.git", "ssh://git@code.example.invalid/team/repository.git/", "git@code.example.invalid:repository.git", "/srv/git/repository.git", "https://code.example.invalid/team/repository.git?transport=fixture"} {
		f.Git(t, "remote", "set-url", "origin", url)
		p, err := worktree.LookupProject(f.Repo, "")
		if err != nil || p.Basename != "repository" {
			t.Fatalf("origin %s: %+v %v", url, p, err)
		}
	}
	f.Git(t, "remote", "remove", "origin")
	if err := os.WriteFile(filepath.Join(f.Repo, "pyproject.toml"), []byte("[project]\nname='python-app'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{"{broken", "{}", "null", `{"name":"../../escape"}`, `{"name":"."}`, `{"name":"bad/name"}`, `{"name":3}`, "\x00{\"name\":\"binary\"}", string([]byte{0xff}), `{"name":"too-big","description":"` + strings.Repeat("x", 65536) + `"}`} {
		if err := os.WriteFile(filepath.Join(f.Repo, "package.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		p, err := worktree.LookupProject(f.Repo, "")
		if err != nil || p.Basename != "python-app" {
			t.Fatalf("invalid package metadata yielded %+v, %v", p, err)
		}
	}
	if err := os.WriteFile(filepath.Join(f.Repo, "package.json"), []byte("\ufeff{\"name\":\"@team/primary-name\"}"), 0600); err != nil {
		t.Fatal(err)
	}
	f.Git(t, "branch", "linked-metadata")
	linked := filepath.Join(f.Root, "linked metadata")
	if _, err := worktree.Command(f.Repo, "wt", "switch", "linked-metadata", "--path", linked, "--no-cd", "--no-hooks", "--format=json"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(linked, "package.json"), []byte(`{"name":"unrelated-checkout-name"}`), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := worktree.LookupProject(linked, "")
	if err != nil || p.Path != f.Repo || p.Basename != "primary-name" {
		t.Fatalf("linked naming %+v %v", p, err)
	}
}

func TestUnavailableCoreRefusesBeforeMutation(t *testing.T) {
	f := setup(t)
	r := f.prepare(t, "new", "refs/heads/main", "offline")
	t.Setenv("WL_FIXTURE_CORE_OFFLINE", "1")
	if _, err := create(r); err == nil || !strings.Contains(err.Error(), "not running") {
		t.Fatalf("unavailable core: %v", err)
	}
	if f.Git(t, "branch", "--list", "offline") != "" {
		t.Fatal("branch created without reachable core")
	}
	if _, err := os.Stat(r.Path); !os.IsNotExist(err) {
		t.Fatal("destination created without reachable core")
	}
	if len(f.core(t).Calls) != 0 {
		t.Fatal("core RPC used after unavailable status")
	}
}

func TestWorktrunkProjectHooksAreSkipped(t *testing.T) {
	f := setup(t)
	if err := os.MkdirAll(filepath.Join(f.Repo, ".config"), 0755); err != nil {
		t.Fatal(err)
	}
	config := "[pre-start]\nmarker = \"touch {{ repo_path }}/hook-marker\"\n"
	if err := os.WriteFile(filepath.Join(f.Repo, ".config", "wt.toml"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	f.Git(t, "add", ".config/wt.toml")
	f.Git(t, "commit", "-m", "fixture hook")
	if _, err := worktree.Command(f.Repo, "wt", "hook", "pre-start", "--yes"); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(f.Repo, "hook-marker")
	if err := os.Remove(marker); err != nil {
		t.Fatalf("configured hook did not execute: %v", err)
	}
	r := f.prepare(t, "new", "refs/heads/main", "without-hooks")
	result, err := create(r)
	if err != nil || result.Kind != "created" || result.Error != "" {
		t.Fatalf("create with configured hook: %+v %v", result, err)
	}
	for _, path := range []string{marker, filepath.Join(r.Path, "hook-marker")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("project hook executed during creation: %s", path)
		}
	}
}

func TestSymlinkedHomeCreatesVerifiableWorktree(t *testing.T) {
	f := setup(t)
	alias := filepath.Join(f.Root, "home-alias")
	if err := os.Symlink(f.Home, alias); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", alias)
	r := f.prepare(t, "new", "refs/heads/main", "linked-home")
	if r.Path != filepath.Join(f.Home, ".herdr", "worktrees", "sample", "linked-home") {
		t.Fatalf("destination is not canonical: %s", r.Path)
	}
	result, err := create(r)
	if err != nil || result.Kind != "created" {
		t.Fatalf("create: %+v %v", result, err)
	}
	if inspected := worktree.Inspect(r, true); inspected.Kind != "created" {
		t.Fatalf("inspect: %+v", inspected)
	}
}

func TestConfiguredWorktreeRootCreatesOutsideHomeAndReusesItsCheckout(t *testing.T) {
	f := setup(t)
	root := filepath.Join(f.Root, "shared-worktrees")
	configDir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "herdr-worktree-launcher")
	for _, path := range []string{root, configDir} {
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatal(err)
		}
	}
	config, _ := json.Marshal(map[string]string{"worktree_root": root})
	if err := os.WriteFile(filepath.Join(configDir, "config.json"), config, 0600); err != nil {
		t.Fatal(err)
	}
	r := f.prepare(t, "new", "refs/heads/main", "configured")
	if r.Path != filepath.Join(root, "sample", "configured") {
		t.Fatalf("configured destination: %s", r.Path)
	}
	result, err := create(r)
	if err != nil || result.Kind != "created" {
		t.Fatalf("create: %+v %v", result, err)
	}
	other := filepath.Join(f.Root, "other-worktrees")
	if err := os.Mkdir(other, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HERDR_WORKTREE_ROOT", other)
	reused := f.prepare(t, "existing", "refs/heads/configured", "")
	if !reused.Reuse || reused.Path != r.Path {
		t.Fatalf("existing checkout moved after root change: %+v", reused)
	}
	if inspected := worktree.Inspect(r, true); inspected.Kind != "created" {
		t.Fatalf("inspect after root change: %+v", inspected)
	}
	preview := f.prepare(t, "new", "refs/heads/main", "environment")
	if preview.Path != filepath.Join(other, "sample", "environment") {
		t.Fatalf("environment override: %s", preview.Path)
	}
	if _, err := os.Stat(preview.Path); !os.IsNotExist(err) {
		t.Fatal("preparing created a directory")
	}
}

func TestWorktreeRootConfigurationErrorsStopBeforeCreation(t *testing.T) {
	for _, value := range []string{`{invalid`, `{"worktree_root":"relative"}`, `{"worktree_root":"/missing-worktree-root-fixture"}`} {
		t.Run(value, func(t *testing.T) {
			f := setup(t)
			dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "herdr-worktree-launcher")
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(value), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := prepare(worktree.Input{Project: f.Project, Action: "new", Ref: "refs/heads/main", Name: "blocked"}); err == nil {
				t.Fatal("invalid configuration accepted")
			}
			if f.Git(t, "branch", "--list", "blocked") != "" {
				t.Fatal("branch created with invalid configuration")
			}
		})
	}
}

func TestWorktreeRootChangesAndSymlinkedChildrenRefuseCreation(t *testing.T) {
	f := setup(t)
	first, second := filepath.Join(f.Root, "first-store"), filepath.Join(f.Root, "second-store")
	for _, path := range []string{first, second} {
		if err := os.Mkdir(path, 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HERDR_WORKTREE_ROOT", first)
	r := f.prepare(t, "new", "refs/heads/main", "changed-root")
	t.Setenv("HERDR_WORKTREE_ROOT", second)
	result, err := create(r)
	if err != nil || result.Kind != "absent" || !strings.Contains(result.Error, "changed") {
		t.Fatalf("changed root: %+v %v", result, err)
	}
	if f.Git(t, "branch", "--list", "changed-root") != "" {
		t.Fatal("branch created after root changed")
	}
	t.Setenv("HERDR_WORKTREE_ROOT", first)
	if err := os.Symlink(second, filepath.Join(first, f.Project.Basename)); err != nil {
		t.Fatal(err)
	}
	if _, err := prepare(worktree.Input{Project: f.Project, Action: "new", Ref: "refs/heads/main", Name: "symlinked"}); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("symlink accepted: %v", err)
	}
	entries, err := os.ReadDir(second)
	if err != nil || len(entries) != 0 {
		t.Fatalf("symlink target changed: %v %v", entries, err)
	}
}

func TestExplicitCheckoutBypassesOnlyDiscoveryFilters(t *testing.T) {
	for _, mode := range []string{"pruned", "ignored"} {
		t.Run(mode, func(t *testing.T) {
			f := setup(t)
			if mode == "pruned" {
				next := filepath.Join(f.Root, "build")
				if err := os.Rename(f.Repo, next); err != nil {
					t.Fatal(err)
				}
				f.Repo = next
			} else {
				if _, err := worktree.Git(f.Root, "init"); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(f.Root, ".gitignore"), []byte("*\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			discovered, err := worktree.LookupProject(f.Repo, f.Root)
			if err != nil {
				t.Fatal(err)
			}
			if err := worktree.ValidateProject(discovered); err == nil || !strings.Contains(err.Error(), "excluded") {
				t.Fatalf("discovery filter missing: %v", err)
			}
			opened, _, err := Run(map[string]string{"checkout": f.Repo}, map[string]bool{"json": true}, []string{"open", "main"}, "", bufio.NewReader(strings.NewReader("")))
			if err != nil {
				t.Fatal(err)
			}
			if opened.(OpenResult).Path != f.Repo {
				t.Fatalf("wrong explicit checkout: %+v", opened)
			}
		})
	}
}

func TestCoreListFailureReportsUnstartedCreation(t *testing.T) {
	f := setup(t)
	r := f.prepare(t, "new", "refs/heads/main", "list-failed")
	t.Setenv("WL_FIXTURE_FAIL_LIST", "1")
	_, err := create(r)
	var detail *worktree.Failure
	if !errors.As(err, &detail) || detail.Kind != "core_unavailable" {
		t.Fatalf("wrong pre-creation failure: %v", err)
	}
	if f.Git(t, "branch", "--list", "list-failed") != "" {
		t.Fatal("branch created")
	}
	if _, err := os.Stat(r.Path); !os.IsNotExist(err) {
		t.Fatal("destination created")
	}
}

func TestWorktrunkUnclosedPipesHaveBoundedWaitAndUncertainOutcome(t *testing.T) {
	f := setup(t)
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(f.Bin, "wt")); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(binary, filepath.Join(f.Bin, "wt")); err != nil {
		t.Fatal(err)
	}
	pidFile := filepath.Join(f.Root, "child.pid")
	t.Setenv("WL_FIXTURE_WT_FAILURE", "held-pipes")
	t.Setenv("WL_FIXTURE_CHILD_PID", pidFile)
	t.Cleanup(func() {
		if raw, err := os.ReadFile(pidFile); err == nil {
			var pid int
			if _, err := fmt.Sscan(string(raw), &pid); err == nil && pid > 0 {
				if child, err := os.FindProcess(pid); err == nil {
					_ = child.Kill()
				}
			}
		}
	})
	r := f.prepare(t, "new", "refs/heads/main", "uncertain")
	start := time.Now()
	result, err := create(r)
	if err != nil || result.Kind != "partial" || result.Error == "" {
		t.Fatalf("uncertain outcome: %+v %v", result, err)
	}
	if time.Since(start) >= 15*time.Second {
		t.Fatal("waited for the descendant instead of bounding the pipe wait")
	}
}
