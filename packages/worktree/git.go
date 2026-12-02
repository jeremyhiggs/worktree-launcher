package worktree

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type Failure struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
	Hint    string `json:"hint"`
}

func (e *Failure) Error() string            { return e.Message }
func Fail(kind, message, hint string) error { return &Failure{kind, message, hint} }
func clean(s string) bool {
	return s != "" && !strings.ContainsAny(s, "\x00\r\n") && strings.IndexFunc(s, func(r rune) bool { return r < 32 || r == 127 }) < 0
}
func inside(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
func ResolvePath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

func Command(cwd, program string, args ...string) ([]byte, error) {
	return commandTimeout(120*time.Second, cwd, program, args...)
}

func withoutGitContext(env []string) []string {
	return slices.DeleteFunc(env, func(entry string) bool {
		key, _, _ := strings.Cut(entry, "=")
		// Repository-local variables from git rev-parse --local-env-vars must
		// not override the checkout selected by the launcher.
		switch key {
		case "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_CONFIG", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT",
			"GIT_OBJECT_DIRECTORY", "GIT_DIR", "GIT_WORK_TREE", "GIT_IMPLICIT_WORK_TREE", "GIT_GRAFT_FILE",
			"GIT_INDEX_FILE", "GIT_NO_REPLACE_OBJECTS", "GIT_REPLACE_REF_BASE", "GIT_PREFIX", "GIT_SHALLOW_FILE", "GIT_COMMON_DIR":
			return true
		}
		return false
	})
}

func commandTimeout(timeout time.Duration, cwd, program string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = cwd
	if program == "git" || program == "wt" {
		cmd.Env = withoutGitContext(cmd.Environ())
	}
	cmd.WaitDelay = 5 * time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = strings.TrimSpace(string(out))
		}
		if message == "" {
			message = err.Error()
		}
		return out, fmt.Errorf("%s: %s: %w", program, message, err)
	}
	return out, nil
}
func Git(cwd string, args ...string) (string, error) {
	out, err := Command(cwd, "git", append([]string{"--no-optional-locks"}, args...)...)
	return strings.TrimSpace(string(out)), err
}

type Identity struct {
	ID  string `json:"id"`
	Top string `json:"top"`
}

func Identify(path string) (Identity, error) {
	if !clean(path) {
		return Identity{}, errors.New("Supply a local checkout path.")
	}
	text, err := Git(path, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir")
	if err != nil {
		return Identity{}, err
	}
	lines := strings.Split(text, "\n")
	if len(lines) != 2 {
		return Identity{}, errors.New("Git returned invalid checkout identity.")
	}
	top, err := ResolvePath(lines[0])
	if err != nil {
		return Identity{}, err
	}
	id, err := ResolvePath(lines[1])
	return Identity{id, top}, err
}

type worktree struct {
	Path, Branch, Head string
	Prunable, Bare     bool
}

func worktrees(path string) ([]worktree, error) {
	text, err := Git(path, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	rows := []worktree{}
	for _, block := range strings.Split(text, "\x00\x00") {
		if block == "" {
			continue
		}
		row := worktree{}
		for _, field := range strings.Split(block, "\x00") {
			key, value, _ := strings.Cut(field, " ")
			switch key {
			case "worktree":
				row.Path = value
			case "branch":
				row.Branch = value
			case "HEAD":
				row.Head = value
			case "prunable":
				row.Prunable = true
			case "bare":
				row.Bare = true
			}
		}
		if row.Path != "" {
			rows = append(rows, row)
		}
	}
	return rows, nil
}
