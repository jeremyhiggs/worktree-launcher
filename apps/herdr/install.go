package herdr

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"worktree-launcher/packages/install"
)

//go:embed mod/main.js mod/model.js mod/cli.js mod/config.js mod/journal.js mod/mod.json mod/config.example.json mod/keys.json mod/README.md
var modFiles embed.FS

func jsonObject(data []byte, path string) (map[string]any, error) {
	if data == nil {
		return map[string]any{}, nil
	}
	var value map[string]any
	if err := json.Unmarshal(data, &value); err != nil || value == nil {
		return nil, fmt.Errorf("Invalid JSON object in %s.", path)
	}
	return value, nil
}

func jsonBytes(value map[string]any) ([]byte, error) {
	data, err := json.MarshalIndent(value, "", "  ")
	return append(data, '\n'), err
}

// Register copies the embedded desktop mod after native validation.
func Register(args []string) error {
	f := flag.NewFlagSet("register herdr", flag.ContinueOnError)
	root := f.String("project-root", "", "existing absolute project directory")
	noShortcut := f.Bool("no-shortcut", false, "preserve the existing shortcut")
	f.Usage = func() {
		fmt.Fprintln(f.Output(), "Usage: worktree-launcher register herdr [options]")
		f.PrintDefaults()
	}
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if f.NArg() != 0 {
		return errors.New("Unexpected installer arguments")
	}
	appHome := os.Getenv("HERDR_APP_HOME")
	if appHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		appHome = filepath.Join(home, ".config", "herdr-app")
	}
	appHome, err := filepath.Abs(appHome)
	if err != nil {
		return err
	}
	target := filepath.Join(appHome, "mods", "worktree-launcher")
	exe, err := install.Executable()
	if err != nil {
		return err
	}
	localCLI, err := json.Marshal(exe)
	if err != nil {
		return err
	}
	entries, err := modFiles.ReadDir("mod")
	if err != nil {
		return err
	}
	files := make(map[string][]byte, len(entries))
	for _, entry := range entries {
		data, err := modFiles.ReadFile("mod/" + entry.Name())
		if err != nil {
			return err
		}
		if entry.Name() == "cli.js" {
			marker := []byte("const localCLI = 'worktree-launcher';")
			if bytes.Count(data, marker) != 1 {
				return errors.New("Herdr CLI binding is missing")
			}
			data = bytes.Replace(data, marker, []byte("const localCLI = "+string(localCLI)+";"), 1)
		}
		files[entry.Name()] = data
	}
	snapshots := make(map[string]install.Snapshot)
	if info, err := os.Lstat(target); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("Refusing to replace %s: expected a separate mod directory", target)
		}
		for _, entry := range entries {
			path := filepath.Join(target, entry.Name())
			if snapshots[entry.Name()], err = install.Read(path); err != nil {
				return fmt.Errorf("Refusing to replace %s: %w", path, err)
			}
		}
		currentFiles, err := os.ReadDir(target)
		if err != nil {
			return err
		}
		if len(currentFiles) > 0 {
			manifest, err := jsonObject(snapshots["mod.json"].Bytes, filepath.Join(target, "mod.json"))
			expected, expectedErr := jsonObject(files["mod.json"], "bundled mod.json")
			if expectedErr != nil {
				return expectedErr
			}
			if err != nil || manifest["title"] != expected["title"] {
				return fmt.Errorf("Refusing to replace %s: it is not an installed Worktree Launcher mod.", target)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	configPath := filepath.Join(appHome, "data", "worktree-launcher-config.json")
	originalConfig, err := install.Read(configPath)
	if err != nil {
		return err
	}
	configSource := originalConfig
	sourcePath := configPath
	if !configSource.Exists {
		sourcePath = filepath.Join(target, "config.json")
		configSource, err = install.Read(sourcePath)
		if err != nil {
			return err
		}
	}
	config, err := jsonObject(configSource.Bytes, sourcePath)
	if err != nil {
		return err
	}
	rootSupplied := false
	f.Visit(func(f *flag.Flag) {
		if f.Name == "project-root" {
			rootSupplied = true
		}
	})
	if rootSupplied {
		if err := install.Directory(*root); err != nil {
			return fmt.Errorf("Supply --project-root with one absolute, readable project directory: %w", err)
		}
		config["project_root"] = *root
	}
	keysPath := filepath.Join(appHome, "keys.json")
	var originalKeys install.Snapshot
	var keys map[string]any
	changeKeys := false
	if !*noShortcut {
		originalKeys, err = install.Read(keysPath)
		if err != nil {
			return err
		}
		keys, err = jsonObject(originalKeys.Bytes, keysPath)
		if err != nil {
			return err
		}
		global, ok := keys["global"].(map[string]any)
		if keys["global"] == nil {
			global = map[string]any{}
		} else if !ok {
			return fmt.Errorf("Expected a global keybinding object in %s.", keysPath)
		}
		defaults, err := jsonObject(files["keys.json"], "bundled keys.json")
		if err != nil {
			return err
		}
		command := defaults["global"].(map[string]any)["cmd-shift-g"]
		if value, exists := global["cmd-shift-g"]; exists && value != command {
			return errors.New("Cmd+Shift+G is already assigned. Use --no-shortcut to preserve it and install without a shortcut.")
		}
		changeKeys = global["cmd-shift-g"] != command
		global["cmd-shift-g"] = command
		keys["global"] = global
	}
	if _, err := install.Run(10*time.Second, nil, "herdr-app", "--version"); err != nil {
		return err
	}
	if err := install.EnsureDir(filepath.Dir(target), 0755); err != nil {
		return err
	}
	staging, err := os.MkdirTemp(filepath.Dir(target), ".worktree-launcher-install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	for _, entry := range entries {
		data := files[entry.Name()]
		if err := os.WriteFile(filepath.Join(staging, entry.Name()), data, 0600); err != nil {
			return err
		}
	}
	env := append(os.Environ(), "HERDR_APP_HOME="+appHome)
	if _, err := install.Run(30*time.Second, env, "herdr-app", "check", staging); err != nil {
		return fmt.Errorf("Native check failed. Installed mod and settings were preserved; the shortcut was not changed.\n%w", err)
	}
	if !originalConfig.Exists || rootSupplied {
		if err := install.EnsureDir(filepath.Dir(configPath), 0755); err != nil {
			return err
		}
		data, err := jsonBytes(config)
		if err != nil {
			return err
		}
		if err := originalConfig.Replace(configPath, data, 0600); err != nil {
			return fmt.Errorf("Project-root settings changed during installation. They were preserved; rerun the installer: %w", err)
		}
	}
	if err := install.EnsureDir(target, 0755); err != nil {
		return err
	}
	for _, entry := range entries {
		data := files[entry.Name()]
		if err := snapshots[entry.Name()].Replace(filepath.Join(target, entry.Name()), data, 0600); err != nil {
			return err
		}
	}
	if changeKeys {
		if err := originalKeys.Check(keysPath); err != nil {
			return fmt.Errorf("Keybindings changed during installation. Mod files are installed; rerun the installer to merge the shortcut: %w", err)
		}
		if originalKeys.Exists {
			backup := fmt.Sprintf("%s.worktree-launcher-%d.bak", keysPath, time.Now().UnixMilli())
			if err := (install.Snapshot{}).Replace(backup, originalKeys.Bytes, 0600); err != nil {
				return err
			}
			fmt.Println("Keybinding backup:", backup)
		}
		data, err := jsonBytes(keys)
		if err != nil {
			return err
		}
		if err := originalKeys.Replace(keysPath, data, 0600); err != nil {
			return fmt.Errorf("Keybindings changed during installation. They were preserved; rerun the installer: %w", err)
		}
	}
	fmt.Println("Installed Worktree Launcher:", target)
	fmt.Println("Native module check passed. Choose Worktree Launcher: Launch Panel… from Herdr's command palette.")
	if !*noShortcut {
		fmt.Println("Shortcut: Command+Shift+G.")
	}
	fmt.Println("Or run: herdr-app do mod.open --name worktree-launcher")
	return nil
}
