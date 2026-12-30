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
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"worktree-launcher/packages/install"
)

//go:embed worktree_launcher.lua
var launcherModule []byte

//go:embed workspace_block.lua
var workspaceModule []byte

const registrationStart = "-- BEGIN Worktree Launcher for Rex"
const registrationEnd = "-- END Worktree Launcher for Rex"
const workspaceBlockRevision = 65
const workspaceRequirement = "Worktree Launcher requires Rex Server 1.1 or later with block plugin support (API revision 65 or later)."
const rexInstallTimeout = 15 * time.Second

var rexVersionPattern = regexp.MustCompile(`^v?([0-9]+)\.([0-9]+)(\.[0-9]+)?([-+][0-9A-Za-z.+-]+)?$`)

const launcherAction = "worktrees_menu"
const launcherPlugin = "worktree-launcher"
const workspaceFlavor = "com.jeremyhiggs.worktrees.launcher"

var launcherActions = []string{
	launcherAction, "worktrees_launch_panel", "worktrees_create",
	"worktrees_open", "worktrees_new_tab", "worktrees_backend",
}

type rexPlugin struct{ Name, Module string }

type rexConfig struct {
	Path        string
	Actions     []struct{ Name string }
	Diagnostics []struct{ Action string }
	Plugins     []rexPlugin
}

type rexBlockCreators struct {
	Creators []struct {
		Plugin       string
		Availability *json.RawMessage
		Flavors      []struct{ Flavor string }
	}
}

type rexServer struct {
	Endpoint    string `json:"endpoint"`
	InstanceID  string `json:"instance_id"`
	Version     string `json:"rex_version"`
	APIRevision int    `json:"api_revision"`
	Principal   struct{ Kind string }
}

func supportsRexVersion(version string, revision int) bool {
	if revision < workspaceBlockRevision {
		return false
	}
	parts := rexVersionPattern.FindStringSubmatch(version)
	if parts == nil {
		return false
	}
	major, majorErr := strconv.Atoi(parts[1])
	minor, minorErr := strconv.Atoi(parts[2])
	return majorErr == nil && minorErr == nil && (major > 1 || major == 1 && minor >= 1)
}

func checkedRexServer(identity []byte, matches func(rexServer) bool, mismatch string) (rexServer, error) {
	var server rexServer
	if json.Unmarshal(identity, &server) != nil || !matches(server) {
		return rexServer{}, errors.New(mismatch)
	}
	if !supportsRexVersion(server.Version, server.APIRevision) {
		return rexServer{}, errors.New(workspaceRequirement)
	}
	return server, nil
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
	count := 0
	for _, action := range config.Actions {
		if action.Name == launcherAction {
			count++
		} else if slices.Contains(launcherActions, action.Name) {
			return fmt.Errorf("Rex still loads the retired launcher action %s", action.Name)
		}
	}
	if count != 1 {
		return fmt.Errorf("Rex registered %d copies of %s, expected one", count, launcherAction)
	}
	for _, diag := range config.Diagnostics {
		if slices.Contains(launcherActions, diag.Action) {
			return errors.New("Rex reported an action conflict while checking the launcher")
		}
	}
	return nil
}

func rexInstallCommand(timeout time.Duration, binary string, args ...string) ([]byte, error) {
	return install.Run(timeout, nil, binary, append([]string{"--autostart=false"}, args...)...)
}

func installRexModule(dir string) (string, error) {
	hash := sha256.New()
	hash.Write(launcherModule)
	hash.Write(workspaceModule)
	storage := filepath.Join(dir, "worktree-launcher")
	bundle := filepath.Join(storage, hex.EncodeToString(hash.Sum(nil))[:24])
	for _, path := range []string{storage, bundle} {
		if err := install.EnsureDir(path, 0700); err != nil {
			return "", err
		}
	}
	for name, content := range map[string][]byte{"worktree_launcher.lua": launcherModule, "workspace_block.lua": workspaceModule} {
		modulePath := filepath.Join(bundle, name)
		s, err := install.Read(modulePath)
		if err != nil {
			return "", err
		}
		if s.Exists {
			if !bytes.Equal(s.Bytes, content) {
				return "", fmt.Errorf("An installed launcher file differs from its bundle at %s", modulePath)
			}
		} else if err := s.Replace(modulePath, content, 0600); err != nil {
			return "", err
		}
	}
	return filepath.Join(bundle, "worktree_launcher.lua"), nil
}

// Register adds the embedded Lua integration to the running local server.
func Register(args []string) error {
	f := flag.NewFlagSet("register rex", flag.ContinueOnError)
	project := f.String("project-root", "", "existing absolute project directory")
	worktrees := f.String("worktree-root", "", "existing absolute worktree directory")
	path := f.String("path", "", "tool directories to prepend to the server PATH")
	rexFlag := f.String("rex", "", "local Rex executable")
	f.Usage = func() {
		fmt.Fprintln(f.Output(), "Usage: worktree-launcher register rex [options]")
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
	out, err := rexInstallCommand(rexInstallTimeout, binary, "whoami", "--json")
	if err != nil {
		return err
	}
	server, err := checkedRexServer(out, func(server rexServer) bool {
		return server.Principal.Kind == "peer" && strings.HasPrefix(server.Endpoint, "unix:///")
	}, "Run the installer on the machine hosting your local Rex server.")
	if err != nil {
		return err
	}
	callWithTimeout := func(timeout time.Duration, result any, args ...string) error {
		out, err := rexInstallCommand(timeout, binary, append([]string{"--server", server.Endpoint}, args...)...)
		if err != nil {
			return err
		}
		if result != nil {
			return json.Unmarshal(out, result)
		}
		return nil
	}
	call := func(result any, args ...string) error {
		return callWithTimeout(rexInstallTimeout, result, args...)
	}
	var current rexConfig
	if err := call(&current, "config", "check", "--json"); err != nil {
		return err
	}
	if current.Plugins == nil {
		return errors.New(workspaceRequirement)
	}
	if slices.ContainsFunc(current.Plugins, func(plugin rexPlugin) bool {
		return plugin.Name == launcherPlugin && !strings.HasPrefix(plugin.Module, launcherPlugin+".")
	}) {
		return errors.New("A Rex plugin already uses the name worktree-launcher. Resolve the conflict before registering.")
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
			if slices.Contains(launcherActions, action.Name) {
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
	for _, retired := range []string{"workspace_block", "headless", "panel", "panel_app"} {
		delete(settings, retired)
	}
	exe, err := install.Executable()
	if err != nil {
		return err
	}
	options := maps.Clone(settings)
	options["helper"], options["rex"], options["endpoint"] = exe, binary, server.Endpoint
	if _, configured := settings["path"]; !configured {
		if path := os.Getenv("PATH"); path != "" {
			options["path"] = path
		}
	}
	if err := install.EnsureDir(filepath.Dir(current.Path), 0700); err != nil {
		return err
	}
	module, err := installRexModule(filepath.Dir(current.Path))
	if err != nil {
		return err
	}
	blockPlugin := rexPlugin{
		Name:   launcherPlugin,
		Module: launcherPlugin + "." + filepath.Base(filepath.Dir(module)) + ".workspace_block",
	}
	options["workspace_module"] = blockPlugin.Module
	settingsJSON, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	optionsJSON, err := json.Marshal(options)
	if err != nil {
		return err
	}
	registration := "if rex.plugin then\n  dofile(" + luaLiteral(module) + ")(rex.json.decode(" + luaLiteral(string(optionsJSON)) + "))\nend\n"
	contents := []byte(before + registrationStart + "\n-- Settings: " + string(settingsJSON) + "\n" + registration + registrationEnd + "\n" + after)
	reload := func() error {
		if err := call(nil, "config", "reload", "--json"); err != nil {
			return err
		}
		var cfg rexConfig
		if err := call(&cfg, "actions", "--json"); err != nil {
			return err
		}
		if err := verifyRegistered(cfg); err != nil {
			return err
		}
		// Rex starts plugins in the background after config reload.
		deadline := time.Now().Add(5 * time.Second)
		workspace := struct{ Flavor string }{Flavor: workspaceFlavor}
		for remaining := time.Until(deadline); remaining > 0; remaining = time.Until(deadline) {
			var creators rexBlockCreators
			if err := callWithTimeout(remaining, &creators, "api", "call", "block_creator.list"); err != nil {
				if time.Until(deadline) <= 0 {
					break
				}
				return err
			}
			for _, creator := range creators.Creators {
				if creator.Plugin == launcherPlugin && creator.Availability == nil && slices.Contains(creator.Flavors, workspace) {
					return nil
				}
			}
			time.Sleep(min(100*time.Millisecond, time.Until(deadline)))
		}
		return errors.New("Rex did not make the Worktree Launcher block available after reloading its config.")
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
		if !slices.Contains(checked.Plugins, blockPlugin) {
			return errors.New("Rex did not load the Worktree Launcher block declaration. Check for a plugin with the same name.")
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
	fmt.Println("Registered Worktree Launcher for Rex. Choose Worktree Launcher… from the command palette.")
	var probe struct {
		Result struct {
			Protocol  int
			Git       bool
			Worktrunk bool
		}
	}
	probeRequest := `{"action":"` + launcherAction + `","args":{"operation":"capabilities"}}`
	if err := call(&probe, "api", "call", "client.action", probeRequest); err != nil || probe.Result.Protocol != 1 {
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
