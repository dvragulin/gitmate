package tui

import (
	"errors"
	"fmt"
	"strings"

	"gitmate/internal/domain"
	"gitmate/internal/workspace"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// The preview and PlanAssign must interpret the highlighted option identically.
func (d *dialog) keepPath() bool { return d.canKeep && d.cursor == 0 }

func (d *dialog) fixedOptions() int {
	if d.canKeep {
		return 2
	}
	return 1
}

func (m model) workspacePath(name string) string {
	for _, r := range m.snapshot.Workspaces {
		if r.Name == name {
			return r.Path
		}
	}
	return ""
}

func (d *dialog) rootPrefix() string {
	if d.cursor < d.fixedOptions() {
		return ""
	}
	return d.options[d.cursor]
}

// Keep the command targets in selection order. The preview puts conflicts
// first, followed by newly assigned paths and existing clone destinations.
func (m *model) refreshPathIssues() {
	d := m.dialog
	paths := make(map[domain.Key]string)
	for i := range m.snapshot.Rows {
		r := &m.snapshot.Rows[i]
		if r.Assignment != nil {
			paths[r.Key] = workspace.AssignmentPath(m.workspacePath(r.Workspace()), *r.Assignment)
		}
	}
	keys := d.keys
	if len(d.cloneAfter) > 0 {
		keys = d.cloneAfter
	}
	d.pathIssues = make(map[domain.Key]string)
	for _, k := range keys {
		path, err := m.destination(m.row(k))
		if err != nil {
			d.pathIssues[k] = err.Error()
			continue
		}
		paths[k] = path
	}
	conflicts := workspace.PathConflicts(m.workspace, paths)
	d.pathOrder = d.pathOrder[:0]
	var changes, kept []domain.Key
	for _, k := range keys {
		if other, found := conflicts[k]; found {
			name := other.String()
			if r := m.row(other); r != nil {
				name = r.SourceName() + " · " + r.NamespacePath
			}
			d.pathIssues[k] = m.trf("Path conflicts with %s", name)
		}
		switch {
		case d.pathIssues[k] != "":
			d.pathOrder = append(d.pathOrder, k)
		case len(d.cloneAfter) > 0 && m.row(k).Assignment != nil:
			kept = append(kept, k)
		default:
			changes = append(changes, k)
		}
	}
	d.pathOrder = append(d.pathOrder, changes...)
	d.pathOrder = append(d.pathOrder, kept...)
}

func (m model) destination(r *domain.Row) (string, error) {
	if r == nil {
		return "", errors.New(m.tr("Project is no longer in the catalog"))
	}
	d := m.dialog
	var before domain.Assignment
	if r.Assignment != nil {
		before = *r.Assignment
		// Clone only assigns unassigned projects in a mixed selection.
		if len(d.cloneAfter) > 0 {
			return r.LocalPath, nil
		}
	}
	if m.workspacePath(d.space) == "" {
		return "", errors.New(m.tr("Workspace is no longer available"))
	}
	next, err := workspace.ProposedAssignment(r.Project, before, d.space, d.rootPrefix(), d.keepPath())
	if err != nil {
		return "", err
	}
	return workspace.AssignmentPath(m.workspacePath(d.space), next), nil
}

func (m model) rootTabs(width int) (title string, previewStart int) {
	d, p := m.dialog, m.settings.palette
	left, right := d.title, m.tr("Preview")
	if ansi.StringWidth(left+right)+11 > width {
		left = m.tr("Root group")
	}
	if ansi.StringWidth(left+right)+11 > width {
		left = m.tr("Root")
	}
	prefix := " [1] "
	if ansi.StringWidth(left+right)+11 > width {
		prefix = " "
	}
	tab := func(name string, active bool) string {
		if active {
			return p.highlight.Render("● " + name)
		}
		return p.title.Render(name)
	}
	title = m.panelFrame(1).Render(prefix) + tab(left, !d.pathPreview) + p.title.Render(" / ")
	previewStart = 1 + ansi.StringWidth(title)
	title += tab(right, d.pathPreview)
	if n := len(d.pathOrder); n > 1 {
		count := fmt.Sprintf(" (%d)", n)
		if ansi.StringWidth(title+count) < width {
			title += p.menu.Render(count)
		}
	}
	if n := len(d.pathIssues); n > 0 {
		label := m.trf(" · %d blocked", n)
		if ansi.StringWidth(title+label) < width {
			title += p.failure.Render(label)
		}
	}
	return title + " ", previewStart
}

// The full-path option stays above the scrollable list of prefixes. Share
// these coordinates between rendering and mouse hit testing.
type rootLayout struct {
	first, count int
	sample       []string
}

func (m model) rootLayout(width, height int) rootLayout {
	d := m.dialog
	if len(d.options) == d.fixedOptions() {
		return rootLayout{sample: m.pathSample(width, height)}
	}
	// Fixed choices, two borders, and at least one visible prefix.
	var sample []string
	if height > 3+d.fixedOptions() {
		sample = m.pathSample(width, height)
		sample = sample[:min(len(sample), height-3-d.fixedOptions())]
	}
	count := min(len(d.options)-d.fixedOptions(), max(1, height-2-d.fixedOptions()-len(sample)))
	return rootLayout{first: max(d.fixedOptions(), d.optionOffset(count)), count: count, sample: sample}
}

func (m model) rootBoxWidth(width int) int {
	boxWidth := max(40, ansi.StringWidth(m.tr("Remove path prefix"))+6)
	for _, option := range m.dialog.options {
		boxWidth = max(boxWidth, ansi.StringWidth(option)+6)
	}
	return min(width-2, boxWidth)
}

func (m model) renderRootChoices(width, height int) []string {
	d, p := m.dialog, m.settings.palette
	layout := m.rootLayout(width, height)
	label := m.tr("Remove path prefix")
	boxWidth := m.rootBoxWidth(width)
	choice := func(i int) string {
		marker, style := "○ ", p.body
		if d.cursor == i {
			marker, style = "● ", p.cursor
		}
		value := compactProjectPath(clean(d.options[i]), boxWidth-6)
		return style.Render(pad(" "+marker+value, boxWidth-2))
	}
	var lines []string
	for i := range d.fixedOptions() {
		lines = append(lines, "  "+choice(i))
	}
	if layout.count > 0 {
		var items []string
		for i := layout.first; i < layout.first+layout.count; i++ {
			items = append(items, choice(i))
		}
		title := p.dashboardLabel.Bold(true).Render(" " + label + " ")
		if height < 4 {
			lines = append(lines, " "+title, "  "+items[0])
		} else {
			box := renderPanel(title, "", items, boxWidth, layout.count+2, p.border, p.body)
			for _, line := range box {
				lines = append(lines, " "+line)
			}
		}
	}
	if len(layout.sample) > 0 && len(lines)+len(layout.sample) < height {
		lines = append(lines, "")
	}
	return append(lines, layout.sample...)
}

// Keep a live destination on the options tab, even for long lists of roots.
func (m model) pathSample(width, height int) []string {
	if height < 2 {
		return nil
	}
	d, p := m.dialog, m.settings.palette
	if len(d.pathOrder) > 1 || len(d.pathIssues) > 0 {
		return m.pathSamples(width, height)
	}
	path, err := m.destination(m.row(d.keys[0]))
	style := p.body
	if err != nil {
		path, style = err.Error(), p.failure
	}
	label := m.tr("Local path") + ": "
	if ansi.StringWidth(label) > width/3 {
		label = "→ "
	}
	available := max(1, width-ansi.StringWidth(label)-3)
	parts := strings.Split(ansi.Hardwrap(clean(path), available, true), "\n")
	limit := max(1, height/3)
	if len(parts) > limit {
		parts = []string{compactProjectPath(clean(path), available)}
	}
	lines := make([]string, 0, len(parts))
	for _, part := range parts {
		lines = append(lines, p.dashboardLabel.Render("  "+label)+style.Render(part))
		label = strings.Repeat(" ", ansi.StringWidth(label))
	}
	return lines
}

func (m model) pathSamples(width, height int) []string {
	d, p := m.dialog, m.settings.palette
	limit := min(4, max(1, height/3))
	count := min(3, limit, len(d.pathOrder))
	if limit > 1 && count == limit && count < len(d.pathOrder) {
		count--
	}
	var lines []string
	for _, key := range d.pathOrder[:count] {
		r := m.row(key)
		path, err := m.destination(r)
		marker, style := "→ ", p.body
		if err != nil {
			marker, style, path = "! ", p.failure, err.Error()
		} else if d.pathIssues[key] != "" {
			marker, style = "! ", p.failure
		} else if r.LocalPath == path {
			marker, style = "= ", p.menu
		}
		lines = append(lines, style.Render("  "+marker+clipped(compactProjectPath(clean(path), width-5), width-5)))
	}
	if extra := len(d.pathOrder) - count; extra > 0 && len(lines) < limit {
		lines = append(lines, p.dashboardLabel.Render(clipped("  "+m.trf("+%d more in Preview", extra), width-1)))
	}
	return lines
}

// Wrap one project at a time so a group with thousands of projects never
// requires formatting the entire selection on each animation frame.
func (m model) pathBlock(key domain.Key, width int) []string {
	p := m.settings.palette
	r := m.row(key)
	var lines []string
	appendText := func(text string, render func(...string) string) {
		for _, part := range strings.Split(ansi.Hardwrap(clean(text), max(1, width-4), true), "\n") {
			lines = append(lines, render("  "+part))
		}
	}
	if r == nil {
		appendText(key.String(), p.dashboardLabel.Render)
	} else {
		appendText(r.SourceName()+" · "+r.NamespacePath, p.dashboardLabel.Render)
	}
	path, err := m.destination(r)
	if err != nil {
		appendText("! "+err.Error(), p.failure.Render)
	} else {
		if r.LocalPath != "" && r.LocalPath != path {
			appendText(m.tr("Current path")+": "+r.LocalPath, p.menu.Render)
		}
		if issue := m.dialog.pathIssues[key]; issue != "" {
			appendText("! "+issue, p.failure.Render)
		}
		if r.LocalPath == path {
			appendText("= "+path+" · "+m.tr("unchanged"), p.body.Render)
		} else {
			appendText("→ "+path, p.body.Render)
		}
	}
	return lines
}

func (m model) renderPaths(width, height int) []string {
	d := m.dialog
	var lines []string
	for i, k := range d.pathOrder[d.pathIndex:] {
		block := m.pathBlock(k, width)
		if i == 0 {
			block = block[min(d.pathLine, len(block)-1):]
		}
		lines = append(lines, block...)
		if len(lines) >= height {
			break
		}
	}
	return lines[:min(height, len(lines))]
}

// Anchor the viewport by project and wrapped line, independently of the
// option cursor. Page navigation only visits projects on the affected page.
func (m *model) scrollPaths(key string) {
	d := m.dialog
	keys := d.pathOrder
	height, width := m.modalHeight(), m.geometry().catalogWidth-2
	size := func(i int) int { return len(m.pathBlock(keys[i], width)) }
	back := func(n int) {
		for n > d.pathLine && d.pathIndex > 0 {
			n -= d.pathLine + 1
			d.pathIndex--
			d.pathLine = size(d.pathIndex) - 1
		}
		d.pathLine = max(0, d.pathLine-n)
	}
	switch key {
	case "g", "home":
		d.pathIndex, d.pathLine = 0, 0
	case "G", "end":
		d.pathIndex = len(keys) - 1
		d.pathLine = size(d.pathIndex) - 1
		back(height - 1)
	case "up", "k":
		back(1)
	case "pgup":
		back(height)
	case "down", "j", "pgdown":
		n := 1
		if key == "pgdown" {
			n = height
		}
		d.pathLine += n
		for d.pathIndex < len(keys)-1 {
			lines := size(d.pathIndex)
			if d.pathLine < lines {
				break
			}
			d.pathLine -= lines
			d.pathIndex++
		}
		if d.pathIndex == len(keys)-1 {
			d.pathLine = min(d.pathLine, size(d.pathIndex)-1)
		}
		back(height - len(m.renderPaths(width, height)))
	}
}

func (m *model) rootMouse(msg tea.MouseMsg) {
	g, d := m.geometry(), m.dialog
	if msg.Action != tea.MouseActionPress || msg.Y < 0 || msg.Y >= g.catalogHeight-1 || msg.X < 1 || msg.X >= g.catalogWidth-1 {
		return
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		m.dialogKey("up")
	case tea.MouseButtonWheelDown:
		m.dialogKey("down")
	case tea.MouseButtonLeft:
		if msg.Y == 0 {
			title, start := m.rootTabs(g.catalogWidth - 3)
			if msg.X <= ansi.StringWidth(title) {
				d.pathPreview = msg.X >= start
			}
		} else if !d.pathPreview {
			if msg.X < 3 || msg.X > m.rootBoxWidth(g.catalogWidth-2) {
				return
			}
			layout := m.rootLayout(g.catalogWidth-2, m.modalHeight())
			i := msg.Y - 1
			if i >= d.fixedOptions() {
				start := d.fixedOptions() + 2
				if msg.Y < start || msg.Y >= start+layout.count {
					return
				}
				i = layout.first + msg.Y - start
			}
			if i != d.cursor {
				d.cursor, d.pathIndex, d.pathLine = i, 0, 0
				m.refreshPathIssues()
			}
		}
	}
}
