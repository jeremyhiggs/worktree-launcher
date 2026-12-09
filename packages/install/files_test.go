package install

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestReplacePreservesConcurrentCreation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s, err := Read(path)
	if err != nil || s.Exists {
		t.Fatalf("snapshot: %+v %v", s, err)
	}
	draft, err := Draft(path, []byte("proposed"), 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(draft)
	if err := os.WriteFile(path, []byte("user edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Activate(path, draft); err == nil {
		t.Fatal("overwrote concurrent creation")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "user edit" {
		t.Fatalf("user edit lost: %q %v", data, err)
	}
}

func TestReplacePreservesExistingFileModeAndChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(path, []byte("original"), 0640); err != nil {
		t.Fatal(err)
	}
	s, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Replace(path, []byte("registered"), 0600); err != nil {
		t.Fatal(err)
	}
	next, err := Read(path)
	if err != nil || next.Mode != 0640 || string(next.Bytes) != "registered" {
		t.Fatalf("replacement: %+v %v", next, err)
	}
	if err := s.Replace(path, []byte("stale"), 0600); err == nil {
		t.Fatal("stale snapshot was accepted")
	}
}

func TestRunBoundsOutputWait(t *testing.T) {
	_, err := Run(5*time.Second, nil, "sh", "-c", "sleep 3 &")
	if !errors.Is(err, exec.ErrWaitDelay) {
		t.Fatalf("expected output wait limit, got %v", err)
	}
}
