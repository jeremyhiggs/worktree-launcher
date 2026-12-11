// Package worktree finds Git checkouts and plans launches.
package worktree

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

type Project struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Root     string `json:"root"`
	Label    string `json:"label"`
	Basename string `json:"basename"`
	Machine  any    `json:"machine"`
	Explicit bool   `json:"explicit,omitempty"`
}

var usableName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,254}$`)
var bareTOMLKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func manifestName(path string) string {
	read := func(name string) []byte {
		f, err := os.Open(filepath.Join(path, name))
		if err != nil {
			return nil
		}
		defer f.Close()
		b, _ := io.ReadAll(io.LimitReader(f, 65537))
		if len(b) > 65536 || !utf8.Valid(b) || bytes.ContainsRune(b, 0) {
			return nil
		}
		return bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})
	}
	var pkg struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(read("package.json"), &pkg) == nil {
		name := pkg.Name
		if strings.HasPrefix(name, "@") {
			scope, bare, ok := strings.Cut(name[1:], "/")
			if ok && usableName.MatchString(scope) {
				name = bare
			}
		}
		if usableName.MatchString(name) {
			return name
		}
	}
	return pythonName(string(read("pyproject.toml")))
}

// Mask strings and comments before looking for TOML table/key names. This
// bounded static subset cannot mistake a description's contents for metadata.
func pythonName(text string) string {
	var masked strings.Builder
	literals := map[string]string{}
	for i := 0; i < len(text); {
		quote := text[i]
		if quote == '#' {
			for i < len(text) && text[i] != '\n' {
				i++
			}
			continue
		}
		if quote != '\'' && quote != '"' {
			masked.WriteByte(quote)
			i++
			continue
		}
		width := 1
		if strings.HasPrefix(text[i:], strings.Repeat(string(quote), 3)) {
			width = 3
		}
		delim := strings.Repeat(string(quote), width)
		start := i + width
		end := start
		for end < len(text) && !strings.HasPrefix(text[end:], delim) {
			if width == 1 && (text[end] == '\r' || text[end] == '\n') {
				return ""
			}
			if quote == '"' && text[end] == '\\' {
				end++
				if end >= len(text) || width == 1 && (text[end] == '\r' || text[end] == '\n') {
					return ""
				}
			}
			end++
		}
		if end >= len(text) {
			return ""
		}
		body := text[start:end]
		if width == 3 {
			body = strings.TrimPrefix(strings.TrimPrefix(body, "\r\n"), "\n")
		}
		if quote == '"' {
			body = strings.ReplaceAll(body, "\r\n", "\n")
			decoded, err := strconv.Unquote("\"" + strings.ReplaceAll(body, "\n", `\n`) + "\"")
			if err != nil {
				decoded = "" // Do not treat other literal types as names.
			}
			body = decoded
		}
		token := fmt.Sprintf("\x00%d\x00", len(literals))
		literals[token] = body
		masked.WriteString(token)
		i = end + width
	}
	key := func(text string) ([]string, bool) {
		parts := strings.Split(text, ".")
		for i, part := range parts {
			part = strings.TrimSpace(part)
			if value, ok := literals[part]; ok {
				parts[i] = value
			} else if bareTOMLKey.MatchString(part) {
				parts[i] = part
			} else {
				return nil, false
			}
		}
		return parts, true
	}
	section := []string{}
	depth := 0
	names := map[string]string{}
	for _, raw := range strings.Split(masked.String(), "\n") {
		line := strings.TrimSpace(raw)
		if depth == 0 {
			if strings.HasPrefix(line, "[[") && strings.HasSuffix(line, "]]") {
				section = nil
				continue
			}
			if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
				var ok bool
				section, ok = key(line[1 : len(line)-1])
				if !ok {
					return ""
				}
				continue
			}
			field, value, ok := strings.Cut(line, "=")
			if ok && section != nil {
				parts, valid := key(field)
				if valid {
					parts = append(append([]string{}, section...), parts...)
					path := strings.Join(parts, ".")
					name, literal := literals[strings.TrimSpace(value)]
					validPath := len(parts) == 2 && parts[0] == "project" && parts[1] == "name" || len(parts) == 3 && parts[0] == "tool" && parts[1] == "poetry" && parts[2] == "name"
					if literal && validPath {
						if _, duplicate := names[path]; duplicate {
							return ""
						}
						names[path] = ""
						if usableName.MatchString(name) {
							names[path] = name
						}
					}
				}
			}
		}
		for _, char := range line {
			if char == '[' || char == '{' {
				depth++
			} else if char == ']' || char == '}' {
				depth--
			}
			if depth < 0 {
				return ""
			}
		}
	}
	if depth != 0 {
		return ""
	}
	if names["project.name"] != "" {
		return names["project.name"]
	}
	return names["tool.poetry.name"]
}
func LookupProject(path, root string) (Project, error) {
	explicit := root == ""
	id, err := Identify(path)
	if err != nil {
		return Project{}, err
	}
	primary := id.Top
	if id.ID != filepath.Join(id.Top, ".git") {
		rows, err := worktrees(id.Top)
		if err != nil {
			return Project{}, err
		}
		if len(rows) == 0 || rows[0].Bare {
			return Project{}, Fail("unsupported_project", "No primary checkout.", "Choose a repository with a primary checkout.")
		}
		primary, err = ResolvePath(rows[0].Path)
		if err != nil {
			return Project{}, err
		}
	}
	if root == "" {
		root = filepath.Dir(filepath.Dir(primary))
	}
	root, err = ResolvePath(root)
	if err != nil {
		return Project{}, err
	}
	name := ""
	origin, e := Git(primary, "config", "--get", "remote.origin.url")
	if e == nil {
		url := origin
		if strings.Contains(url, "://") {
			url = strings.SplitN(strings.SplitN(url, "?", 2)[0], "#", 2)[0]
		}
		url = strings.TrimRight(url, "/")
		name = filepath.Base(url)
		if !strings.Contains(url, "/") {
			name = url[strings.LastIndex(url, ":")+1:]
		}
		name = strings.TrimSuffix(name, ".git")
		if !clean(name) || name == "." || name == ".." {
			return Project{}, Fail("unsupported_project", "Origin has no safe repository name.", "Configure an origin with a usable repository name.")
		}
	} else {
		var exit *exec.ExitError
		if !errors.As(e, &exit) || exit.ExitCode() != 1 {
			return Project{}, e
		}
		name = manifestName(primary)
		if name == "" {
			name = filepath.Base(primary)
			if (name == "main" || name == "master" || name == "trunk") && filepath.Dir(primary) != root && inside(filepath.Dir(primary), root) {
				name = filepath.Base(filepath.Dir(primary))
			}
		}
	}
	label, _ := filepath.Rel(root, primary)
	return Project{ID: id.ID, Path: primary, Root: root, Label: label, Basename: name, Explicit: explicit}, nil
}
func ValidateProject(p Project) error {
	if !clean(p.ID) || !clean(p.Path) || !clean(p.Root) {
		return errors.New("Select a project.")
	}
	current, err := LookupProject(p.Path, p.Root)
	if err != nil {
		return err
	}
	if current.ID != p.ID || current.Path != p.Path || !inside(p.Path, p.Root) || current.Basename != p.Basename {
		return errors.New("Project identity changed; Refresh and select it again.")
	}
	if p.Explicit {
		return nil
	}
	rel, _ := filepath.Rel(p.Root, p.Path)
	for _, component := range strings.Split(rel, string(filepath.Separator)) {
		if pruned[component] {
			return errors.New("Project is now excluded; Refresh.")
		}
	}
	if excluded, err := ignored(p.Path, p.Root); err != nil {
		return err
	} else if excluded {
		return errors.New("Project is now excluded; Refresh.")
	}
	return nil
}
func ValidateRoot(path string) (string, error) {
	if !clean(path) || !filepath.IsAbs(path) {
		return "", errors.New("Configure project_root as one absolute, readable directory.")
	}
	root, err := ResolvePath(path)
	if err != nil {
		return "", err
	}
	f, err := os.Open(root)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("Project root is not a directory.")
	}
	_, err = f.Readdirnames(1)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	return root, err
}

var pruned = map[string]bool{"node_modules": true, "vendor": true, "target": true, "build": true, "dist": true, ".next": true, "coverage": true}

func brokenMetadata(err error) bool {
	text := err.Error()
	return strings.Contains(text, "fatal: gitfile does not point to a valid repository:") || strings.Contains(text, "fatal: not a git repository:")
}

func ignored(path, root string) (bool, error) {
	for p := filepath.Dir(path); inside(p, root); p = filepath.Dir(p) {
		if _, err := os.Lstat(filepath.Join(p, ".git")); err == nil {
			_, err := Command(p, "git", "--no-optional-locks", "check-ignore", "--quiet", "--", path)
			if err == nil {
				return true, nil
			}
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 && !(exit.ExitCode() == 128 && brokenMetadata(err)) {
				return false, err
			}
			if exit.ExitCode() == 1 {
				return false, nil
			}
		}
		if p == root || p == filepath.Dir(p) {
			break
		}
	}
	return false, nil
}
func Discover(root string) ([]Project, error) {
	root, err := ValidateRoot(root)
	if err != nil {
		return nil, err
	}
	candidates := []string{}
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, e error) error {
		if e != nil {
			if errors.Is(e, os.ErrPermission) && d != nil && d.IsDir() {
				for _, candidate := range candidates {
					if path != candidate && inside(path, candidate) {
						return filepath.SkipDir
					}
				}
			}
			return e
		}
		if !d.IsDir() {
			return nil
		}
		if !clean(path) {
			return filepath.SkipDir
		}
		if d.Name() == ".git" {
			return filepath.SkipDir
		}
		if path != root && pruned[d.Name()] {
			return filepath.SkipDir
		}
		if _, e := os.Lstat(filepath.Join(path, ".git")); e == nil {
			candidates = append(candidates, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	type metadata struct {
		project Project
		err     error
	}
	jobs := make(chan string)
	results := make(chan metadata)
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			for path := range jobs {
				excluded, err := ignored(path, root)
				if err != nil {
					results <- metadata{err: err}
					continue
				}
				if excluded {
					continue
				}
				p, err := LookupProject(path, root)
				if err != nil {
					var reason *Failure
					if !brokenMetadata(err) && !(errors.As(err, &reason) && reason.Kind == "unsupported_project") {
						results <- metadata{err: err}
					}
					continue
				}
				if p.Path == path && path != root && inside(path, root) {
					results <- metadata{project: p}
				}
			}
		})
	}
	go func() {
		for _, path := range candidates {
			jobs <- path
		}
		close(jobs)
		workers.Wait()
		close(results)
	}()
	found := map[string]Project{}
	var firstError error
	for result := range results {
		if result.err != nil {
			if firstError == nil {
				firstError = result.err
			}
			continue
		}
		found[result.project.ID] = result.project
	}
	if firstError != nil {
		return nil, firstError
	}
	out := []Project{}
	for _, p := range found {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return out, nil
}
