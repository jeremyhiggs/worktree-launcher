package worktree

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCommandTimeoutCancelsTheProcess(t *testing.T) {
	if os.Getenv("WL_GIT_TIMEOUT_FIXTURE") == "1" {
		time.Sleep(20 * time.Second)
		return
	}
	t.Setenv("WL_GIT_TIMEOUT_FIXTURE", "1")
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = commandTimeout(20*time.Millisecond, "", binary, "-test.run=^TestCommandTimeoutCancelsTheProcess$"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected a deadline error, got %v", err)
	}
}

func TestGitEnvironmentMatchesGitLocalVariables(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable for integration fixture")
	}
	output, err := Git("", "rev-parse", "--local-env-vars")
	if err != nil {
		t.Fatal(err)
	}
	local := strings.Fields(output)
	keep := []string{"HC_SOCKET=fixture.sock", "HC_SESSION=custom", "GIT_CONFIG_GLOBAL=gitconfig", "GIT_SSH_COMMAND=ssh", "PATH=bin"}
	env := slices.Clone(keep)
	for _, key := range local {
		env = append(env, key+"=foreign")
	}
	if got := withoutGitContext(env); !slices.Equal(got, keep) {
		t.Fatalf("repository-local Git variables must be removed without changing other settings: %q", got)
	}
}

func TestWorktrunkMiseEnvironment(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("MISE_SHIMS_UNTRUSTED_CONFIG", "error")
	t.Setenv("MISE_AUTO_INSTALL", "1")
	shim := "#!/bin/sh\nprintf '%s %s' \"$MISE_SHIMS_UNTRUSTED_CONFIG\" \"$MISE_AUTO_INSTALL\"\n"
	if err := os.WriteFile(filepath.Join(bin, "wt"), []byte(shim), 0755); err != nil {
		t.Fatal(err)
	}
	out, err := commandTimeout(time.Second, bin, "wt")
	if err != nil || string(out) != "skip 0" {
		t.Fatalf("Worktrunk should skip untrusted mise config with auto-install disabled: %q, %v", out, err)
	}
}

func TestPythonLiteralMetadata(t *testing.T) {
	for _, text := range []string{
		"[project]\nname = \"python-app\" # comment\n",
		"['project']\n'name' = 'python-app'\n",
		"project.name = \"python-app\"\n",
		"[tool.poetry]\nname = \"old\"\n[project]\nname = \"python-app\"\n",
		"[project]\nname = \"\"\"python-app\"\"\"\n",
		"[project]\nname = \"\"\"\npython-app\"\"\"\n",
		"[project]\nname = \"python\\u002dapp\"\n",
		"[project]\nname = \"python\\U0000002dapp\"\n",
		"[build-system]\nrequires = [\"setuptools\", \"wheel\"]\n[project]\nname = \"python-app\"\n",
		"[[plugins]]\nproject.name = \"plugin-app\"\n[project]\nname = \"python-app\"\n",
		"[project]\ndescription = \"\"\"\n[project]\nname = \"pretend\"\n\"\"\"\nname = \"python-app\"\n",
		"[project]\ndescription = '''\n[project]\nname = 'pretend'\n'''\nname = 'python-app'\n",
	} {
		if got := pythonName(text); got != "python-app" {
			t.Errorf("pythonName(%q) = %q", text, got)
		}
	}
	for _, text := range []string{"[build-system]\nname = \"other\"\n", "\"project.name\" = \"other\"\n", "[[plugins]]\nproject.name = \"plugin-app\"\n", "[project]\nname = \"@team/invalid\"\n", "[project]\nname = \"../escape\"\n", "[project]\nname = \"first\"\nname = \"second\"\n", "[project]\ndescription = \"\"\"unterminated\nname = \"pretend\"\n", "[project]\nname = \"invalid\\\ncontinuation\"\n"} {
		if got := pythonName(text); got != "" {
			t.Errorf("unsafe pythonName(%q) = %q", text, got)
		}
	}
}
