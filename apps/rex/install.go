package rex

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"worktree-launcher/packages/install"
)

const workspaceBlockRevision = 65
const workspaceRequirement = "Worktree Launcher requires Rex Server 1.1 or later with block plugin support (API revision 65 or later)."
const rexInstallTimeout = 15 * time.Second

var rexVersionPattern = regexp.MustCompile(`^v?([0-9]+)\.([0-9]+)(\.[0-9]+)?([-+][0-9A-Za-z.+-]+)?$`)

const launcherAction = "worktrees_menu"
const launcherPlugin = "worktree-launcher"
const workspaceFlavor = "com.jeremyhiggs.worktrees.launcher"

var launcherActions = []string{launcherAction, "worktrees_open_branch", "worktrees_new_worktree"}

var retiredLauncherActions = []string{
	"worktrees_launch", "worktrees_launch_panel", "worktrees_create",
	"worktrees_open", "worktrees_new_tab", "worktrees_backend",
}

type rexPlugin struct {
	Name, Module string
	Enabled      bool
}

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

func verifyRegistered(config rexConfig) error {
	counts := make(map[string]int, len(launcherActions))
	for _, action := range config.Actions {
		if slices.Contains(retiredLauncherActions, action.Name) {
			return fmt.Errorf("Rex still loads the retired launcher action %s", action.Name)
		}
		counts[action.Name]++
	}
	for _, action := range launcherActions {
		if count := counts[action]; count != 1 {
			return fmt.Errorf("Rex registered %d copies of %s, expected one", count, action)
		}
	}
	for _, diag := range config.Diagnostics {
		if isLauncherAction(diag.Action) {
			return errors.New("Rex reported an action conflict while checking the launcher")
		}
	}
	return nil
}

func isLauncherAction(name string) bool {
	return slices.Contains(launcherActions, name) || slices.Contains(retiredLauncherActions, name)
}

func rexInstallCommand(timeout time.Duration, binary string, args ...string) ([]byte, error) {
	return install.Run(timeout, nil, binary, append([]string{"--autostart=false"}, args...)...)
}

func defaultRexConfigPath(binary string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), rexInstallTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "--autostart=false", "config", "check", "--json")
	cmd.Env = slices.DeleteFunc(cmd.Environ(), func(value string) bool { return strings.HasPrefix(value, "REX_CONFIG=") })
	cmd.WaitDelay = time.Second
	// Rex reports the path even if old Lua files are missing.
	out, cmdErr := cmd.Output()
	var config rexConfig
	if err := json.Unmarshal(out, &config); err == nil && filepath.IsAbs(config.Path) {
		return config.Path, nil
	}
	return "", errors.Join(errors.New("Could not resolve the default configuration path from Rex."), cmdErr)
}

// Register installs the embedded Lua integration.
func Register(args []string) error {
	f := flag.NewFlagSet("register rex", flag.ContinueOnError)
	project := f.String("project-root", "", "existing absolute project directory")
	worktrees := f.String("worktree-root", "", "existing absolute worktree directory")
	path := f.String("path", "", "tool directories to prepend to the server PATH")
	rexFlag := f.String("rex", "", "local Rex executable")
	configFlag := f.String("config", os.Getenv("REX_CONFIG"), "alternate Rex configuration file; skip reload")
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
	alternate := *configFlag != ""
	var entry string
	server := rexServer{Endpoint: os.Getenv("REX_SERVER")}
	if alternate {
		entry, err = alternateRexConfigEntry(*configFlag)
		if err != nil {
			return err
		}
		out, err := rexInstallCommand(rexInstallTimeout, binary, "version", "--json")
		if err != nil {
			return err
		}
		if _, err := checkedRexServer(out, func(rexServer) bool { return true }, "Could not read the Rex CLI version."); err != nil {
			return err
		}
		if server.Endpoint != "" && !strings.HasPrefix(server.Endpoint, "unix:///") {
			return errors.New("Set REX_SERVER to the alternate server's local Unix socket or unset it for registration.")
		}
	} else {
		out, err := rexInstallCommand(rexInstallTimeout, binary, "whoami", "--json")
		if err != nil {
			return err
		}
		server, err = checkedRexServer(out, func(server rexServer) bool {
			return server.Principal.Kind == "peer" && strings.HasPrefix(server.Endpoint, "unix:///")
		}, "Run the installer on the machine hosting your local Rex server.")
		if err != nil {
			return err
		}
		entry, err = defaultRexConfigPath(binary)
		if err != nil {
			return err
		}
	}
	readJSON := func(timeout time.Duration, result any, args ...string) error {
		out, err := rexInstallCommand(timeout, binary, args...)
		if err != nil {
			return err
		}
		if result != nil {
			return json.Unmarshal(out, result)
		}
		return nil
	}
	callWithTimeout := func(timeout time.Duration, result any, args ...string) error {
		return readJSON(timeout, result, append([]string{"--server", server.Endpoint}, args...)...)
	}
	call := func(result any, args ...string) error {
		return callWithTimeout(rexInstallTimeout, result, args...)
	}
	overrides := map[string]any{}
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
		overrides[strings.ReplaceAll(key, "-", "_")] = value
	}
	exe, err := install.Executable()
	if err != nil {
		return err
	}
	check := func(path string) (rexConfig, error) {
		var result rexConfig
		err := readJSON(rexInstallTimeout, &result, "config", "check", path, "--json")
		return result, err
	}
	options := map[string]any{"helper": exe, "rex": binary, "config_entry": entry}
	if alternate {
		if server.Endpoint != "" {
			overrides["endpoint"] = server.Endpoint
		}
		if err := installRexRegistration(entry, overrides, options, check, nil, nil); err != nil {
			return err
		}
		fmt.Println("Alternate Rex configuration installed. Reload skipped. Reload the server that uses this file.")
		return nil
	}
	options["endpoint"] = server.Endpoint
	reload := func() error {
		var loaded rexServer
		if err := call(&loaded, "whoami", "--json"); err != nil {
			return err
		}
		if loaded.InstanceID != server.InstanceID || loaded.Endpoint != server.Endpoint {
			return errors.New("The selected Rex server changed during registration.")
		}
		return call(nil, "config", "reload", "--json")
	}
	verifyReload := func(module string) (bool, error) {
		reloadErr := reload()
		var registration struct {
			Result struct{ Module, Helper, Config string }
		}
		request := `{"action":"` + launcherAction + `","args":{"operation":"registration"}}`
		identityErr := call(&registration, "api", "call", "client.action", request)
		sameConfig := identityErr == nil && registration.Result.Config == entry
		if reloadErr != nil {
			return sameConfig, reloadErr
		}
		if !sameConfig || registration.Result.Module != module || registration.Result.Helper != exe {
			needsRecoveryReload := identityErr != nil || sameConfig || registration.Result.Config == ""
			return needsRecoveryReload, errors.Join(errors.New("Rex did not load this Worktree Launcher registration. Check which configuration the server uses."), identityErr)
		}
		var cfg rexConfig
		if err := call(&cfg, "actions", "--json"); err != nil {
			return true, err
		}
		if err := verifyRegistered(cfg); err != nil {
			return true, err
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
				return true, err
			}
			for _, creator := range creators.Creators {
				if creator.Plugin == launcherPlugin && creator.Availability == nil && slices.Contains(creator.Flavors, workspace) {
					return true, nil
				}
			}
			time.Sleep(min(100*time.Millisecond, time.Until(deadline)))
		}
		return true, errors.New("Rex did not make the Worktree Launcher block available after reloading its config.")
	}
	if err := installRexRegistration(entry, overrides, options, check, verifyReload, reload); err != nil {
		return err
	}
	fmt.Println("Rex configuration reloaded and verified.")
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
