package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRexPanelRejectsChangedDestination(t *testing.T) {
	f := setup(t)
	_, err := rexAPI(input{
		Operation: "panel-open", Action: "existing", Path: f.repo, Ref: "refs/heads/main",
		Request: Request{Path: filepath.Join(f.home, "previous-preview")},
		Panel:   &rexPanelOptions{InstanceID: "test", SessionID: "test", Rex: "/missing-rex"},
	})
	if err == nil || !strings.Contains(err.Error(), "destination changed") {
		t.Fatalf("panel must reject the stale preview before calling Rex: %v", err)
	}
}

func TestRexWorktreeBackendWithoutHerdr(t *testing.T) {
	f := setup(t)
	t.Setenv("HC_SOCKET", "")
	t.Setenv("HC_SESSION", "")
	t.Setenv("WL_FIXTURE_CORE_OFFLINE", "1")
	t.Setenv("HERDR_WORKTREE_ROOT", "/missing-herdr-worktree-root")
	if err := os.WriteFile(filepath.Join(f.repo, "dirty.txt"), []byte("preserve me"), 0600); err != nil {
		t.Fatal(err)
	}
	before := f.git(t, "status", "--porcelain")
	in := input{Operation: "plan", Action: "new", Path: f.repo, Name: "feature/rex"}
	value, err := rexAPI(in)
	if err != nil {
		t.Fatal(err)
	}
	plan := value.(Request)
	if plan.Ref != "refs/heads/main" || plan.Path != filepath.Join(f.home, ".rex", "worktrees", "sample", "feature-rex") {
		t.Fatalf("unexpected Rex plan: %+v", plan)
	}
	if _, err := os.Lstat(plan.Path); !os.IsNotExist(err) {
		t.Fatalf("planning created the checkout: %v", err)
	}
	value, err = rexAPI(input{Operation: "create", Request: plan, Launch: Launch{Key: "shell"}})
	if err != nil || value.(Result).Kind != "created" || !value.(Result).WorktreeCreated || value.(Result).Error != "" {
		t.Fatalf("Rex creation failed: %+v, %v", value, err)
	}
	if got := f.git(t, "status", "--porcelain"); got != before || f.git(t, "symbolic-ref", "HEAD") != "refs/heads/main" {
		t.Fatalf("primary checkout changed: %s", got)
	}
	value, err = rexAPI(input{Operation: "plan", Action: "existing", Path: f.repo, Ref: "feature/rex"})
	if err != nil || !value.(Request).Reuse || value.(Request).Path != plan.Path {
		t.Fatalf("existing Rex checkout was not reused: %+v, %v", value, err)
	}
	value, err = rexAPI(input{Operation: "create", Request: value.(Request), Launch: Launch{Key: "shell"}})
	if err != nil || value.(Result).Kind != "created" || value.(Result).WorktreeCreated {
		t.Fatalf("Rex reuse must not report a new worktree: %+v, %v", value, err)
	}
	value, err = rexAPI(input{Operation: "selection", Path: plan.Path, Explicit: true})
	if err != nil || value.(map[string]any)["checkout"] != plan.Path {
		t.Fatalf("linked checkout path was lost: %+v, %v", value, err)
	}
	if _, err = rexAPI(input{Operation: "open", Request: plan}); err == nil {
		t.Fatal("Rex route exposed the Herdr open operation")
	}
}
