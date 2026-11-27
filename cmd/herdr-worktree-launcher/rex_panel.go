package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type rexPanelOptions struct {
	launcherConfig
	Path       string            `json:"path"`
	Current    string            `json:"current"`
	Rex        string            `json:"rex"`
	InstanceID string            `json:"instance_id"`
	SessionID  string            `json:"session_id"`
	ClientID   string            `json:"client_id"`
	Palette    map[string]string `json:"palette"`
}

var rexPanelRenderer = runRexPanel

func (options *rexPanelOptions) setup() error {
	if options.SessionID == "" || options.InstanceID == "" {
		return errors.New("Open the Worktree Launcher panel from a running Rex session.")
	}
	if options.Path != "" {
		if err := os.Setenv("PATH", options.Path+string(os.PathListSeparator)+os.Getenv("PATH")); err != nil {
			return err
		}
	}
	if options.Rex == "" {
		options.Rex = "rex"
	}
	return nil
}

type panelChoice struct {
	label      string
	selectItem func()
}

type panelRow struct {
	label  string
	field  string
	active bool
	click  func()
}

type rexPanel struct {
	options  rexPanelOptions
	width    int
	height   int
	focus    string
	chooser  string
	filter   string
	index    int
	visible  []panelRow
	updates  chan func()
	status   string
	scanning bool
	busy     bool
	closed   bool
	opened   bool
	projects []Project
	project  Project
	refs     []Ref
	selected *Ref
	remotes  []string
	intent   string
	name     string
	program  Program
	programs []Program
	prompt   string
}

func runRexPanel(options rexPanelOptions) error {
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) {
		return errors.New("Open the Worktree Launcher panel from a running Rex session.")
	}
	if err := options.setup(); err != nil {
		return err
	}
	saved, err := panelTTY("-g")
	if err != nil {
		return fmt.Errorf("Read terminal settings: %w", err)
	}
	if _, err = panelTTY("raw", "-echo", "min", "0", "time", "1"); err != nil {
		return fmt.Errorf("Start interactive panel: %w", err)
	}
	fmt.Fprint(os.Stdout, "\x1b[?1049h\x1b[?25l\x1b[?1000h\x1b[?1006h\x1b[?2004h")
	defer func() {
		fmt.Fprint(os.Stdout, "\x1b[?2004l\x1b[?1006l\x1b[?1000l\x1b[?25h\x1b[?1049l")
		_, _ = panelTTY(saved)
	}()

	p := &rexPanel{options: options, focus: "project", updates: make(chan func(), 4), programs: programs(nil)}
	p.program = p.programs[0]
	p.width, p.height = panelSize()
	p.discover()
	p.draw()
	resize := make(chan os.Signal, 1)
	exit := make(chan os.Signal, 1)
	signal.Notify(resize, syscall.SIGWINCH)
	signal.Notify(exit, syscall.SIGHUP, syscall.SIGTERM)
	defer signal.Stop(resize)
	defer signal.Stop(exit)
	var input panelInput
	buffer := make([]byte, 4096)
	for !p.closed {
		n, err := os.Stdin.Read(buffer)
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		changed := false
		select {
		case <-exit:
			return nil
		case <-resize:
			p.width, p.height = panelSize()
			changed = true
		default:
		}
		select {
		case update := <-p.updates:
			update()
			changed = true
		default:
		}
		for _, key := range input.read(buffer[:n], n == 0) {
			p.handle(key)
			changed = true
		}
		if changed && !p.closed {
			p.draw()
		}
	}
	return nil
}

func (p *rexPanel) discover() {
	if root := p.options.ProjectRoot; root != "" {
		p.scanning = true
		go func() {
			projects, err := discover(root)
			p.updates <- func() {
				p.projects, p.scanning = projects, false
				if err != nil && p.project.ID == "" && p.status == "" {
					p.status = "Project discovery failed. Enter a checkout path. " + err.Error()
				}
			}
		}()
	}
	if current := p.options.Current; current != "" {
		go func() {
			project, err := rexProject(current, p.options.ProjectRoot)
			if err == nil {
				ref, _ := git(current, "symbolic-ref", "--quiet", "HEAD")
				p.updates <- func() {
					if p.project.ID == "" && !p.busy {
						p.useProject(project, ref)
					}
				}
			}
		}()
	}
}

func (p *rexPanel) job(status string, work func() func()) {
	p.status, p.busy = status, true
	go func() {
		update := work()
		p.updates <- func() {
			p.status, p.busy = "", false
			update()
		}
	}()
}

func (p *rexPanel) useProject(project Project, currentRef string) {
	p.project, p.refs, p.selected, p.remotes, p.intent = project, nil, nil, nil, ""
	p.job("Loading branches…", func() func() {
		refs, err := choices(project)
		names, _ := git(project.Path, "remote")
		return func() {
			if err != nil {
				p.status = err.Error()
				return
			}
			p.refs, p.remotes = refs, strings.Fields(names)
			for i := range refs {
				if refs[i].Ref == currentRef {
					p.selected = &refs[i]
					break
				}
			}
		}
	})
}

func (p *rexPanel) usePath(path string) {
	p.job("Reading checkout…", func() func() {
		project, err := rexProject(path, p.options.ProjectRoot)
		ref, _ := git(path, "symbolic-ref", "--quiet", "HEAD")
		return func() {
			if err != nil {
				p.status = err.Error()
			} else {
				p.useProject(project, ref)
			}
		}
	})
}

func (p *rexPanel) fetch(remote string) {
	project := p.project
	p.job("Fetching "+remote+"…", func() func() {
		refs, err := fetchRefs(project, remote, rexGitTimeout)
		return func() {
			if err != nil {
				p.status = err.Error()
				return
			}
			p.refs = refs
			if p.selected != nil {
				previous := p.selected.Ref
				p.selected = nil
				for i := range refs {
					if refs[i].Ref == previous {
						p.selected = &refs[i]
						break
					}
				}
			}
			p.status = "Fetched " + remote
		}
	})
}

func (p *rexPanel) choices() []panelChoice {
	var out []panelChoice
	add := func(label, search string, selectItem func()) {
		if strings.Contains(strings.ToLower(search), strings.ToLower(p.filter)) {
			out = append(out, panelChoice{label, selectItem})
		}
	}
	switch p.chooser {
	case "project":
		if filepath.IsAbs(p.filter) {
			path := p.filter
			out = append(out, panelChoice{"Use checkout at " + path, func() { p.usePath(path) }})
		}
		if p.project.ID != "" {
			project := p.project
			add(project.Label+"  (selected)", project.Label+" "+project.Path, func() {})
		}
		for _, project := range p.projects {
			if project.ID != p.project.ID {
				add(project.Label, project.Label+" "+project.Path, func() {
					p.useProject(project, "")
					p.focus = "branch"
				})
			}
		}
	case "branch":
		for i := range p.refs {
			ref := &p.refs[i]
			add(ref.Label, ref.Ref+" "+ref.Label, func() {
				p.selected, p.intent, p.focus = ref, "", "existing"
			})
		}
	case "program":
		for _, program := range p.programs {
			if program.Installed {
				add(program.Name, program.Name, func() {
					p.program = program
					if program.Key != "shell" {
						p.focus = "prompt"
					}
				})
			}
		}
	case "fetch":
		for _, remote := range p.remotes {
			add(remote, remote, func() { p.fetch(remote) })
		}
	}
	return out
}

func (p *rexPanel) destination() (string, error) {
	return panelDestination(p.project, p.selected, p.intent, p.name, p.options.WorktreeRoot)
}

func panelDestination(project Project, selected *Ref, intent, name, root string) (string, error) {
	if selected == nil || intent == "" {
		return "", errors.New("Choose a project, branch, and action.")
	}
	if intent == "existing" {
		if selected.Reason != "" {
			return "", errors.New(selected.Reason)
		}
		if selected.Checkout != nil {
			return *selected.Checkout, nil
		}
		name = selected.Name
	}
	if name == "" {
		return "", errors.New("Enter a new branch name.")
	}
	return worktreeDestination(project, name, rexWorktreeRoot(root))
}

func (p *rexPanel) submit() {
	if p.opened {
		p.closed = true
		return
	}
	path, err := p.destination()
	if err != nil {
		p.status = err.Error()
		return
	}
	options := p.options
	in := input{Project: p.project, Action: p.intent, Name: p.name, Ref: p.selected.Ref, Launch: Launch{Key: p.program.Key}}
	if in.Launch.Key != "shell" {
		in.Launch.Prompt = p.prompt
	}
	p.job("Opening "+path+"…", func() func() {
		opened, err := options.submit(in, path)
		return func() {
			if err != nil {
				p.status = err.Error()
				return
			}
			p.opened, p.closed = true, opened.Focused
			p.focus = "launch"
			p.status = "Opened " + opened.Name + ". Select its session or new tab in the Rex sidebar."
		}
	})
}

type rexPanelOpenResult struct {
	Name    string `json:"name"`
	Focused bool   `json:"focused"`
}

func (options rexPanelOptions) submit(in input, destination string) (rexPanelOpenResult, error) {
	in.Config = options.launcherConfig
	plan, err := rexPlan(in)
	if err != nil {
		return rexPanelOpenResult{}, err
	}
	if plan.Path != destination {
		return rexPanelOpenResult{}, errors.New("The destination changed. Review it before opening.")
	}
	focused, err := options.openWorktree(plan, in.Launch)
	return rexPanelOpenResult{Name: plan.Name, Focused: focused}, err
}

func (options rexPanelOptions) openWorktree(plan Request, launch Launch) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	run := func(stdin []byte, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, options.Rex, append([]string{"--autostart=false"}, args...)...)
		cmd.Stdin = bytes.NewReader(stdin)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil && stderr.Len() > 0 {
			err = errors.New(strings.TrimSpace(stderr.String()))
		}
		return out, err
	}
	out, err := run(nil, "whoami", "--json")
	if err != nil {
		return false, err
	}
	var server struct {
		Endpoint   string `json:"endpoint"`
		InstanceID string `json:"instance_id"`
	}
	if err := json.Unmarshal(out, &server); err != nil || server.InstanceID != options.InstanceID || !strings.HasPrefix(server.Endpoint, "unix:///") {
		return false, errors.New("The Rex server changed or is unavailable. Reopen the panel.")
	}
	action := "worktrees_open"
	if plan.Action == "new" {
		action = "worktrees_create"
	}
	args, err := json.Marshal(map[string]any{"prepared": plan, "execute": launch.Key, "prompt": launch.Prompt})
	if err != nil {
		return false, err
	}
	out, err = run(args, "--server", server.Endpoint, "do", action, "-s", options.SessionID, "--args", "-", "--json")
	if err != nil {
		return false, err
	}
	var opened struct {
		Session string `json:"session_id"`
		Window  string `json:"window_id"`
	}
	if err := json.Unmarshal(out, &opened); err != nil || opened.Session == "" || opened.Window == "" {
		return false, fmt.Errorf("Checkout available at %s. Rex opening could not be confirmed.", plan.Path)
	}
	if options.ClientID == "" {
		return false, nil
	}
	_, err = run(nil, "--server", server.Endpoint, "-C", options.ClientID, "do", "session.select",
		"session_id="+opened.Session, "window_id="+opened.Window, "--json")
	return err == nil, nil
}

func (p *rexPanel) activate(field string) {
	switch field {
	case "project", "branch", "program", "fetch":
		p.chooser, p.filter, p.index = field, "", 0
	case "existing", "new":
		if p.selected == nil {
			p.status = "Choose a branch or starting point first."
			p.focus = "branch"
			return
		}
		p.intent = field
		p.status = ""
		if field == "new" {
			p.focus = "name"
		} else {
			p.focus = "program"
		}
	case "launch":
		p.submit()
	case "cancel":
		p.closed = true
	}
}

func (p *rexPanel) fields() []string {
	fields := []string{"project", "branch", "existing", "new"}
	if p.intent == "new" {
		fields = append(fields, "name")
	}
	fields = append(fields, "program")
	if p.program.Key != "shell" {
		fields = append(fields, "prompt")
	}
	if len(p.remotes) > 0 {
		fields = append(fields, "fetch")
	}
	return append(fields, "launch", "cancel")
}

func (p *rexPanel) handle(key panelKey) {
	if p.busy {
		return
	}
	if p.opened {
		if key.kind == "enter" || key.kind == "escape" || key.kind == "quit" ||
			(key.kind == "click" && key.row > 0 && key.row <= len(p.visible) && p.visible[key.row-1].field == "launch") {
			p.closed = true
		}
		return
	}
	if key.kind == "paste-large" {
		p.status = "Paste exceeds 8 KiB."
		return
	}
	if key.kind == "quit" || (key.kind == "escape" && p.chooser == "") {
		p.closed = true
		return
	}
	if key.kind == "click" {
		if key.row > 0 && key.row <= len(p.visible) && p.visible[key.row-1].click != nil {
			p.visible[key.row-1].click()
		}
		return
	}
	if p.chooser != "" {
		switch key.kind {
		case "escape", "tab", "backtab":
			p.chooser = ""
		case "up", "down":
			n := len(p.choices())
			if n > 0 {
				step := 1
				if key.kind == "up" {
					step = -1
				}
				p.index = (p.index + n + step) % n
			}
			return
		case "enter":
			choices := p.choices()
			if p.index < len(choices) {
				p.chooser = ""
				choices[p.index].selectItem()
			}
			return
		default:
			p.filter = editPanelText(p.filter, key)
			p.index = 0
			return
		}
		if key.kind == "escape" {
			return
		}
	}
	switch key.kind {
	case "tab", "backtab", "up", "down":
		fields := p.fields()
		from := 0
		for i, field := range fields {
			if field == p.focus {
				from = i
				break
			}
		}
		step := 1
		if key.kind == "up" || key.kind == "backtab" {
			step = -1
		}
		p.focus = fields[(from+len(fields)+step)%len(fields)]
	case "enter":
		if p.focus == "name" {
			p.focus = "program"
		} else if p.focus == "prompt" {
			p.focus = "launch"
		} else {
			p.activate(p.focus)
		}
	default:
		if p.focus == "name" {
			p.name = editPanelText(p.name, key)
		} else if p.focus == "prompt" {
			p.prompt = editPanelText(p.prompt, key)
		} else if key.kind == "text" && (p.focus == "project" || p.focus == "branch") {
			p.activate(p.focus)
			p.filter = editPanelText("", key)
		}
	}
}

func editPanelText(text string, key panelKey) string {
	switch key.kind {
	case "text":
		if len(text)+len(key.text) <= 8192 {
			return text + panelText(key.text)
		}
	case "backspace":
		runes := []rune(text)
		if len(runes) > 0 {
			return string(runes[:len(runes)-1])
		}
	case "clear":
		return ""
	}
	return text
}

func (p *rexPanel) draw() {
	rows := []panelRow{{label: "  WORKTREE LAUNCHER"}, {}}
	text := func(label string) { rows = append(rows, panelRow{label: label}) }
	if p.chooser != "" {
		text("  Search   " + p.filter + "▏")
		if p.chooser == "project" && p.scanning {
			text("  Discovering projects…")
		}
		choices := p.choices()
		p.index = min(p.index, max(0, len(choices)-1))
		if len(choices) == 0 {
			text("  No matches. For a project, enter an absolute checkout path.")
		}
		room := max(1, p.height-6)
		start := max(0, p.index-room+1)
		for i := start; i < min(len(choices), start+room); i++ {
			choice := choices[i]
			rows = append(rows, panelRow{label: "  " + choice.label, active: i == p.index, click: func() {
				p.chooser = ""
				choice.selectItem()
			}})
		}
		p.paint(rows, "↑↓ Move   Enter Select   Esc Back")
		return
	}
	add := func(id, label string) {
		rows = append(rows, panelRow{label: "  " + label, field: id, active: p.focus == id, click: func() {
			p.focus = id
			p.activate(id)
		}})
	}
	value := func(s, placeholder string) string {
		if s == "" {
			return placeholder
		}
		return s
	}
	project := p.project.Label
	if p.scanning && project == "" {
		project = "Discovering projects…"
	}
	add("project", "Project       "+value(project, "Choose a project or enter a path…"))
	branch := ""
	if p.selected != nil {
		branch = p.selected.Label
	}
	add("branch", "Branch        "+value(branch, "Choose a branch or starting point…"))
	mark := func(intent string) string {
		if p.intent == intent {
			return "● "
		}
		return "○ "
	}
	add("existing", mark("existing")+"Use existing branch")
	add("new", mark("new")+"Create new branch")
	if p.intent == "new" {
		add("name", "Branch name   "+value(p.name, "feature/…"))
	}
	add("program", "Open with     "+p.program.Name)
	if p.program.Key != "shell" {
		add("prompt", "Prompt        "+value(p.prompt, "Optional"))
	}
	if len(p.remotes) > 0 {
		add("fetch", "Fetch remote branches…")
	}
	path, err := p.destination()
	text("")
	detail := func(label string) {
		runes := []rune(panelText(label))
		limit := max(1, p.width-5)
		for len(runes) > 0 {
			n := min(limit, len(runes))
			if n < len(runes) {
				for i := n - 1; i > n/2; i-- {
					if runes[i] == '/' || runes[i] == ' ' {
						n = i + 1
						break
					}
				}
			}
			text("  " + strings.TrimRight(string(runes[:n]), " "))
			runes = runes[n:]
		}
	}
	if err != nil {
		detail(err.Error())
	} else {
		text("  Destination")
		detail(path)
	}
	detail(p.status)
	if p.opened {
		add("launch", "[ Close ]")
	} else {
		label := "Create and open"
		if p.intent == "existing" {
			label = "Open worktree"
		}
		add("launch", "[ "+label+" ]")
		add("cancel", "Cancel")
	}
	p.paint(rows, "Tab / Shift+Tab Move    Enter Select    Esc Close")
}

func (p *rexPanel) paint(rows []panelRow, help string) {
	available := p.height - 1
	start := 0
	for i, row := range rows {
		if row.active && row.field == p.focus {
			start = max(0, i-available+2)
			break
		}
	}
	p.visible = rows[start:min(start+available, len(rows))]
	var screen strings.Builder
	screen.WriteString("\x1b[H\x1b[2J")
	printRow := func(row int, label string, active bool) {
		fmt.Fprintf(&screen, "\x1b[%d;1H", row)
		if active {
			screen.WriteString("\x1b[7m")
		}
		text := []rune(panelText(label))
		screen.WriteString(string(text[:min(len(text), p.width-1)]))
		screen.WriteString("\x1b[0m")
	}
	for i, row := range p.visible {
		printRow(i+1, row.label, row.active)
	}
	printRow(p.height, "  "+help, false)
	fmt.Fprint(os.Stdout, screen.String())
}
