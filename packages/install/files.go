// Package install manages app registration files.
package install

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Snapshot identifies an existing regular file or an absent destination.
type Snapshot struct {
	Bytes  []byte
	Mode   os.FileMode
	Exists bool
}

func Read(path string) (Snapshot, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return Snapshot{}, nil
	}
	if err != nil {
		return Snapshot{}, err
	}
	if !info.Mode().IsRegular() {
		return Snapshot{}, fmt.Errorf("expected a regular file at %s", path)
	}
	data, err := os.ReadFile(path)
	return Snapshot{Bytes: data, Mode: info.Mode().Perm(), Exists: true}, err
}

func (s Snapshot) Check(path string) error {
	current, err := Read(path)
	if err != nil {
		return err
	}
	if current.Exists != s.Exists || current.Mode != s.Mode || !bytes.Equal(current.Bytes, s.Bytes) {
		return fmt.Errorf("%s changed during installation", path)
	}
	return nil
}

// Draft stages bytes beside their destination so the final change stays atomic.
func Draft(path string, data []byte, mode os.FileMode) (string, error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".worktree-launcher-*")
	if err != nil {
		return "", err
	}
	name := f.Name()
	if err := f.Chmod(mode); err != nil {
		f.Close()
		os.Remove(name)
		return "", err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		os.Remove(name)
		return "", err
	}
	return name, nil
}

// Activate refuses a changed snapshot and never replaces a newly created file.
func (s Snapshot) Activate(path, draft string) error {
	if err := s.Check(path); err != nil {
		return err
	}
	if s.Exists {
		return os.Rename(draft, path)
	}
	return os.Link(draft, path)
}

func (s Snapshot) Replace(path string, data []byte, mode os.FileMode) error {
	if s.Exists {
		mode = s.Mode
	}
	draft, err := Draft(path, data, mode)
	if err != nil {
		return err
	}
	defer os.Remove(draft)
	return s.Activate(path, draft)
}

func EnsureDir(path string, mode os.FileMode) error {
	if err := os.MkdirAll(path, mode); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("expected a directory at %s", path)
	}
	return nil
}

// Executable resolves the exact current binary, not another command on PATH.
func Executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

func Directory(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("supply an absolute directory")
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("expected a directory")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	return f.Close()
}

func Run(timeout time.Duration, env []string, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = time.Second
	cmd.Env = env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = strings.TrimSpace(string(out))
		}
		if message != "" {
			return nil, fmt.Errorf("%s: %w", message, err)
		}
	}
	return out, err
}
