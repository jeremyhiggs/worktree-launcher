// Package testfixture builds test checkouts.
package testfixture

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"worktree-launcher/packages/worktree"
)

type Checkout struct {
	Root, Home, Bin, Repo string
	Project               worktree.Project
}

func Setup(t *testing.T) Checkout {
	t.Helper()
	root, err := worktree.ResolvePath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := Checkout{
		Root: root, Home: filepath.Join(root, "home"), Bin: filepath.Join(root, "bin"),
		Repo: filepath.Join(root, "projects", "sample checkout"),
	}
	for _, path := range []string{f.Home, f.Bin, f.Repo} {
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"git", "wt"} {
		path, e := exec.LookPath(name)
		if e != nil {
			t.Skip(name + " unavailable for integration fixture")
		}
		if e = os.Symlink(path, filepath.Join(f.Bin, name)); e != nil {
			t.Fatal(e)
		}
		if name == "wt" {
			t.Setenv("WL_FIXTURE_REAL_WT", path)
		}
	}
	t.Setenv("HOME", f.Home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	t.Setenv("PATH", f.Bin+":/usr/bin:/bin")
	t.Setenv("WORKTRUNK_CONFIG_PATH", filepath.Join(root, "worktrunk.toml"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "gitconfig"))
	_ = os.WriteFile(filepath.Join(root, "worktrunk.toml"), nil, 0600)
	f.Git(t, "init", "-b", "main")
	f.Git(t, "config", "user.name", "Fixture")
	f.Git(t, "config", "user.email", "fixture@example.invalid")
	f.Git(t, "config", "core.hooksPath", "/dev/null")
	f.Git(t, "config", "commit.gpgsign", "false")
	f.Git(t, "commit", "--allow-empty", "-m", "fixture")
	f.Git(t, "remote", "add", "origin", "https://code.example.invalid/team/sample.git")
	f.Project, err = worktree.LookupProject(f.Repo, "")
	if err != nil {
		t.Fatal(err)
	}
	return f
}
func (f Checkout) Git(t *testing.T, args ...string) string {
	t.Helper()
	out, err := worktree.Git(f.Repo, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
