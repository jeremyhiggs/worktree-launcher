package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"unicode"
	"unicode/utf8"
)

func panelTTY(args ...string) (string, error) {
	cmd := exec.Command("stty", args...)
	cmd.Stdin = os.Stdin
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func panelSize() (width, height int) {
	width, height = 80, 24
	if size, err := panelTTY("size"); err == nil {
		var rows, cols int
		if _, err := fmt.Sscanf(size, "%d %d", &rows, &cols); err == nil && rows > 2 && cols > 3 {
			width, height = cols, rows
		}
	}
	return
}

const beginPaste = "\x1b[200~"
const endPaste = "\x1b[201~"

type panelKey struct {
	kind string
	text string
	row  int
}

type panelInput struct {
	pending    []byte
	paste      []byte
	inPaste    bool
	pasteLarge bool
}

func (in *panelInput) read(data []byte, idle bool) []panelKey {
	in.pending = append(in.pending, data...)
	var keys []panelKey
	for len(in.pending) > 0 {
		if in.inPaste {
			if end := bytes.Index(in.pending, []byte(endPaste)); end >= 0 {
				in.addPaste(in.pending[:end])
				in.pending = in.pending[end+len(endPaste):]
				if in.pasteLarge {
					keys = append(keys, panelKey{kind: "paste-large"})
				} else {
					keys = append(keys, panelKey{kind: "text", text: strings.ToValidUTF8(string(in.paste), "")})
				}
				in.paste, in.inPaste, in.pasteLarge = nil, false, false
				continue
			}
			// Keep enough bytes to detect a split end marker.
			if len(in.pending) >= len(endPaste) {
				keep := len(in.pending) - len(endPaste) + 1
				in.addPaste(in.pending[:keep])
				in.pending = in.pending[keep:]
			}
			break
		}
		if in.pending[0] == '\x1b' {
			n, escape := panelEscape(in.pending)
			if n == 0 {
				if len(in.pending) == 1 && idle {
					keys = append(keys, panelKey{kind: "escape"})
					in.pending = nil
				} else if len(in.pending) > 64 {
					in.pending = nil
				}
				break
			}
			in.pending = in.pending[n:]
			if escape.kind == "paste" {
				in.inPaste = true
			} else if escape.kind != "" {
				keys = append(keys, escape)
			}
			continue
		}
		if !utf8.FullRune(in.pending) {
			break
		}
		r, n := utf8.DecodeRune(in.pending)
		in.pending = in.pending[n:]
		switch r {
		case '\r', '\n':
			keys = append(keys, panelKey{kind: "enter"})
		case '\t':
			keys = append(keys, panelKey{kind: "tab"})
		case '\x03':
			keys = append(keys, panelKey{kind: "quit"})
		case '\x15':
			keys = append(keys, panelKey{kind: "clear"})
		case '\b', '\x7f':
			keys = append(keys, panelKey{kind: "backspace"})
		default:
			if !unicode.IsControl(r) && (r != utf8.RuneError || n > 1) {
				keys = append(keys, panelKey{kind: "text", text: string(r)})
			}
		}
	}
	return keys
}

func (in *panelInput) addPaste(text []byte) {
	if len(in.paste)+len(text) > 8192 {
		in.pasteLarge = true
	}
	if !in.pasteLarge {
		in.paste = append(in.paste, text...)
	}
}

func panelEscape(data []byte) (int, panelKey) {
	if len(data) < 2 {
		return 0, panelKey{}
	}
	if data[1] != '[' && data[1] != 'O' {
		return 2, panelKey{}
	}
	for i := 2; i < len(data); i++ {
		if data[i] < '@' || data[i] > '~' {
			continue
		}
		n := i + 1
		sequence := string(data[:n])
		switch sequence {
		case beginPaste:
			return n, panelKey{kind: "paste"}
		case "\x1b[A", "\x1bOA":
			return n, panelKey{kind: "up"}
		case "\x1b[B", "\x1bOB":
			return n, panelKey{kind: "down"}
		case "\x1b[Z":
			return n, panelKey{kind: "backtab"}
		}
		if strings.HasPrefix(sequence, "\x1b[<") && data[i] == 'M' {
			var button, col, row int
			if _, err := fmt.Sscanf(sequence[3:i], "%d;%d;%d", &button, &col, &row); err == nil {
				switch button & 67 {
				case 0:
					return n, panelKey{kind: "click", row: row}
				case 64:
					return n, panelKey{kind: "up"}
				case 65:
					return n, panelKey{kind: "down"}
				}
			}
		}
		return n, panelKey{}
	}
	return 0, panelKey{}
}

func panelText(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value)
}
