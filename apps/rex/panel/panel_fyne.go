//go:build rex_gui

package main

import (
	"encoding/hex"
	"errors"
	"image/color"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"worktree-launcher/apps/rex"
	"worktree-launcher/packages/worktree"
)

const (
	useExistingBranch = "Open existing"
	createBranch      = "Create branch"
)

func runRexPanel(options rex.PanelOptions) error {
	if err := options.Setup(); err != nil {
		return err
	}
	a := app.NewWithID("com.jeremyhiggs.rex-worktree-launcher")
	if picked := newRexTheme(options.Palette); picked != nil {
		a.Settings().SetTheme(picked)
	}
	window := a.NewWindow("Worktree Launcher")
	window.SetPadded(false)
	window.SetFixedSize(true)
	form := newFyneLauncher(window, options)
	window.SetContent(form.content())
	window.Resize(fyne.NewSize(510, 365))
	window.CenterOnScreen()
	window.SetCloseIntercept(func() {
		if !form.busy {
			window.Close()
		}
	})
	window.Canvas().SetOnTypedKey(func(key *fyne.KeyEvent) {
		if key.Name == fyne.KeyEscape && !form.busy {
			window.Close()
		}
	})
	window.Show()
	window.RequestFocus()
	window.Canvas().Focus(form.projects)
	form.discover()
	a.Run()
	return nil
}

type rexTheme struct {
	fyne.Theme
	colors map[fyne.ThemeVariant]panelColors
}

type panelColors struct {
	background, foreground, accent color.NRGBA
}

func hexColor(value string) (color.NRGBA, bool) {
	raw, err := hex.DecodeString(strings.TrimPrefix(value, "#"))
	if err != nil || len(raw) != 3 {
		return color.NRGBA{}, false
	}
	return color.NRGBA{R: raw[0], G: raw[1], B: raw[2], A: 255}, true
}

func newRexTheme(palette map[string]string) *rexTheme {
	dark, okDark := hexColor(palette["dark"])
	light, okLight := hexColor(palette["light"])
	accent, okAccent := hexColor(palette["accent"])
	if !okDark || !okLight || !okAccent {
		return nil
	}
	bright, ok := hexColor(palette["bright"])
	if !ok {
		bright = light
	}
	colors := map[fyne.ThemeVariant]panelColors{
		theme.VariantDark: {
			background: mixColor(color.NRGBA{R: 20, G: 22, B: 26, A: 255}, dark, 24),
			foreground: mixColor(color.NRGBA{R: 248, G: 249, B: 251, A: 255}, light, 12),
			accent:     accent,
		},
		theme.VariantLight: {
			background: mixColor(color.NRGBA{R: 246, G: 247, B: 249, A: 255}, bright, 12),
			foreground: mixColor(color.NRGBA{R: 20, G: 22, B: 26, A: 255}, dark, 22),
			accent:     accent,
		},
	}
	return &rexTheme{Theme: theme.DefaultTheme(), colors: colors}
}

func (t *rexTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	swatches, ok := t.colors[variant]
	if !ok {
		return t.Theme.Color(name, variant)
	}
	bg, fg, accent := swatches.background, swatches.foreground, swatches.accent
	input := mixColor(bg, fg, 6)
	if variant == theme.VariantLight {
		input = mixColor(bg, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, 55)
	}
	switch name {
	case theme.ColorNameBackground:
		return bg
	case theme.ColorNameMenuBackground, theme.ColorNameOverlayBackground, theme.ColorNameInputBackground:
		return input
	case theme.ColorNameForeground:
		return fg
	case theme.ColorNamePrimary:
		return accent
	case theme.ColorNameFocus, theme.ColorNameHyperlink:
		return accessibleAccent(accent, bg, fg)
	case theme.ColorNameSelection:
		return mixColor(input, accent, 36)
	case theme.ColorNameForegroundOnPrimary:
		if luminance(accent) > 0.179 {
			return color.NRGBA{A: 255}
		}
		return color.White
	case theme.ColorNameButton:
		return mixColor(bg, fg, 8)
	case theme.ColorNameDisabledButton:
		return mixColor(bg, fg, 6)
	case theme.ColorNameDisabled, theme.ColorNamePlaceHolder:
		return mixColor(bg, fg, 57)
	case theme.ColorNameInputBorder:
		return mixColor(input, fg, 22)
	case theme.ColorNameSeparator:
		return mixColor(bg, fg, 14)
	case theme.ColorNameHover:
		return color.NRGBA{R: fg.R, G: fg.G, B: fg.B, A: 16}
	case theme.ColorNamePressed:
		return color.NRGBA{R: fg.R, G: fg.G, B: fg.B, A: 28}
	}
	return t.Theme.Color(name, variant)
}

func mixColor(from, to color.NRGBA, percent int) color.NRGBA {
	channel := func(from, to uint8) uint8 {
		return uint8(((100-percent)*int(from) + percent*int(to)) / 100)
	}
	return color.NRGBA{R: channel(from.R, to.R), G: channel(from.G, to.G), B: channel(from.B, to.B), A: 255}
}

func luminance(c color.NRGBA) float64 {
	channel := func(component uint8) float64 {
		value := float64(component) / 255
		if value <= 0.04045 {
			return value / 12.92
		}
		return math.Pow((value+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

func accessibleAccent(accent, background, foreground color.NRGBA) color.NRGBA {
	base := luminance(background) + 0.05
	for mix := 0; mix < 100; mix += 10 {
		candidate := mixColor(accent, foreground, mix)
		value := luminance(candidate) + 0.05
		if max(base/value, value/base) >= 3 {
			return candidate
		}
	}
	return foreground
}

type fyneLauncher struct {
	window  fyne.Window
	options rex.PanelOptions

	name, prompt          *widget.Entry
	projects, branches    *widget.SelectEntry
	intent                *widget.RadioGroup
	remotes, agents       *widget.Select
	fetch, submit, cancel *widget.Button
	refreshProjects       *widget.Button
	status, hint          *widget.Label
	destination           *widget.Label
	fields, footer        *fyne.Container
	branchNameLabel       *widget.Label
	promptLabel           *widget.Label
	remoteLabel           *widget.Label
	remoteControls        *fyne.Container
	location              *fyne.Container

	project      worktree.Project
	refs         []worktree.Ref
	selected     *worktree.Ref
	projectItems map[string]worktree.Project
	agentItems   map[string]string
	updating     bool
	discovering  bool
	busy         bool
	opened       bool
}

func newFyneLauncher(window fyne.Window, opts rex.PanelOptions) *fyneLauncher {
	f := &fyneLauncher{
		options: opts, window: window, projectItems: map[string]worktree.Project{}, agentItems: map[string]string{},
		projects: widget.NewSelectEntry(nil), branches: widget.NewSelectEntry(nil),
		name: widget.NewEntry(), prompt: widget.NewMultiLineEntry(),
		status: widget.NewLabel(""), hint: widget.NewLabel(""), destination: widget.NewLabel(""),
	}
	f.projects.SetPlaceHolder("Search or enter a checkout path")
	f.branches.SetPlaceHolder("Search branches or enter a ref")
	f.name.SetPlaceHolder("feature/my-change")
	f.prompt.SetPlaceHolder("Optional instructions")
	f.prompt.SetMinRowsVisible(3)
	f.projects.OnChanged = func(text string) {
		if !f.updating && !f.busy {
			if project, found := f.projectItems[text]; found {
				f.loadProject(project, "")
			} else if f.project.ID != "" && text != f.project.Label {
				f.project, f.selected, f.refs = worktree.Project{}, nil, nil
				f.updating = true
				f.branches.SetText("")
				f.branches.SetOptions(nil)
				f.updating = false
				f.intent.SetSelected("")
				f.remotes.SetOptions(nil)
				f.remotes.ClearSelected()
				f.refresh()
			}
			if text != f.project.Label {
				f.filterProjects(text)
			}
		}
	}
	f.projects.OnSubmitted = func(text string) {
		if f.busy {
			return
		}
		if project, found := f.projectItems[text]; found {
			f.loadProject(project, "")
			return
		}
		if !filepath.IsAbs(text) {
			f.setStatus("Choose a project from the list or enter an absolute checkout path.")
			return
		}
		f.run("Reading checkout…", func() (func(), error) {
			project, err := rex.Project(text, opts.ProjectRoot)
			return func() { f.loadProject(project, "") }, err
		})
	}
	f.branches.OnChanged = func(text string) {
		if f.updating || f.busy {
			return
		}
		f.selected = nil
		for i := range f.refs {
			if f.refs[i].Label == text {
				f.selected = &f.refs[i]
				break
			}
		}
		f.intent.SetSelected("")
		labels := make([]string, 0, len(f.refs))
		query := strings.ToLower(text)
		for _, ref := range f.refs {
			if f.selected != nil || strings.Contains(strings.ToLower(ref.Ref+" "+ref.Label), query) {
				labels = append(labels, ref.Label)
			}
		}
		f.branches.SetOptions(labels)
		f.refresh()
	}
	f.branches.OnSubmitted = func(text string) {
		if len(f.refs) == 0 || f.busy {
			return
		}
		ref, err := worktree.SelectRef(f.refs, text)
		if err != nil {
			if f.selected == nil {
				f.setStatus(err.Error())
			}
			return
		}
		f.branches.SetText(ref.Label)
	}
	f.intent = widget.NewRadioGroup([]string{useExistingBranch, createBranch}, func(string) { f.refresh() })
	f.intent.Horizontal = true
	f.remotes = widget.NewSelect(nil, func(string) { f.refresh() })
	var names []string
	for _, program := range worktree.Programs(nil) {
		if program.Installed {
			f.agentItems[program.Name] = program.Key
			names = append(names, program.Name)
		}
	}
	f.agents = widget.NewSelect(names, func(string) { f.refresh() })
	f.fetch = widget.NewButton("Fetch branches", f.fetchRefs)
	f.refreshProjects = widget.NewButton("Refresh", func() { f.discoverProjects(true) })
	f.submit = widget.NewButton("Open worktree", f.open)
	f.submit.Importance = widget.HighImportance
	f.cancel = widget.NewButton("Cancel", window.Close)
	f.name.OnChanged = func(string) { f.refresh() }
	f.agents.SetSelected("Shell")
	f.status.Wrapping, f.hint.Wrapping = fyne.TextWrapWord, fyne.TextWrapWord
	f.hint.SizeName = theme.SizeNameCaptionText
	f.hint.Importance = widget.LowImportance
	f.destination.Wrapping = fyne.TextWrapBreak
	f.destination.TextStyle = fyne.TextStyle{Monospace: true}
	f.destination.SizeName = theme.SizeNameCaptionText
	f.destination.Selectable = true
	return f
}

func (f *fyneLauncher) content() fyne.CanvasObject {
	label := func(text string) *widget.Label {
		return widget.NewLabelWithStyle(text, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	}
	f.branchNameLabel, f.promptLabel, f.remoteLabel = label("New branch"), label("Prompt"), label("Git remote")
	f.remoteControls = container.NewBorder(nil, nil, nil, f.fetch, f.remotes)
	var projectControls fyne.CanvasObject = f.projects
	if f.options.ProjectRoot != "" {
		projectControls = container.NewBorder(nil, nil, nil, f.refreshProjects, f.projects)
	}
	f.fields = container.New(layout.NewFormLayout(),
		label("Project"), projectControls,
		label("Branch"), f.branches,
		f.remoteLabel, f.remoteControls,
		label("Action"), f.intent,
		f.branchNameLabel, f.name,
		label("Open with"), f.agents,
		f.promptLabel, f.prompt,
	)
	locationLabel := label("Worktree location")
	locationLabel.SizeName = theme.SizeNameCaptionText
	f.location = container.NewVBox(locationLabel, f.destination)
	buttons := container.NewHBox(layout.NewSpacer(), f.cancel, f.submit)
	f.footer = container.NewVBox(widget.NewSeparator(), f.location, f.hint, f.status, buttons)
	f.refresh()
	content := container.NewBorder(nil, f.footer, nil, nil, container.NewVScroll(f.fields))
	return container.New(layout.NewCustomPaddedLayout(18, 18, 20, 20), content)
}

func (f *fyneLauncher) refresh() {
	setEnabled := func(control fyne.Disableable, enabled bool) {
		if enabled {
			control.Enable()
		} else {
			control.Disable()
		}
	}
	intent := f.action()
	destination, err := panelDestination(f.project, f.selected, intent, f.name.Text, f.options.WorktreeRoot)
	actionLabel := "Open worktree"
	if intent == "new" {
		actionLabel = "Create and open"
	}
	f.submit.SetText(actionLabel)
	if f.fields != nil {
		show := func(visible bool, objects ...fyne.CanvasObject) {
			for _, object := range objects {
				if visible {
					object.Show()
				} else {
					object.Hide()
				}
			}
		}
		show(intent == "new", f.branchNameLabel, f.name)
		show(len(f.remotes.Options) > 0, f.remoteLabel, f.remoteControls)
		show(f.agentItems[f.agents.Selected] != "shell", f.promptLabel, f.prompt)
		show(err == nil, f.location)
		show(err != nil && f.status.Text == "", f.hint)
		show(f.status.Text != "", f.status)
		if err != nil {
			hint := err.Error()
			switch {
			case f.project.ID == "":
				hint = "Choose a project to get started."
			case f.selected == nil:
				hint = "Choose a branch or starting point."
			case intent == "":
				hint = "Choose whether to open the branch or create a new one."
			}
			f.hint.SetText(hint)
		}
		f.destination.SetText(destination)
		f.fields.Refresh()
		f.footer.Refresh()
	}
	if f.opened {
		for _, control := range []fyne.Disableable{f.projects, f.branches, f.intent, f.name, f.remotes, f.fetch, f.agents, f.prompt, f.submit, f.refreshProjects} {
			control.Disable()
		}
		f.cancel.SetText("Close")
		f.cancel.Enable()
		return
	}
	setEnabled(f.projects, !f.busy)
	setEnabled(f.refreshProjects, !f.busy && !f.discovering && f.options.ProjectRoot != "")
	setEnabled(f.branches, !f.busy && len(f.refs) > 0)
	setEnabled(f.intent, !f.busy && f.selected != nil)
	setEnabled(f.name, !f.busy && intent == "new")
	setEnabled(f.remotes, !f.busy && len(f.remotes.Options) > 0)
	setEnabled(f.fetch, !f.busy && f.remotes.Selected != "")
	setEnabled(f.agents, !f.busy)
	setEnabled(f.prompt, !f.busy && f.agentItems[f.agents.Selected] != "shell")
	setEnabled(f.submit, !f.busy && err == nil)
	setEnabled(f.cancel, !f.busy)
}

func (f *fyneLauncher) setStatus(status string) {
	f.status.SetText(status)
	f.refresh()
}

func (f *fyneLauncher) action() string {
	switch f.intent.Selected {
	case useExistingBranch:
		return "existing"
	case createBranch:
		return "new"
	}
	return ""
}

func (f *fyneLauncher) run(status string, work func() (func(), error)) {
	f.busy = true
	f.setStatus(status)
	go func() {
		done, err := work()
		fyne.Do(func() {
			f.busy = false
			f.status.SetText("")
			if err != nil {
				f.status.SetText(err.Error())
			} else {
				done()
			}
			f.refresh()
		})
	}()
}

func (f *fyneLauncher) discover() {
	if current := f.options.Current; current != "" {
		go func() {
			project, err := rex.Project(current, f.options.ProjectRoot)
			if err != nil {
				return
			}
			ref, _ := worktree.Git(current, "symbolic-ref", "--quiet", "HEAD")
			fyne.Do(func() {
				if f.project.ID == "" && f.projects.Text == "" && !f.busy {
					f.loadProject(project, ref)
				}
			})
		}()
	}
	f.discoverProjects(false)
}

func (f *fyneLauncher) discoverProjects(refresh bool) {
	root := f.options.ProjectRoot
	if root == "" || f.discovering {
		return
	}
	f.discovering = true
	f.setStatus("Discovering projects…")
	go func() {
		projects, err := worktree.CachedDiscover(root, refresh)
		fyne.Do(func() {
			f.discovering = false
			if err != nil {
				if !f.busy {
					f.setStatus(err.Error())
				} else {
					f.refresh()
				}
				return
			}
			clear(f.projectItems)
			for _, project := range projects {
				f.projectItems[project.Label] = project
			}
			f.filterProjects(f.projects.Text)
			if f.status.Text == "Discovering projects…" {
				f.setStatus("")
			} else {
				f.refresh()
			}
		})
	}()
}

func (f *fyneLauncher) filterProjects(text string) {
	query := strings.ToLower(text)
	labels := make([]string, 0, len(f.projectItems))
	for label, project := range f.projectItems {
		if text == f.project.Label || strings.Contains(strings.ToLower(label+" "+project.Path), query) {
			labels = append(labels, label)
		}
	}
	slices.Sort(labels)
	f.projects.SetOptions(labels)
}

func (f *fyneLauncher) loadProject(project worktree.Project, currentRef string) {
	if project.ID == f.project.ID && f.refs != nil {
		return
	}
	f.project, f.selected, f.refs = project, nil, nil
	f.updating = true
	f.projects.SetText(project.Label)
	f.filterProjects(project.Label)
	f.branches.SetText("")
	f.updating = false
	f.intent.SetSelected("")
	f.remotes.SetOptions(nil)
	f.remotes.ClearSelected()
	f.run("Loading branches…", func() (func(), error) {
		refs, err := worktree.Choices(project)
		remotes, _ := worktree.Git(project.Path, "remote")
		return func() {
			f.setRefs(refs, currentRef)
			names := strings.Fields(remotes)
			f.remotes.SetOptions(names)
			if slices.Contains(names, "origin") {
				f.remotes.SetSelected("origin")
			} else if len(names) > 0 {
				f.remotes.SetSelectedIndex(0)
			}
		}, err
	})
}

func (f *fyneLauncher) setRefs(refs []worktree.Ref, current string) {
	f.refs, f.selected = refs, nil
	labels := make([]string, 0, len(refs))
	f.updating = true
	defer func() { f.updating = false }()
	f.branches.SetText("")
	for i := range refs {
		ref := &refs[i]
		labels = append(labels, ref.Label)
		if ref.Ref == current {
			f.selected = ref
			f.branches.SetText(ref.Label)
		}
	}
	f.branches.SetOptions(labels)
}

func (f *fyneLauncher) fetchRefs() {
	project, remote := f.project, f.remotes.Selected
	selected := ""
	if f.selected != nil {
		selected = f.selected.Ref
	}
	f.run("Fetching "+remote+"…", func() (func(), error) {
		refs, err := worktree.Fetch(project, remote, rex.GitTimeout)
		return func() {
			f.setRefs(refs, selected)
			f.status.SetText("Fetched " + remote + ".")
		}, err
	})
}

func panelDestination(project worktree.Project, selected *worktree.Ref, intent, name, root string) (string, error) {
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
	return worktree.Destination(project, name, rex.WorktreeRoot(root))
}

func (f *fyneLauncher) open() {
	kind := f.action()
	destination, err := panelDestination(f.project, f.selected, kind, f.name.Text, f.options.WorktreeRoot)
	if err != nil {
		f.setStatus(err.Error())
		return
	}
	in := worktree.Input{Project: f.project, Action: kind, Name: f.name.Text, Ref: f.selected.Ref, Launch: worktree.Launch{Key: f.agentItems[f.agents.Selected]}}
	if in.Launch.Key != "shell" {
		in.Launch.Prompt = f.prompt.Text
	}
	options := f.options
	f.run("Opening worktree…", func() (func(), error) {
		opened, err := options.Submit(in, destination)
		return func() {
			if opened.Focused {
				f.window.Close()
				return
			}
			f.opened = true
			f.status.SetText("Opened " + opened.Name + ". Select the new tab or session in the Rex sidebar.")
		}, err
	})
}
