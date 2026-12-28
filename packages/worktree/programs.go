package worktree

import (
	"errors"
	"os/exec"
	"strings"
)

type Launch struct {
	Key    string   `json:"key"`
	Label  string   `json:"label"`
	Argv   []string `json:"argv"`
	Prompt string   `json:"prompt,omitempty"`
}

type Program struct {
	Key       string   `json:"key"`
	Name      string   `json:"name"`
	Installed bool     `json:"installed"`
	Run       []string `json:"run"`
}

func stockPrograms() []Program {
	return []Program{
		{Key: "shell", Name: "Shell", Run: []string{}},
		{Key: "claude", Name: "Claude", Run: []string{"claude"}},
		{Key: "pi", Name: "Pi", Run: []string{"pi"}},
		{Key: "opencode", Name: "OpenCode", Run: []string{"opencode"}},
		{Key: "codex", Name: "Codex", Run: []string{"codex", "--no-daemon"}},
		{Key: "agy", Name: "Antigravity", Run: []string{"agy"}},
	}
}

var errInvalidProgramArgument = errors.New("Invalid program argument.")

func resolveProgram(argv []string) ([]string, error) {
	if len(argv) == 0 {
		return nil, exec.ErrNotFound
	}
	for _, arg := range argv {
		if strings.ContainsRune(arg, 0) {
			return nil, errInvalidProgramArgument
		}
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return nil, err
	}
	return append([]string{path}, argv[1:]...), nil
}

func Programs(overrides []Program) []Program {
	stock := stockPrograms()
	for i := range stock {
		p := &stock[i]
		if p.Key == "shell" {
			p.Installed = true
			continue
		}
		for _, override := range overrides {
			if override.Key == p.Key {
				if clean(override.Name) {
					p.Name = override.Name
				}
				p.Run = override.Run
				break
			}
		}
		if resolved, err := resolveProgram(p.Run); err == nil {
			p.Installed = true
			p.Run = resolved
		}
		if p.Run == nil {
			p.Run = []string{}
		}
	}
	return stock
}
func LaunchProgram(launch Launch) (string, []string, error) {
	if strings.ContainsRune(launch.Prompt, 0) {
		return "", nil, errors.New("Initial prompt cannot contain a NUL character.")
	}
	key := launch.Key
	if key == "" {
		key = "shell"
	}
	if key == "shell" {
		if launch.Prompt != "" {
			return "", nil, errors.New("An initial prompt requires an agent; Shell does not accept prompts.")
		}
		return key, []string{}, nil
	}
	for _, p := range stockPrograms() {
		if p.Key == key {
			argv := p.Run
			if len(launch.Argv) > 0 {
				argv = launch.Argv
			}
			resolved, err := resolveProgram(argv)
			if err == errInvalidProgramArgument {
				return "", nil, err
			}
			if err != nil {
				return "", nil, errors.New(key + " is not installed.")
			}
			if launch.Prompt != "" {
				prompt := launch.Prompt
				switch key {
				case "agy":
					resolved = append(resolved, "--prompt-interactive="+prompt)
				case "opencode":
					resolved = append(resolved, "--prompt="+prompt)
				default:
					// Pi treats @arguments as files even after --. Keep this a message.
					if key == "pi" && strings.HasPrefix(prompt, "@") {
						prompt = " " + prompt
					}
					resolved = append(resolved, "--", prompt)
				}
			}
			return key, resolved, nil
		}
	}
	return "", nil, errors.New("Unsupported program: " + key)
}
