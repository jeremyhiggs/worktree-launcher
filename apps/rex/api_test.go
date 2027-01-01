package rex

import (
	"bytes"
	"encoding/json"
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

func TestRexMatchesRepositoryNamesAndPaths(t *testing.T) {
	candidates := []string{"sync-engine\t/projects/platform/sync-engine", "sync-editor\t/projects/ui/sync-editor", "API\t/projects/platform/API"}
	for _, test := range []struct {
		query string
		want  []int
	}{
		{"syne plat", []int{1}},
		{"API plat", []int{3}},
		{"ui", []int{2}},
		{"missing", []int{}},
		{"", []int{1, 2, 3}},
	} {
		t.Run(test.query, func(t *testing.T) {
			request, err := json.Marshal(map[string]any{
				"query": test.query, "candidates": candidates,
			})
			if err != nil {
				t.Fatal(err)
			}
			value, err := RepositoryMatches(bytes.NewReader(request))
			if err != nil || !slices.Equal(value, test.want) {
				t.Fatalf("repository matches = %v, %v; want %v", value, err, test.want)
			}
		})
	}
}

func TestSlowStatusLeavesVerifiedWorktreesSelectable(t *testing.T) {
	f := testfixture.Setup(t)
	other := filepath.Join(t.TempDir(), "linked")
	if _, err := worktree.Git(f.Repo, "worktree", "add", "-b", "linked", other); err != nil {
		t.Fatal(err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	t.Setenv("WLR_TEST_GIT", git)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(`#!/bin/sh
if [ "$3" = core.fsmonitor=false ] && [ "$4" = status ]; then
  exec /bin/sleep 60
fi
exec "$WLR_TEST_GIT" "$@"
`), 0700); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	inventory, err := api(worktree.Input{Operation: "workspaces", Path: f.Repo})
	if err != nil {
		t.Fatal(err)
	}
	rows := inventory.(map[string]any)["checkouts"].([]worktree.CheckoutStatus)
	if len(rows) != 2 || rows[0].Status != "Status unavailable" || rows[1].Branch != "linked" || rows[1].Status != "Status unavailable" {
		t.Fatalf("expected two selectable worktrees with unavailable status, got %v", rows)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("optional status scans held the inventory for %v", elapsed)
	}
}

func TestRexCapabilities(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	capabilities := func() map[string]any {
		t.Helper()
		value, err := api(worktree.Input{Operation: "capabilities"})
		if err != nil {
			t.Fatal(err)
		}
		return value.(map[string]any)
	}
	missing := capabilities()
	if missing["protocol"] != 1 || missing["git"] != false || missing["worktrunk"] != false || len(missing["agents"].([]string)) != 0 {
		t.Fatalf("unexpected missing-tool capabilities: %+v", missing)
	}
	for _, name := range []string{"git", "codex"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	partial := capabilities()
	if partial["git"] != true || partial["worktrunk"] != false || strings.Join(partial["agents"].([]string), ",") != "Codex" {
		t.Fatalf("unexpected partial capabilities: %+v", partial)
	}
	if err := os.WriteFile(filepath.Join(bin, "wt"), []byte("#!/bin/sh\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if ready := capabilities(); ready["worktrunk"] != true {
		t.Fatalf("Worktrunk not detected: %+v", ready)
	}
}

func TestRexCheckoutSelection(t *testing.T) {
	f := testfixture.Setup(t)
	projectRoot := filepath.Dir(f.Repo)
	for _, test := range []struct {
		name, root, label string
		manual, explicit  bool
	}{
		{name: "current checkout in project root", root: projectRoot, label: filepath.Base(f.Repo)},
		{name: "current checkout outside project root", root: f.Home, label: f.Project.Label, explicit: true},
		{name: "manual checkout", root: projectRoot, label: f.Project.Label, manual: true, explicit: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			value, err := api(worktree.Input{
				Operation: "selection",
				Path:      f.Repo,
				Config:    worktree.Config{ProjectRoot: test.root},
				Explicit:  test.manual,
			})
			if err != nil {
				t.Fatal(err)
			}
			selection := value.(map[string]any)
			project := selection["project"].(worktree.Project)
			if project.Label != test.label || project.Explicit != test.explicit {
				t.Fatalf("unexpected project: %+v", project)
			}
			if selection["checkout"] != f.Repo || selection["ref"] != "refs/heads/main" {
				t.Fatalf("unexpected checkout or ref: %+v", selection)
			}
		})
	}
}

func TestRexWorkspaceInventory(t *testing.T) {
	f := testfixture.Setup(t)
	linked := filepath.Join(f.Root, "linked checkout")
	detached := filepath.Join(f.Root, "detached")
	missing := filepath.Join(f.Root, "missing")
	f.Git(t, "worktree", "add", "-b", "feature/resume", linked)
	f.Git(t, "worktree", "add", "--detach", detached)
	f.Git(t, "worktree", "add", "--detach", missing)
	if err := os.Rename(missing, missing+"-moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(linked, "untracked"), []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	value, err := api(worktree.Input{Operation: "workspaces", Path: linked})
	if err != nil {
		t.Fatal(err)
	}
	inventory := value.(map[string]any)
	if inventory["host"] == "" {
		t.Fatal("missing host")
	}
	checkouts := map[string]worktree.CheckoutStatus{}
	for _, row := range inventory["checkouts"].([]worktree.CheckoutStatus) {
		checkouts[row.Path] = row
	}
	if len(checkouts) != 3 ||
		checkouts[f.Repo].Branch != "main" || checkouts[f.Repo].Status != "Clean" ||
		checkouts[linked].Branch != "feature/resume" || checkouts[linked].Status != "Dirty" ||
		checkouts[detached].Branch != "Detached HEAD" || checkouts[detached].Status != "Clean" {
		t.Fatalf("unexpected worktree inventory: %+v", checkouts)
	}
}

func TestRexWorktreeBackendWithoutHerdr(t *testing.T) {
	f := testfixture.Setup(t)
	t.Setenv("HC_SOCKET", "")
	t.Setenv("HC_SESSION", "")
	t.Setenv("HERDR_WORKTREE_ROOT", "/missing-herdr-worktree-root")
	if err := os.WriteFile(filepath.Join(f.Repo, "dirty.txt"), []byte("preserve me"), 0600); err != nil {
		t.Fatal(err)
	}
	before := f.Git(t, "status", "--porcelain")
	in := worktree.Input{Operation: "plan", Action: "new", Path: f.Repo, Name: "feature/rex"}
	value, err := api(in)
	if err != nil {
		t.Fatal(err)
	}
	plan := value.(worktree.Request)
	if plan.Ref != "refs/heads/main" || plan.Path != filepath.Join(f.Home, ".rex", "worktrees", "sample", "feature-rex") {
		t.Fatalf("unexpected Rex plan: %+v", plan)
	}
	if _, err := os.Lstat(plan.Path); !os.IsNotExist(err) {
		t.Fatalf("planning created the checkout: %v", err)
	}
	value, err = api(worktree.Input{Operation: "create", Request: plan, Launch: worktree.Launch{Key: "shell"}})
	if err != nil || value.(worktree.Result).Kind != "created" || !value.(worktree.Result).WorktreeCreated || value.(worktree.Result).Error != "" {
		t.Fatalf("Rex creation failed: %+v, %v", value, err)
	}
	if got := f.Git(t, "status", "--porcelain"); got != before || f.Git(t, "symbolic-ref", "HEAD") != "refs/heads/main" {
		t.Fatalf("primary checkout changed: %s", got)
	}
	value, err = api(worktree.Input{Operation: "plan", Action: "existing", Path: f.Repo, Ref: "feature/rex"})
	if err != nil || !value.(worktree.Request).Reuse || value.(worktree.Request).Path != plan.Path {
		t.Fatalf("existing Rex checkout was not reused: %+v, %v", value, err)
	}
	value, err = api(worktree.Input{Operation: "create", Request: value.(worktree.Request), Launch: worktree.Launch{Key: "shell"}})
	if err != nil || value.(worktree.Result).Kind != "created" || value.(worktree.Result).WorktreeCreated {
		t.Fatalf("Rex reuse must not report a new worktree: %+v, %v", value, err)
	}
	value, err = api(worktree.Input{Operation: "selection", Path: plan.Path, Explicit: true})
	if err != nil || value.(map[string]any)["checkout"] != plan.Path {
		t.Fatalf("linked checkout path was lost: %+v, %v", value, err)
	}
	if _, err = api(worktree.Input{Operation: "open", Request: plan}); err == nil {
		t.Fatal("Rex route exposed the Herdr open operation")
	}
}

func TestRexLocalOnlyBaseBranch(t *testing.T) {
	f := testfixture.Setup(t)
	// A fresh repo has a symbolic `HEAD` but no base commit.
	f.Repo = filepath.Join(f.Root, "projects", "new-repo")
	if err := os.Mkdir(f.Repo, 0700); err != nil {
		t.Fatal(err)
	}
	f.Git(t, "init", "-b", "main")
	value, err := api(worktree.Input{Operation: "selection", Path: f.Repo})
	if err != nil {
		t.Fatal(err)
	}
	selection := value.(map[string]any)
	project := selection["project"].(worktree.Project)
	if selection["ref"] != "refs/heads/main" {
		t.Fatalf("expected symbolic main, got %+v", selection)
	}
	value, err = api(worktree.Input{Operation: "choices", Project: project})
	if err != nil || len(value.([]worktree.Ref)) != 0 {
		t.Fatalf("unborn main is not a usable base: %+v, %v", value, err)
	}
	value, err = api(worktree.Input{Operation: "remotes", Project: project})
	if err != nil || len(value.([]map[string]string)) != 0 {
		t.Fatalf("unexpected remotes: %+v, %v", value, err)
	}
	f.Git(t, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "--allow-empty", "-m", "initial")
	value, err = api(worktree.Input{Operation: "choices", Project: project})
	if err != nil {
		t.Fatal(err)
	}
	refs := value.([]worktree.Ref)
	if len(refs) != 1 || refs[0].Ref != "refs/heads/main" || refs[0].Kind != "local" {
		t.Fatalf("expected committed local main: %+v", refs)
	}
	value, err = api(worktree.Input{Operation: "plan", Project: project, Action: "new", Ref: refs[0].Ref, Name: "feature/local"})
	if err != nil {
		t.Fatal(err)
	}
	plan := value.(worktree.Request)
	if plan.Commit != f.Git(t, "rev-parse", "HEAD") || plan.Remote {
		t.Fatalf("unexpected local base plan: %+v", plan)
	}
}
