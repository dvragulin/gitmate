package tui

import (
	"context"
	"slices"
	"strings"
	"time"

	"gitmate/internal/app"
	"gitmate/internal/config"
	"gitmate/internal/domain"
	"gitmate/internal/workspace"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	focusWorkspace = iota
	focusPath
	focusPreview
	focusSubmit
)

// Remember only inputs for a cancelled operation. Filesystem results and
// confirmation focus must never carry over to a reopened window.
type placementDraft struct {
	keys       []domain.Key
	roots      []config.Workspace
	options    app.Placement
	tab, index int
}

func (m *model) closePlacement() {
	d := m.dialog.placement
	d.stop()
	m.placementDraft = &placementDraft{m.dialog.keys, d.roots, d.options, d.tab, d.index}
	m.dialog = nil
}

type placementDialog struct {
	allAssigned               bool
	options                   app.Placement
	roots                     []config.Workspace
	prefixes                  []string
	canKeep, assigned         bool
	focus, choice, tab, index int
	cancelButton              bool
	edit, newName, note       string
	input                     textinput.Model
	beforeEdit                app.Placement
	beforeChoice              int
	matches                   []string
	match, completion         int
	review                    app.PlacementReview
	tree                      []pathLine
	conflicts, skipped        []pathLine
	ready                     int
	checking, locked          bool
	cancel                    context.CancelFunc
	generation                int
}

type placementMsg struct {
	owner             *placementDialog
	generation        int
	review            app.PlacementReview
	submit, submitted bool
	err               error
}

type directoryMsg struct {
	owner   *placementDialog
	version int
	matches []string
	created string
	roots   []config.Workspace
	err     error
}

func (m model) workspacePath(name string) string {
	for _, r := range m.snapshot.Workspaces {
		if r.Name == name {
			return r.Path
		}
	}
	return ""
}

func (m *model) openPlacement(keys []domain.Key, clone bool) tea.Cmd {
	roots := m.snapshot.Workspaces
	if len(roots) == 0 {
		m.notice = m.tr("Press n in :workspaces to create a workspace")
		return nil
	}
	d := &placementDialog{roots: roots, canKeep: !clone}
	d.options = app.Placement{Clone: clone, KeepAssigned: clone, Space: roots[0].Name}
	for _, w := range roots {
		if w.Default {
			d.options.Space = w.Name
		}
	}
	var editable, assigned []domain.Key
	for _, k := range keys {
		r := m.row(k)
		if app.PlacementSkip(r, clone) != "" {
			continue
		}
		if r.Assignment == nil {
			d.canKeep = false
		} else if clone {
			d.assigned = true
			assigned = append(assigned, k)
			continue
		}
		editable = append(editable, k)
	}
	if !clone && d.canKeep && len(editable) > 0 {
		d.options.Space = m.row(editable[0]).Workspace()
		d.options.KeepRelative = true
	}
	if clone && len(editable) == 0 && d.assigned {
		d.options.Space = m.row(assigned[0]).Workspace()
		d.allAssigned = true
		editable = assigned
	}
	draft := m.placementDraft
	m.placementDraft = nil
	if draft != nil && draft.options.Clone == clone && slices.Equal(draft.keys, keys) && slices.Equal(draft.roots, roots) {
		d.options = draft.options
		d.tab, d.index = draft.tab, draft.index
		if clone && !d.allAssigned && !d.options.KeepAssigned {
			editable = append(editable, assigned...)
		}
	}
	d.prefixes = m.commonRoots(editable)
	switch {
	case d.options.Custom:
		d.choice = d.customIndex()
	case d.options.Prefix != "":
		if i := slices.Index(d.prefixes, d.options.Prefix); i >= 0 {
			d.choice = d.customIndex() + 1 + i
		} else {
			d.choose(0)
		}
	case !d.options.KeepRelative && d.canKeep:
		d.choice = 1
	case !d.canKeep:
		d.options.KeepRelative = false
	}
	if len(roots) == 1 {
		d.focus = focusPath
	}
	m.dialog = &dialog{kind: "placement", placement: d, keys: keys}
	return m.checkPlacement(false)
}

func (d *placementDialog) stop() {
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
}

// Only the newest request can update the dialog. Commands capture immutable
// inputs so neither filesystem latency nor a burst of keystrokes blocks input.
func (m *model) checkPlacement(submit bool) tea.Cmd {
	d := m.dialog.placement
	d.stop()
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	d.generation++
	d.checking, d.locked = true, submit
	d.note = ""
	msg := placementMsg{owner: d, generation: d.generation, submit: submit}
	s, keys, o, shown, core := m.snapshot, m.dialog.keys, d.options, d.review, m.core
	if submit {
		for _, item := range shown.Items {
			if item.Skip == "" && item.Conflict == "" && !m.selected[item.Key] {
				d.stop()
				d.checking, d.locked = false, false
				d.note = m.tr("No longer selected")
				return nil
			}
		}
	}
	return func() tea.Msg {
		defer cancel()
		if submit {
			msg.review, msg.submitted, msg.err = core.SubmitPlacement(ctx, keys, o, shown)
		} else {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(45 * time.Millisecond):
			}
			msg.review, msg.err = app.ReviewPlacement(ctx, s, keys, o)
		}
		if ctx.Err() != nil {
			return nil
		}
		return msg
	}
}

func (m *model) receivePlacement(msg placementMsg) tea.Cmd {
	d := msg.owner
	if m.dialog == nil || m.dialog.placement != d || d.generation != msg.generation {
		return nil
	}
	d.checking, d.locked = false, false
	if msg.submitted {
		var done []domain.Key
		for _, item := range msg.review.Items {
			if item.Skip == "" && item.Conflict == "" {
				done = append(done, item.Key)
			}
		}
		m.dialog = nil
		m.clearSubmitted(done)
		m.notify(m.tr("Changes queued"), false)
		m.refreshVersion++
		return m.read(m.view == "logs")
	}
	if msg.err != nil {
		d.note = msg.err.Error()
		d.ready = 0
		return nil
	}
	if msg.submit {
		d.note = m.tr("Targets changed. Review again.")
		d.focus = focusPreview
	}
	d.setReview(msg.review)
	return nil
}

func (d *placementDialog) rootIndex() int {
	return max(0, slices.IndexFunc(d.roots, func(w config.Workspace) bool { return w.Name == d.options.Space }))
}

func (d *placementDialog) customIndex() int {
	if d.canKeep {
		return 2
	}
	return 1
}

func (d *placementDialog) choose(i int) {
	d.choice = i
	d.options.KeepRelative = d.canKeep && i == 0
	d.options.Custom = i == d.customIndex()
	d.options.Prefix = ""
	if i > d.customIndex() {
		d.options.Prefix = d.prefixes[i-d.customIndex()-1]
	}
	d.index = 0
}

func (m *model) selectPlacement(focus, idx int) tea.Cmd {
	d := m.dialog.placement
	d.focus = focus
	if (focus == focusPath || focus == focusWorkspace) && d.allAssigned {
		d.options.KeepAssigned = false
	}
	switch focus {
	case focusWorkspace:
		d.options.Space = d.roots[idx].Name
	case focusPath:
		d.choose(idx)
	case focusPreview:
		d.index = idx
		return nil
	case focusSubmit:
		d.cancelButton = idx == 1
		return nil
	}
	return m.checkPlacement(false)
}

func (m *model) placementKey(msg tea.KeyMsg) tea.Cmd {
	d := m.dialog.placement
	if d.locked {
		return nil
	}
	if d.edit != "" {
		return m.placementEdit(msg)
	}
	key := msg.String()
	switch key {
	case "esc":
		m.closePlacement()
	case "[", "]":
		d.focus = focusPreview
		d.tab = adjacentTab(d.tab, 3, key)
		d.index = 0
	case "tab", "shift+tab":
		d.focus = adjacentTab(d.focus, 4, key)
		if d.focus == focusWorkspace && len(d.roots) == 1 {
			d.focus = adjacentTab(d.focus, 4, key)
		}
	case "e":
		return m.editPlacement("path")
	case "n":
		return m.editPlacement("name")
	case "r":
		return m.checkPlacement(false)
	case "K":
		if d.assigned {
			return m.toggleAssigned()
		}
		return m.movePlacement(key)
	case "left", "right":
		if d.focus == focusSubmit {
			d.cancelButton = !d.cancelButton
		}
	case "enter", " ":
		switch d.focus {
		case focusSubmit:
			if d.cancelButton {
				m.closePlacement()
				return nil
			}
			if d.checking {
				return nil
			}
			if d.ready == 0 {
				d.focus = focusPreview
				d.tab = 1
				if len(d.conflicts) == 0 {
					d.tab = 2
				}
				d.index = 0
				return nil
			}
			if key == "enter" {
				return m.checkPlacement(true)
			}
		case focusPath:
			if d.options.Custom && (key == " " || d.options.Path == "") {
				return m.editPlacement("path")
			}
			if key == "enter" {
				d.focus = focusSubmit
			}
		case focusWorkspace:
			if key == "enter" {
				d.focus = focusPath
			}
		case focusPreview:
			d.focus = focusSubmit
		}
	default:
		return m.movePlacement(key)
	}
	return nil
}

func (m *model) toggleAssigned() tea.Cmd {
	d := m.dialog.placement
	d.options.KeepAssigned = !d.options.KeepAssigned
	var keys []domain.Key
	for _, key := range m.dialog.keys {
		r := m.row(key)
		if app.PlacementSkip(r, true) == "" && (d.allAssigned || !d.options.KeepAssigned || r.Assignment == nil) {
			keys = append(keys, key)
		}
	}
	d.prefixes = m.commonRoots(keys)
	if d.options.Prefix != "" {
		i := slices.Index(d.prefixes, d.options.Prefix)
		if i < 0 {
			d.choose(0)
		} else {
			d.choose(d.customIndex() + 1 + i)
		}
	}
	return m.checkPlacement(false)
}

func (m *model) movePlacement(key string) tea.Cmd {
	d := m.dialog.placement
	var i, n int
	switch d.focus {
	case focusWorkspace:
		i, n = d.rootIndex(), len(d.roots)
	case focusPath:
		i, n = d.choice, d.customIndex()+1+len(d.prefixes)
	case focusPreview:
		i, n = d.index, len(d.lines())
	default:
		return nil
	}
	if n == 0 {
		return nil
	}
	next := moveOffset(key, i, n, 1)
	if key == "pgup" || key == "pgdown" {
		step := max(1, m.placementLayout().previewH-3)
		if key == "pgup" {
			step = -step
		}
		next = max(0, min(i+step, n-1))
	}
	if next == i {
		return nil
	}
	return m.selectPlacement(d.focus, next)
}

func (m *model) editPlacement(field string) tea.Cmd {
	d := m.dialog.placement
	d.edit, d.note = field, ""
	d.matches = nil
	d.completion++
	d.input = textinput.New()
	d.input.Prompt = ""
	d.input.CharLimit = 1024
	d.input.Width = max(5, m.width-12)
	if field == "path" {
		d.beforeEdit, d.beforeChoice = d.options, d.choice
		if d.allAssigned {
			d.options.KeepAssigned = false
		}
		d.focus = focusPath
		d.choose(d.customIndex())
		d.input.SetValue(d.options.Path)
		d.input.CursorEnd()
		return tea.Batch(d.input.Focus(), m.checkPlacement(false))
	}
	return d.input.Focus()
}

func (m *model) placementEdit(msg tea.KeyMsg) tea.Cmd {
	d := m.dialog.placement
	switch msg.String() {
	case "esc":
		if d.edit == "path" {
			d.options, d.choice = d.beforeEdit, d.beforeChoice
		}
		d.edit = ""
		d.completion++
		return m.checkPlacement(false)
	case "tab", "shift+tab":
		if d.edit != "path" {
			return nil
		}
		if len(d.matches) > 0 {
			d.match = adjacentTab(d.match, len(d.matches), msg.String())
			return m.acceptDirectory()
		}
		d.completion++
		version, root, value := d.completion, d.roots[d.rootIndex()].Path, d.input.Value()
		return func() tea.Msg {
			matches, err := workspace.CompleteDirectory(root, value)
			return directoryMsg{owner: d, version: version, matches: matches, err: err}
		}
	case "enter":
		value := d.input.Value()
		if strings.TrimSpace(value) == "" {
			d.note = m.tr("Enter a value")
			return nil
		}
		switch d.edit {
		case "name":
			d.newName = value
			return m.editPlacement("root")
		case "root":
			d.stop()
			d.generation++
			d.checking = false
			d.locked = true
			core, name := m.core, d.newName
			return func() tea.Msg {
				err := core.CreateWorkspace(name, value)
				return directoryMsg{owner: d, created: name, roots: core.Workspaces(), err: err}
			}
		default:
			d.options.Path = value
			d.edit = ""
			d.completion++
			return m.checkPlacement(false)
		}
	}
	previous := d.input.Value()
	var cmd tea.Cmd
	d.input, cmd = d.input.Update(msg)
	if previous == d.input.Value() {
		return cmd
	}
	d.note = ""
	d.matches = nil
	d.completion++
	if d.edit == "path" {
		d.options.Path = d.input.Value()
		return tea.Batch(cmd, m.checkPlacement(false))
	}
	return cmd
}

func (m *model) acceptDirectory() tea.Cmd {
	d := m.dialog.placement
	d.input.SetValue(d.matches[d.match])
	d.input.CursorEnd()
	d.options.Path = d.input.Value()
	return m.checkPlacement(false)
}

func (m *model) receiveDirectory(msg directoryMsg) tea.Cmd {
	if m.dialog == nil || m.dialog.placement != msg.owner {
		return nil
	}
	d := msg.owner
	if msg.created != "" {
		d.locked = false
		if msg.err != nil {
			d.note = msg.err.Error()
			return nil
		}
		d.roots = msg.roots
		d.edit = ""
		d.options.Space = msg.created
		if d.allAssigned {
			d.options.KeepAssigned = false
		}
		d.focus = focusPath
		m.snapshot.Workspaces = msg.roots
		m.refreshVersion++
		return tea.Batch(m.checkPlacement(false), m.read(m.view == "logs"))
	}
	if msg.version != d.completion {
		return nil
	}
	if msg.err != nil {
		d.note = msg.err.Error()
		return nil
	}
	if len(msg.matches) == 0 {
		d.note = m.tr("No matching directories")
		return nil
	}
	d.matches = msg.matches
	d.match = 0
	return m.acceptDirectory()
}
