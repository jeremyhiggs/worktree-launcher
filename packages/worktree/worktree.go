package worktree

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

type Ref struct {
	Ref      string  `json:"ref"`
	Symbolic string  `json:"symbolic"`
	Upstream string  `json:"upstream"`
	Kind     string  `json:"kind"`
	Source   any     `json:"source"`
	Name     string  `json:"name"`
	Label    string  `json:"label"`
	Checkout *string `json:"checkout"`
	Reason   string  `json:"reason"`
}

type Request struct {
	CoreID   string  `json:"core_id,omitempty"`
	Machine  any     `json:"machine,omitempty"`
	Project  Project `json:"project"`
	Action   string  `json:"action"`
	Ref      string  `json:"ref"`
	Name     string  `json:"name"`
	Path     string  `json:"path"`
	Commit   string  `json:"commit"`
	Upstream string  `json:"upstream"`
	Remote   bool    `json:"remote"`
	Reuse    bool    `json:"reuse"`
	Attempt  string  `json:"attempt,omitempty"`
	Launch   Launch  `json:"launch"`
}
type Result struct {
	Kind            string  `json:"kind"`
	Path            string  `json:"path"`
	Request         Request `json:"request"`
	WorktreeCreated bool    `json:"worktree_created"`
	Error           string  `json:"error,omitempty"`
}

func Choices(p Project) ([]Ref, error) {
	if err := ValidateProject(p); err != nil {
		return nil, err
	}
	rows, err := worktrees(p.Path)
	if err != nil {
		return nil, err
	}
	remoteText, err := Git(p.Path, "remote")
	if err != nil {
		return nil, err
	}
	remotes := strings.Fields(remoteText)
	sort.Slice(remotes, func(i, j int) bool { return len(remotes[i]) > len(remotes[j]) })
	text, err := Git(p.Path, "for-each-ref", "--format=%(refname)%00%(symref)%00%(upstream)", "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	refs := []Ref{}
	locals := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\x00")
		if len(f) != 3 {
			return nil, errors.New("Invalid Git ref metadata.")
		}
		if f[1] != "" {
			continue
		}
		r := Ref{Ref: f[0], Symbolic: f[1], Upstream: f[2], Kind: "local", Source: "local"}
		short := strings.TrimPrefix(f[0], "refs/heads/")
		if strings.HasPrefix(f[0], "refs/remotes/") {
			r.Kind = "remote"
			r.Source = nil
			short = strings.TrimPrefix(f[0], "refs/remotes/")
			for _, remote := range remotes {
				if strings.HasPrefix(short, remote+"/") {
					r.Source = remote
					r.Name = strings.TrimPrefix(short, remote+"/")
					break
				}
			}
		} else {
			locals[short] = true
		}
		if r.Name == "" {
			r.Name = short
		}
		r.Label = short + " · " + r.Kind
		refs = append(refs, r)
	}
	for i := range refs {
		r := &refs[i]
		for _, row := range rows {
			if row.Branch == r.Ref {
				path := row.Path
				r.Checkout = &path
				if row.Prunable {
					r.Reason = "Worktree is unavailable at " + path + ". Repair it in Git, then Refresh."
				}
				break
			}
		}
		if r.Kind == "remote" {
			if r.Source == nil {
				r.Reason = "Remote is no longer configured."
			} else if locals[r.Name] {
				r.Reason = "A local branch named " + r.Name + " already exists."
			}
		}
	}
	return refs, nil
}

var slugPattern = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func ConfiguredRoot(root string) (string, error) {
	if !clean(root) || !filepath.IsAbs(root) {
		return "", errors.New("worktree_root must be an absolute path to an existing directory.")
	}
	root, err := ResolvePath(root)
	if err != nil {
		return "", fmt.Errorf("Cannot use worktree_root; create its directory first: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || filepath.Dir(root) == root {
		return "", errors.New("worktree_root must be a directory other than the filesystem root.")
	}
	return root, nil
}

type RootFunc func() (string, error)

func Destination(p Project, name string, resolveRoot RootFunc) (string, error) {
	slug := strings.Trim(slugPattern.ReplaceAllString(name, "-"), "-")
	if slug == "" || slug == "." || slug == ".." || !clean(p.Basename) || p.Basename == "." || p.Basename == ".." || strings.ContainsAny(p.Basename, "/\\") {
		return "", errors.New("Branch has no safe destination slug.")
	}
	root, err := resolveRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, p.Basename, slug), nil
}
func validateDestination(path string, resolveRoot RootFunc) error {
	root, err := resolveRoot()
	if err != nil {
		return err
	}
	if !filepath.IsAbs(path) || !inside(path, root) || path == root {
		return errors.New("Unsafe destination.")
	}
	if _, err = os.Lstat(path); err == nil {
		return fmt.Errorf("Destination is occupied: %s", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for p := filepath.Dir(path); ; p = filepath.Dir(p) {
		info, e := os.Lstat(p)
		if e == nil && (info.Mode()&os.ModeSymlink != 0 || !info.IsDir()) {
			return fmt.Errorf("Destination ancestor is a symlink or unavailable: %s", p)
		}
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			return e
		}
		if p == filepath.Dir(p) {
			break
		}
	}
	return nil
}

func Prepare(in Input, resolveRoot RootFunc) (Request, error) {
	if in.Action != "new" && in.Action != "existing" {
		return Request{}, errors.New("Select Existing branch or New branch.")
	}
	refs, err := Choices(in.Project)
	if err != nil {
		return Request{}, err
	}
	for _, selected := range refs {
		if selected.Ref == in.Ref {
			return Plan(in, selected, refs, resolveRoot)
		}
	}
	return Request{}, errors.New("Selected branch/ref is stale; Refresh and choose again.")
}

func Plan(in Input, selected Ref, refs []Ref, resolveRoot RootFunc) (Request, error) {
	var err error
	name := in.Name
	if in.Action == "existing" {
		if selected.Reason != "" {
			return Request{}, errors.New(selected.Reason)
		}
		if in.Checkout != nil && (selected.Checkout == nil || *selected.Checkout != *in.Checkout) {
			return Request{}, errors.New("Existing worktree changed; Refresh and select the branch again.")
		}
		name = selected.Name
	} else {
		if !clean(name) || strings.HasPrefix(name, "-") || strings.HasPrefix(name, "@{") {
			return Request{}, errors.New("Enter a valid new branch name.")
		}
		if _, err = Git(in.Project.Path, "check-ref-format", "--branch", name); err != nil {
			return Request{}, err
		}
		for _, r := range refs {
			if r.Name == name {
				return Request{}, fmt.Errorf("A local or fetched remote branch named %s already exists.", name)
			}
		}
	}
	reuse := in.Action == "existing" && selected.Checkout != nil
	path := ""
	if reuse {
		path = *selected.Checkout
	} else {
		path, err = Destination(in.Project, name, resolveRoot)
		if err != nil {
			return Request{}, err
		}
		if err = validateDestination(path, resolveRoot); err != nil {
			return Request{}, err
		}
	}
	commit, err := Git(in.Project.Path, "rev-parse", "--verify", selected.Ref+"^{commit}")
	if err != nil {
		return Request{}, err
	}
	upstream := ""
	if in.Action == "existing" {
		upstream = selected.Upstream
		if selected.Kind == "remote" {
			upstream = selected.Ref
		}
	}
	r := Request{Project: in.Project, Action: in.Action, Ref: selected.Ref, Name: name, Path: path, Commit: commit, Upstream: upstream, Remote: selected.Kind == "remote", Reuse: reuse, Launch: Launch{Key: "shell", Label: "Shell"}}
	if reuse {
		result := Inspect(r, false)
		if result.Kind != "created" {
			return Request{}, errors.New(result.Error)
		}
	}
	return r, nil
}
func Inspect(r Request, recover bool) Result {
	result := Result{Path: r.Path, Request: r}
	partial := func(err error) Result {
		result.Kind = "partial"
		result.Error = "Cannot reconcile operation: " + err.Error() + ". Inspect Git before retrying."
		return result
	}
	if !clean(r.Path) || !filepath.IsAbs(r.Path) || !clean(r.Name) || !clean(r.Commit) || (r.Action != "new" && r.Action != "existing") {
		return partial(errors.New("operation request is incomplete"))
	}
	id, err := Identify(r.Project.Path)
	if err != nil {
		return partial(err)
	}
	if id.ID != r.Project.ID || id.Top != r.Project.Path {
		return partial(errors.New("project checkout identity changed"))
	}
	if !recover {
		if err = ValidateProject(r.Project); err != nil {
			return partial(err)
		}
	}
	rows, err := worktrees(r.Project.Path)
	if err != nil {
		return partial(err)
	}
	var row *worktree
	for i := range rows {
		if rows[i].Path == r.Path {
			row = &rows[i]
			break
		}
	}
	if row != nil && !row.Prunable && row.Branch == "refs/heads/"+r.Name && (recover || r.Reuse || row.Head == r.Commit) {
		actual, e := Identify(r.Path)
		top, e2 := ResolvePath(r.Path)
		if e == nil && e2 == nil && actual.ID == r.Project.ID && actual.Top == top && top == r.Path {
			upstream, e := Git(r.Path, "for-each-ref", "--format=%(upstream)", "refs/heads/"+r.Name)
			if e == nil && (recover || r.Reuse || upstream == r.Upstream) {
				result.Kind = "created"
				return result
			}
		}
	}
	if r.Reuse {
		return partial(fmt.Errorf("existing worktree is unavailable or changed at %s", r.Path))
	}
	_, err = Git(r.Project.Path, "show-ref", "--verify", "--quiet", "refs/heads/"+r.Name)
	exists := err == nil
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return partial(err)
		}
	}
	_, statErr := os.Lstat(r.Path)
	occupied := statErr == nil
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return partial(statErr)
	}
	if row != nil || occupied || ((r.Action == "new" || r.Remote) && exists) {
		return partial(errors.New("destination, worktree or branch already exists; repair it manually"))
	}
	result.Kind = "absent"
	return result
}

func Create(r Request, resolveRoot RootFunc, timeout time.Duration) (Result, error) {
	if r.Reuse {
		return Inspect(r, false), nil
	}
	fresh, err := Prepare(Input{Project: r.Project, Action: r.Action, Ref: r.Ref, Name: r.Name}, resolveRoot)
	if err != nil {
		return inspectWithError(r, err), nil
	}
	if fresh.Path != r.Path || fresh.Name != r.Name || fresh.Reuse || fresh.Commit != r.Commit || fresh.Upstream != r.Upstream || fresh.Remote != r.Remote {
		return inspectWithError(r, errors.New("Prepared operation changed; Refresh and prepare again.")), nil
	}
	if err = validateDestination(r.Path, resolveRoot); err != nil {
		return inspectWithError(r, err), nil
	}
	if err = os.MkdirAll(filepath.Dir(r.Path), 0755); err != nil {
		return inspectWithError(r, err), nil
	}
	if err = validateDestination(r.Path, resolveRoot); err != nil {
		return inspectWithError(r, err), nil
	}
	args := []string{"switch", "--no-cd", "--no-hooks", "--format=json", "--path", r.Path}
	if r.Action == "new" {
		args = append(args, "--create", r.Name, "--base", r.Commit)
	} else if r.Remote {
		args = append(args, strings.TrimPrefix(r.Ref, "refs/remotes/"))
	} else {
		args = append(args, r.Name)
	}
	out, runErr := commandTimeout(timeout, r.Project.Path, "wt", args...)
	// Worktrunk can print a valid checkout before a later step fails. Parse that
	// output even when the exit code is not zero. Git identity is still the
	// source of truth for recovery.
	var wtResult struct {
		Action string `json:"action"`
	}
	if len(bytes.TrimSpace(out)) > 0 && json.Unmarshal(out, &wtResult) != nil {
		wtResult.Action = ""
		if runErr == nil {
			runErr = errors.New("Worktrunk returned invalid JSON; inspect the preserved checkout.")
		}
	}
	result := Inspect(r, false)
	result.WorktreeCreated = result.Kind == "created" && wtResult.Action == "created"
	if runErr != nil {
		result.Error = runErr.Error()
		if result.Kind == "absent" && (errors.Is(runErr, context.DeadlineExceeded) || errors.Is(runErr, exec.ErrWaitDelay)) {
			result.Kind = "partial"
			result.Error += "; Worktrunk completion is unconfirmed; inspect Git before retrying"
		}
		if result.Kind == "created" {
			result.Error += "; checkout preserved at " + r.Path
		}
	}
	return result, nil
}
func inspectWithError(r Request, err error) Result {
	result := Inspect(r, false)
	if result.Error == "" {
		result.Error = err.Error()
	}
	return result
}

func ValidateRemote(p Project, remote string) error {
	if err := ValidateProject(p); err != nil {
		return err
	}
	text, err := Git(p.Path, "remote")
	if err != nil {
		return err
	}
	if !slices.Contains(strings.Fields(text), remote) {
		return errors.New("Select a configured Git remote.")
	}
	return nil
}

func Fetch(p Project, remote string, timeout time.Duration) ([]Ref, error) {
	if err := ValidateRemote(p, remote); err != nil {
		return nil, err
	}
	if _, err := commandTimeout(timeout, p.Path, "git", "--no-optional-locks", "fetch", "--no-tags", "--no-recurse-submodules", "--", remote); err != nil {
		return nil, err
	}
	return Choices(p)
}

func SelectRef(refs []Ref, text string) (Ref, error) {
	for _, r := range refs {
		if r.Ref == text || r.Kind == "local" && r.Name == text || r.Kind == "remote" && fmt.Sprint(r.Source)+"/"+r.Name == text {
			return r, nil
		}
	}
	matches := []Ref{}
	for _, r := range refs {
		if r.Name == text {
			matches = append(matches, r)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return Ref{}, fmt.Errorf("Branch %s is ambiguous. Include its remote name.", text)
	}
	return Ref{}, fmt.Errorf("Branch %s is unavailable. Fetch it, then retry.", text)
}
