package worktree

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Config struct {
	ProjectRoot  string `json:"project_root"`
	WorktreeRoot string `json:"worktree_root"`
}

type Input struct {
	Operation string    `json:"operation"`
	Config    Config    `json:"config"`
	Path      string    `json:"path"`
	Paths     []string  `json:"paths"`
	Project   Project   `json:"project"`
	Action    string    `json:"action"`
	Ref       string    `json:"ref"`
	Name      string    `json:"name"`
	Checkout  *string   `json:"checkout"`
	Remote    string    `json:"remote"`
	Request   Request   `json:"request"`
	Launch    Launch    `json:"launch"`
	Explicit  bool      `json:"explicit"`
	Recover   bool      `json:"recover"`
	Refresh   bool      `json:"refresh"`
	Agents    []Program `json:"agents"`
}

func Query(in Input) (any, error) {
	switch in.Operation {
	case "validateRoot":
		return ValidateRoot(in.Config.ProjectRoot)
	case "directories":
		root, err := ValidateRoot(in.Path)
		if err != nil {
			return nil, err
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			return nil, err
		}
		rows := []map[string]string{}
		for _, entry := range entries {
			path := filepath.Join(root, entry.Name())
			info, err := os.Stat(path)
			if err == nil && info.IsDir() && clean(path) {
				rows = append(rows, map[string]string{"path": path, "label": entry.Name()})
			}
		}
		if filepath.Dir(root) != root {
			rows = append([]map[string]string{{"path": filepath.Dir(root), "label": ".. (Parent directory)"}}, rows...)
		}
		return map[string]any{"path": root, "entries": rows}, nil
	case "discover":
		return CachedDiscover(in.Config.ProjectRoot, in.Refresh)
	case "project":
		return LookupProject(in.Path, "")
	case "selection":
		root := in.Config.ProjectRoot
		if root != "" {
			var err error
			root, err = ValidateRoot(root)
			if err != nil {
				return nil, err
			}
		}
		p, err := LookupProject(in.Path, root)
		if err != nil {
			return nil, err
		}
		if root != "" {
			if p.Path == root {
				return nil, errors.New("Select a project inside the configured project root.")
			}
			if err = ValidateProject(p); err != nil {
				return nil, err
			}
		}
		ref, err := Git(in.Path, "symbolic-ref", "--quiet", "HEAD")
		var exit *exec.ExitError
		if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
			return nil, err
		}
		return map[string]any{"project": p, "ref": ref}, nil
	case "identity":
		return Identify(in.Path)
	case "identities":
		out := map[string]Identity{}
		for _, path := range in.Paths {
			if !clean(path) {
				continue
			}
			if id, err := Identify(path); err == nil {
				out[path] = id
			}
		}
		return out, nil
	case "choices":
		return Choices(in.Project)
	case "remotes":
		if err := ValidateProject(in.Project); err != nil {
			return nil, err
		}
		text, err := Git(in.Project.Path, "remote")
		rows := []map[string]string{}
		for _, name := range strings.Fields(text) {
			rows = append(rows, map[string]string{"name": name, "label": name})
		}
		return rows, err
	case "programs":
		return Programs(in.Agents), nil
	default:
		return nil, errors.New("Unknown API operation: " + in.Operation)
	}
}
