package rex

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"worktree-launcher/packages/worktree"
)

var codexThreadID = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func resumedCodexDirectory(pid int, reportedThread, shellCWD string) string {
	if runtime.GOOS != "linux" || pid <= 0 {
		return ""
	}
	process, err := os.OpenRoot(filepath.Join("/proc", strconv.Itoa(pid)))
	if err != nil {
		return ""
	}
	defer process.Close()
	status, err := process.ReadFile("status")
	if err != nil || !sameProcessUser(string(status)) {
		return ""
	}
	command, err := process.ReadFile("cmdline")
	if err != nil {
		return ""
	}
	argv := strings.Split(strings.TrimSuffix(string(command), "\x00"), "\x00")
	thread, interactive := codexResumeThread(argv)
	if interactive {
		return reportedCodexDirectory(reportedThread, shellCWD)
	}
	return codexThreadDirectory(thread)
}

func sameProcessUser(status string) bool {
	for line := range strings.SplitSeq(status, "\n") {
		if value, ok := strings.CutPrefix(line, "Uid:"); ok {
			ids := strings.Fields(value)
			uid := strconv.Itoa(os.Geteuid())
			return len(ids) >= 2 && ids[0] == uid && ids[1] == uid
		}
	}
	return false
}

func codexResumeThread(argv []string) (thread string, interactive bool) {
	if len(argv) < 2 || filepath.Base(argv[0]) != "codex" || argv[1] != "resume" {
		return "", false
	}
	for _, arg := range argv[2:] {
		option, _, _ := strings.Cut(arg, "=")
		switch option {
		case "--last", "--cd", "--worktree", "--remote", "--cloud":
			return "", false
		}
		if strings.HasPrefix(option, "-C") {
			return "", false
		}
	}
	for args := argv[2:]; len(args) > 0; args = args[1:] {
		if codexThreadID.MatchString(args[0]) {
			return strings.ToLower(args[0]), false
		}
		switch option, _, inline := strings.Cut(args[0], "="); option {
		case "--sandbox", "-s", "--ask-for-approval", "-a", "--config", "-c", "--model", "-m", "--profile", "-p":
			if !inline {
				if len(args) < 2 {
					return "", false
				}
				args = args[1:]
			}
		case "--no-alt-screen", "--all":
		default:
			return "", false
		}
	}
	return "", true
}

func reportedCodexDirectory(thread, shellCWD string) string {
	if !filepath.IsAbs(shellCWD) {
		return ""
	}
	cwd := codexThreadDirectory(thread)
	if cwd == "" {
		return ""
	}
	saved, err := worktree.Identify(cwd)
	if err != nil {
		return ""
	}
	if cwd != shellCWD {
		shell, err := worktree.Identify(shellCWD)
		if err != nil || saved != shell {
			return ""
		}
	}
	return cwd
}

func codexThreadDirectory(thread string) string {
	if !codexThreadID.MatchString(thread) {
		return ""
	}
	thread = strings.ToLower(thread)
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		home = filepath.Join(userHome, ".codex")
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return ""
	}
	defer root.Close()
	files, err := fs.Glob(root.FS(), "sessions/*/*/*/rollout-*-"+thread+".jsonl")
	if err != nil || len(files) != 1 {
		return ""
	}
	info, err := root.Lstat(files[0])
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	file, err := root.Open(files[0])
	if err != nil {
		return ""
	}
	defer file.Close()
	return readCodexDirectory(file, thread)
}

func readCodexDirectory(input io.Reader, thread string) string {
	reader := bufio.NewReaderSize(input, 1<<20)
	var directory string
	var matched bool
	for {
		line, err := reader.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			for errors.Is(err, bufio.ErrBufferFull) {
				_, err = reader.ReadSlice('\n')
			}
		} else if bytes.Contains(line, []byte(`"session_meta"`)) || bytes.Contains(line, []byte(`"turn_context"`)) {
			var record struct {
				Type    string
				Payload struct{ ID, CWD string }
			}
			if json.Unmarshal(line, &record) == nil {
				if record.Type == "session_meta" {
					if record.Payload.ID != thread {
						return ""
					}
					matched = true
					if directory == "" && filepath.IsAbs(record.Payload.CWD) {
						directory = record.Payload.CWD
					}
				}
				if matched && record.Type == "turn_context" && filepath.IsAbs(record.Payload.CWD) {
					directory = record.Payload.CWD
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return directory
			}
			return ""
		}
	}
}
