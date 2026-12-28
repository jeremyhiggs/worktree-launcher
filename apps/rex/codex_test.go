package rex

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"worktree-launcher/packages/testfixture"
)

func TestCodexResumeThreadRequiresAnUnambiguousCheckout(t *testing.T) {
	const thread = "00000000-0000-7000-8000-000000000001"
	got, interactive := codexResumeThread([]string{"/bin/codex", "resume", "--sandbox", "workspace-write", "--no-alt-screen", thread})
	if got != thread || interactive {
		t.Fatalf("explicit resume = %q, interactive %v; want %q", got, interactive, thread)
	}
	got, interactive = codexResumeThread([]string{"codex", "resume"})
	if got != "" || !interactive {
		t.Fatalf("interactive resume = %q, interactive %v", got, interactive)
	}
	got, interactive = codexResumeThread([]string{"codex", "resume", "--profile", thread})
	if got != "" || !interactive {
		t.Fatalf("profile value confused with a resume thread: %q, interactive %v", got, interactive)
	}
	for _, argv := range [][]string{
		{"codex", "resume", "--last", thread},
		{"codex", "resume", thread, "--cd=/other"},
		{"codex", "resume", thread, "-C/other"},
		{"codex", "resume", "--worktree", "other"},
		{"codex", "resume", "--remote", "host"},
		{"codex", "resume", "--profile"},
		{"codex", "resume", "--unknown"},
		{"other", "resume", thread},
	} {
		if got, interactive := codexResumeThread(argv); got != "" || interactive {
			t.Errorf("accepted an ambiguous resume: %v", argv)
		}
	}
}

func writeCodexRollout(t *testing.T, thread, log string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	dir := filepath.Join(home, "sessions", "2026", "12", "28")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "rollout-2026-12-28T12-00-00-"+thread+".jsonl")
	if err := os.WriteFile(path, []byte(log), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCodexThreadDirectoryUsesLatestMatchingTurn(t *testing.T) {
	const thread = "00000000-0000-7000-8000-000000000001"
	log := `{"type":"session_meta","payload":{"id":"` + thread + `","cwd":"/original"}}
{"type":"turn_context","payload":{"cwd":"/earlier"}}
{"type":"response_item","payload":{"text":"` + strings.Repeat("x", 1<<20) + `"}}
{"type":"turn_context","payload":{"cwd":"/checkout/src"}}
{"type":"turn_context","payload":{"cwd":"relative"}}
{"type":"response_item","payload":{"cwd":"/unrelated"}}
{"type":"turn_context","payload":`
	path := writeCodexRollout(t, thread, log)
	if got := codexThreadDirectory(thread); got != "/checkout/src" {
		t.Fatalf("directory = %q, want /checkout/src", got)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(log, thread, "different-thread", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if got := codexThreadDirectory(thread); got != "" {
		t.Fatalf("read a directory from a different thread: %q", got)
	}
}

func TestReportedCodexDirectoryRequiresTheSameWorktree(t *testing.T) {
	const thread = "00000000-0000-7000-8000-000000000002"
	f := testfixture.Setup(t)
	linked := filepath.Join(f.Root, "linked checkout")
	f.Git(t, "worktree", "add", "-b", "feature", linked)
	subdir := filepath.Join(linked, "src")
	if err := os.Mkdir(subdir, 0700); err != nil {
		t.Fatal(err)
	}
	writeCodexRollout(t, thread, fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"cwd":%q}}
{"type":"turn_context","payload":{"cwd":%q}}
`, thread, f.Repo, subdir))
	if got := reportedCodexDirectory(thread, linked); got != subdir {
		t.Fatalf("directory = %q, want %q", got, subdir)
	}
	for _, shell := range []string{f.Repo, f.Home, "relative"} {
		if got := reportedCodexDirectory(thread, shell); got != "" {
			t.Errorf("accepted %q for shell directory %q", got, shell)
		}
	}
}
