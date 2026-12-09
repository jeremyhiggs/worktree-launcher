package rex

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	launcher "worktree-launcher"
	"worktree-launcher/packages/install"
)

//go:embed worktree_launcher.lua
var launcherModule []byte

const registrationStart = "-- BEGIN Worktree Launcher for Rex"
const registrationEnd = "-- END Worktree Launcher for Rex"

var requiredActions = []string{"worktrees_launch", "worktrees_launch_panel", "worktrees_create", "worktrees_open", "worktrees_new_tab", "worktrees_backend"}

type rexConfig struct {
	Path        string
	Actions     []struct{ Name string }
	Diagnostics []struct{ Action string }
}

func parseRegistration(text string) (string, string, map[string]any, error) {
	opening := regexp.MustCompile("(?m)^" + regexp.QuoteMeta(registrationStart) + "$")
	closing := regexp.MustCompile("(?m)^" + regexp.QuoteMeta(registrationEnd) + "$")
	starts, ends := opening.FindAllStringIndex(text, -1), closing.FindAllStringIndex(text, -1)
	if len(starts) == 0 && len(ends) == 0 {
		return "", text, nil, nil
	}
	if len(starts) != 1 || len(ends) != 1 || ends[0][0] < starts[0][1] {
		return "", "", nil, errors.New("The Worktree Launcher registration in init.lua has incomplete or duplicate markers.")
	}
	start, end := starts[0][0], ends[0][1]
	lines := strings.SplitN(text[start:end], "\n", 3)
	var settings map[string]any
	if len(lines) < 3 || !strings.HasPrefix(lines[1], "-- Settings: ") || json.Unmarshal([]byte(strings.TrimPrefix(lines[1], "-- Settings: ")), &settings) != nil || settings == nil || end >= len(text) || text[end] != '\n' {
		return "", "", nil, errors.New("The Worktree Launcher registration in init.lua has unexpected content.")
	}
	return text[:start], text[end+1:], settings, nil
}

func luaLiteral(value string) string {
	delimiter := "="
	for strings.Contains(value, "]"+delimiter+"]") {
		delimiter += "="
	}
	return "[" + delimiter + "[" + value + "]" + delimiter + "]"
}

func verifyRegistered(config rexConfig) error {
	for _, name := range requiredActions {
		count := 0
		for _, action := range config.Actions {
			if action.Name == name {
				count++
			}
		}
		if count != 1 {
			return fmt.Errorf("Rex did not register exactly one %s action", name)
		}
	}
	for _, diag := range config.Diagnostics {
		if slices.Contains(requiredActions, diag.Action) {
			return errors.New("Rex reported an action conflict while checking the launcher")
		}
	}
	return nil
}

func rexInstallCommand(binary string, args ...string) ([]byte, error) {
	return install.Run(15*time.Second, nil, binary, append([]string{"--autostart=false"}, args...)...)
}

func installRexModule(dir string) (string, error) {
	digest := sha256.Sum256(launcherModule)
	storage := filepath.Join(dir, "worktree-launcher")
	bundle := filepath.Join(storage, hex.EncodeToString(digest[:])[:24])
	for _, path := range []string{storage, bundle} {
		if err := install.EnsureDir(path, 0700); err != nil {
			return "", err
		}
	}
	modulePath := filepath.Join(bundle, "worktree_launcher.lua")
	s, err := install.Read(modulePath)
	if err != nil {
		return "", err
	}
	if s.Exists {
		if !bytes.Equal(s.Bytes, launcherModule) {
			return "", fmt.Errorf("An installed launcher file differs from its bundle at %s", modulePath)
		}
	} else if err := s.Replace(modulePath, launcherModule, 0600); err != nil {
		return "", err
	}
	return modulePath, nil
}

// Register registers the embedded Lua integration on the running local server.
func Register(args []string, desktop bool) error {
	name := "rex-server"
	if desktop {
		name = "rex"
	}
	f := flag.NewFlagSet("register "+name, flag.ContinueOnError)
	project := f.String("project-root", "", "existing absolute project directory")
	worktrees := f.String("worktree-root", "", "existing absolute worktree directory")
	path := f.String("path", "", "tool directories to prepend to the server PATH")
	rexFlag := f.String("rex", "", "local Rex executable")
	var panelFlag *string
	if desktop {
		panelFlag = f.String("panel", "", "panel application bundle on macOS or executable on Linux (default: bundled libexec panel)")
	}
	f.Usage = func() {
		fmt.Fprintf(f.Output(), "Usage: worktree-launcher register %s [options]\n", name)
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
	binary, err := rexExecutable()
	if *rexFlag != "" {
		binary, err = exec.LookPath(*rexFlag)
	}
	if err != nil {
		return err
	}
	binary, err = filepath.Abs(binary)
	if err != nil {
		return err
	}
	var server struct {
		Endpoint  string
		Principal struct{ Kind string }
	}
	out, err := rexInstallCommand(binary, "whoami", "--json")
	if err != nil {
		return err
	}
	if json.Unmarshal(out, &server) != nil || server.Principal.Kind != "peer" || !strings.HasPrefix(server.Endpoint, "unix:///") {
		return errors.New("Run the installer on the machine hosting your local Rex server.")
	}
	call := func(result any, args ...string) error {
		out, err := rexInstallCommand(binary, append([]string{"--server", server.Endpoint}, args...)...)
		if err != nil {
			return err
		}
		if result != nil {
			return json.Unmarshal(out, result)
		}
		return nil
	}
	var current rexConfig
	if err := call(&current, "config", "check", "--json"); err != nil {
		return err
	}
	if !filepath.IsAbs(current.Path) {
		return errors.New("Rex did not report an absolute config path.")
	}
	original, err := install.Read(current.Path)
	if err != nil {
		return err
	}
	if !utf8.Valid(original.Bytes) {
		return errors.New("Rex init.lua must contain valid UTF-8.")
	}
	before, after, settings, err := parseRegistration(string(original.Bytes))
	if err != nil {
		return err
	}
	if settings == nil {
		for _, action := range current.Actions {
			if slices.Contains(requiredActions, action.Name) {
				return errors.New("Rex already loads a manually registered Worktree Launcher. Remove that registration before installing.")
			}
		}
		settings = map[string]any{}
	}
	supplied := map[string]bool{}
	f.Visit(func(f *flag.Flag) { supplied[f.Name] = true })
	for key, value := range map[string]string{"project-root": *project, "worktree-root": *worktrees, "path": *path} {
		if !supplied[key] {
			continue
		}
		if value == "" || strings.ContainsFunc(value, unicode.IsControl) {
			return fmt.Errorf("Invalid --%s value.", key)
		}
		if key != "path" {
			if err := install.Directory(value); err != nil {
				return fmt.Errorf("Supply --%s with an existing absolute directory: %w", key, err)
			}
		}
		settings[strings.ReplaceAll(key, "-", "_")] = value
	}
	exe, err := install.Executable()
	if err != nil {
		return err
	}
	options := maps.Clone(settings)
	options["helper"], options["rex"], options["endpoint"], options["headless"] = exe, binary, server.Endpoint, true
	options["version"] = launcher.Version()
	if _, configured := settings["path"]; !configured {
		if path := os.Getenv("PATH"); path != "" {
			options["path"] = path
		}
	}
	if desktop {
		panelPath := *panelFlag
		if panelPath == "" {
			name := "WorktreeLauncherPanel"
			if runtime.GOOS == "darwin" {
				name = "Worktree Launcher.app"
			}
			panelPath = filepath.Join(filepath.Dir(exe), "libexec", name)
		}
		panelPath, err = filepath.Abs(panelPath)
		if err != nil {
			return err
		}
		executable := panelPath
		if runtime.GOOS == "darwin" {
			executable = filepath.Join(panelPath, "Contents", "MacOS", "WorktreeLauncherPanel")
		}
		info, checkErr := os.Stat(executable)
		if checkErr == nil && (!info.Mode().IsRegular() || info.Mode().Perm()&0100 == 0) {
			checkErr = errors.New("panel is not executable")
		}
		if checkErr == nil {
			// Start the panel only in its no-window check mode. This catches
			// missing shared libraries, incompatible OS/architecture and loader errors.
			_, checkErr = install.Run(5*time.Second, nil, executable, "--check")
		}
		if checkErr != nil {
			if *panelFlag != "" {
				return fmt.Errorf("Supplied Rex desktop panel is unavailable: %w", checkErr)
			}
			fmt.Fprintf(os.Stderr, "Rex desktop panel unavailable (%v); registering the native palette only. Install the platform release archive or missing desktop runtime libraries, then register rex again.\n", checkErr)
		} else {
			options["headless"] = false
			if runtime.GOOS == "darwin" {
				options["panel_app"] = panelPath
			} else {
				options["panel"] = panelPath
			}
		}
	}
	if err := install.EnsureDir(filepath.Dir(current.Path), 0700); err != nil {
		return err
	}
	module, err := installRexModule(filepath.Dir(current.Path))
	if err != nil {
		return err
	}
	settingsJSON, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	optionsJSON, err := json.Marshal(options)
	if err != nil {
		return err
	}
	contents := []byte(before + registrationStart + "\n-- Settings: " + string(settingsJSON) + "\ndo\n  dofile(" + luaLiteral(module) + ")(rex.json.decode(" + luaLiteral(string(optionsJSON)) + "))\nend\n" + registrationEnd + "\n" + after)
	reload := func() error {
		if err := call(nil, "config", "reload", "--json"); err != nil {
			return err
		}
		var cfg rexConfig
		if err := call(&cfg, "actions", "--json"); err != nil {
			return err
		}
		return verifyRegistered(cfg)
	}
	if original.Exists && bytes.Equal(original.Bytes, contents) {
		if err := reload(); err != nil {
			return err
		}
	} else {
		mode := os.FileMode(0600)
		if original.Exists {
			mode = original.Mode
		}
		draft, err := install.Draft(current.Path, contents, mode)
		if err != nil {
			return err
		}
		defer os.Remove(draft)
		var checked rexConfig
		if err := call(&checked, "config", "check", draft, "--json"); err != nil {
			return err
		}
		if err := verifyRegistered(checked); err != nil {
			return err
		}
		if err := original.Activate(current.Path, draft); err != nil {
			return fmt.Errorf("Rex init.lua changed while installing: %w", err)
		}
		if err := reload(); err != nil {
			installed := install.Snapshot{Exists: true, Mode: mode, Bytes: contents}
			if restoreErr := installed.Check(current.Path); restoreErr != nil {
				return errors.Join(err, restoreErr)
			}
			var restoreErr error
			if original.Exists {
				restoreErr = installed.Replace(current.Path, original.Bytes, original.Mode)
			} else {
				restoreErr = os.Remove(current.Path)
			}
			if restoreErr != nil {
				return errors.Join(err, restoreErr)
			}
			return errors.Join(err, call(nil, "config", "reload", "--json"))
		}
	}
	fmt.Println("Registered Worktree Launcher for Rex. Choose Worktree Launcher: Launch… from the command palette.")
	if options["headless"] == false {
		fmt.Println("Desktop panel: registered. Choose Worktree Launcher: Launch Panel… on the connected local desktop.")
	} else {
		fmt.Println("Desktop panel: not registered (native palette only).")
	}
	var probe struct {
		Result struct {
			Protocol  int
			Git       bool
			Worktrunk bool
		}
	}
	if err := call(&probe, "api", "call", "client.action", `{"action":"worktrees_backend","args":{"operation":"capabilities"}}`); err != nil || probe.Result.Protocol != 1 {
		fmt.Fprintln(os.Stderr, "Could not verify the registered Rex helper's runtime tools. Check Git and Worktrunk on the server.")
	} else {
		if probe.Result.Git {
			fmt.Println("Git: available.")
		} else {
			fmt.Fprintln(os.Stderr, "Git: missing on the Rex server's launcher PATH; install Git to use the launcher.")
		}
		if probe.Result.Worktrunk {
			fmt.Println("Worktrunk (wt): available.")
		} else {
			fmt.Fprintln(os.Stderr, "Worktrunk (wt): missing on the Rex server's launcher PATH; install it to create worktrees.")
		}
	}
	return nil
}
