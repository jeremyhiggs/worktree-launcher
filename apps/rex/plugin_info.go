package rex

import (
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"

	launcher "worktree-launcher"
	"worktree-launcher/packages/install"
)

type pluginInfo struct {
	Version  string `json:"version"`
	Platform string `json:"platform"`
	Helper   string `json:"helper"`
	Rex      string `json:"rex,omitempty"`
}

// PluginInfo identifies the running helper without connecting to Rex.
func PluginInfo(rexPath string) (pluginInfo, error) {
	if rexPath != "" && !filepath.IsAbs(rexPath) {
		return pluginInfo{}, errors.New("Supply an absolute Rex CLI path with --rex.")
	}
	helper, err := install.Executable()
	if err != nil {
		return pluginInfo{}, err
	}
	info := pluginInfo{
		Version: launcher.Version(), Platform: runtime.GOOS + "-" + runtime.GOARCH, Helper: helper,
	}
	var binary string
	if rexPath == "" {
		binary, err = rexExecutable()
	} else {
		binary, err = exec.LookPath(rexPath)
	}
	if err == nil {
		info.Rex, _ = filepath.Abs(binary)
	}
	return info, nil
}
