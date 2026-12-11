package worktree

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestDailyProjectCache(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root, err := ResolvePath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	initRepo := func(root, name string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := Git(path, "init", "-b", "main"); err != nil {
			t.Fatal(err)
		}
	}
	check := func(root string, refresh bool, want ...string) []Project {
		t.Helper()
		value, err := Query(Input{Operation: "discover", Config: Config{ProjectRoot: root}, Refresh: refresh})
		if err != nil {
			t.Fatal(err)
		}
		rows := value.([]Project)
		labels := []string{}
		for _, row := range rows {
			labels = append(labels, row.Label)
		}
		if !slices.Equal(labels, want) {
			t.Fatalf("projects = %v, want %v (refresh=%t)", labels, want, refresh)
		}
		return rows
	}
	initRepo(root, "one")
	rows := check(root, false, "one")
	initRepo(root, "two")
	check(root, false, "one") // Fresh cache, even though Git changed.
	check(root, true, "one", "two")
	initRepo(root, "three")
	cache, err := projectCachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(cache, old, old); err != nil {
		t.Fatal(err)
	}
	check(root, false, "one", "three", "two")
	initRepo(root, "four")
	check(root, false, "one", "three", "two")

	// A cached project must still pass the live identity check.
	if err := os.Rename(filepath.Join(root, "one"), filepath.Join(root, "renamed")); err != nil {
		t.Fatal(err)
	}
	if err := ValidateProject(rows[0]); err == nil {
		t.Fatal("stale cached checkout accepted")
	}
	check(root, true, "four", "renamed", "three", "two")

	// Discovery rebuilds a corrupt cache. Each root keeps its own cache.
	if err := os.WriteFile(cache, []byte("not JSON"), 0600); err != nil {
		t.Fatal(err)
	}
	check(root, false, "four", "renamed", "three", "two")
	other, err := ResolvePath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	check(other, false)
	initRepo(other, "other")
	check(other, false) // The cache stores empty lists too.
	check(other, true, "other")
}
