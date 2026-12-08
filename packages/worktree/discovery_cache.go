package worktree

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const projectCacheLifetime = 24 * time.Hour

func projectCachePath(root string) (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	host, err := os.Hostname()
	if err != nil {
		return "", err
	}
	key := sha256.Sum256([]byte(host + "\x00" + root))
	return filepath.Join(base, "worktree-launcher", "projects-v1", fmt.Sprintf("%x.json", key)), nil
}

// CachedDiscover caches only the list for display. Branches and checkout
// identity are still resolved and validated live before any Git operation.
func CachedDiscover(root string, refresh bool) ([]Project, error) {
	root, err := ValidateRoot(root)
	if err != nil {
		return nil, err
	}
	path, cacheErr := projectCachePath(root)
	if cacheErr == nil && !refresh {
		if projects, ok := readProjectCache(path, root); ok {
			return projects, nil
		}
	}
	projects, err := Discover(root)
	if err == nil && cacheErr == nil {
		// Discovery is still useful on a host with an unwritable cache directory.
		saveProjectCache(path, projects)
	}
	return projects, err
}

func readProjectCache(path, root string) ([]Project, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	if age := time.Since(info.ModTime()); age < 0 || age >= projectCacheLifetime {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var projects []Project
	if json.Unmarshal(data, &projects) != nil || projects == nil {
		return nil, false
	}
	for _, p := range projects {
		if p.Root != root || p.Explicit || !inside(p.Path, root) || p.Path == root {
			return nil, false
		}
	}
	return projects, true
}

func saveProjectCache(path string, projects []Project) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".projects-*.json")
	if err != nil {
		return
	}
	defer func() { _ = os.Remove(file.Name()) }()
	encodeErr := json.NewEncoder(file).Encode(projects)
	closeErr := file.Close()
	if encodeErr == nil && closeErr == nil {
		_ = os.Rename(file.Name(), path)
	}
}
