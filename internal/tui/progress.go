package tui

import (
	"fmt"
	"strings"
	"time"

	"gitmate/internal/domain"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Preserve the identity of the last manual operation across catalog refreshes
// and cursor movement, including jobs that finish between two snapshots.
type gitRequest struct {
	kind, pending string
	target        string
	count         int
	tracked       map[domain.Key]int64
	done          int
	running       bool
	submitted     bool
	key           domain.Key
	generation    int
	after         int64
	existing      int64
	at            time.Time
}

type submittedMsg struct {
	clearKeys  []domain.Key
	generation int
	err        error
}

func (m *model) submitGit(kind string, keys []domain.Key) tea.Cmd {
	core := m.core
	return m.submitOperation(kind, keys, func() error {
		switch kind {
		case "pull":
			return core.Pull(keys)
		case "fetch":
			return core.Fetch(keys, true)
		case "clone":
			return core.Clone(keys)
		}
		return nil
	})
}

func (m *model) submitOperation(kind string, keys []domain.Key, submit func() error) tea.Cmd {
	if len(keys) == 0 {
		return nil
	}
	req := gitRequest{kind: kind, key: keys[0], generation: m.request.generation + 1, at: time.Now()}
	req.tracked = make(map[domain.Key]int64, len(keys))
	for _, k := range keys {
		req.tracked[k] = 0
	}
	for _, op := range m.snapshot.Operations {
		if _, ok := req.tracked[op.Key]; ok && op.Kind == kind && activeJob(op) {
			req.tracked[op.Key] = op.ID
		}
		req.after = max(req.after, op.ID)
		if op.Key == req.key && op.Kind == kind && activeJob(op) {
			req.existing = op.ID
		}
	}
	target := m.operationTarget(domain.Operation{Key: req.key})
	if len(keys) > 1 {
		target = m.trf("%d projects", len(keys))
	}
	req.target, req.count = target, len(keys)
	req.pending = m.tr("Submitting") + " " + m.tr(operationName(kind)) + " · " + target
	m.request = req
	m.progressTab, m.progressID = recentJobs, 0
	m.panelOffset = 0
	m.notice = ""
	selected := m.keys()
	return func() tea.Msg {
		return submittedMsg{generation: req.generation, clearKeys: selected, err: submit()}
	}
}

// Match only the submitted repositories. Background Fetch jobs from other
// projects must not change the denominator or advance this request.
func (m *model) updateBatchProgress() {
	r := &m.request
	if !r.submitted || len(r.tracked) == 0 || r.kind == "" {
		return
	}
	matches := func(kind string) bool { return kind == r.kind || r.kind == "delete" && kind == "forget" }
	for _, op := range m.snapshot.Operations {
		if id, ok := r.tracked[op.Key]; ok && id == 0 && matches(op.Kind) && op.ID > r.after {
			r.tracked[op.Key] = op.ID
		}
	}
	r.running = false
	for k, id := range r.tracked {
		op, ok := m.snapshot.ProjectOps[k]
		if !ok {
			row := m.row(k)
			if row == nil || row.Operation == nil {
				continue
			}
			op = *row.Operation
		}
		if id == 0 && matches(op.Kind) && op.ID > r.after {
			id = op.ID
			r.tracked[k] = id
		}
		if id == 0 || op.ID < id {
			continue
		}
		if op.ID == id && activeJob(op) {
			r.running = true
			continue
		}
		r.done++
		delete(r.tracked, k)
	}
	if !r.running {
		r.tracked = nil
	}
}

func (m model) batchProgress(width int) string {
	p, r := m.settings.palette, m.request
	count := fmt.Sprintf("%d/%d", r.done, r.count)
	label := clipped(m.tr(operationName(r.kind)), max(1, width-len(count)-6))
	cells := max(1, width-ansi.StringWidth(label)-len(count)-4)
	fill := cells * r.done / r.count
	return " " + p.body.Render(label+"  ") + p.running.Render(strings.Repeat("━", fill)) + p.menu.Render(strings.Repeat("─", cells-fill)+"  ") + p.body.Render(count)
}

func (m *model) clearSubmitted(keys []domain.Key) {
	if len(keys) == 0 {
		return
	}
	for _, k := range keys {
		delete(m.selected, k)
	}
	m.visual = nil
	m.mouseAnchor = ""
	m.selectionChanged()
}

func activeJob(op domain.Operation) bool {
	return op.Status == domain.Pending || op.Status == domain.Running
}

func operationName(kind string) string {
	switch kind {
	case "default", "switch":
		return "Switch"
	case "upstream":
		return "Set upstream"
	case "clean":
		return "Clean merged"
	}
	if kind == "assign" {
		return "Assignment"
	}
	if kind == "" {
		return "Operation"
	}
	return strings.ToUpper(kind[:1]) + kind[1:]
}

func (m model) primaryOperation() domain.Operation {
	var running, queued, last, manual domain.Operation
	for _, op := range m.snapshot.Operations {
		if op.Kind == "discovery" {
			continue
		}
		if op.Kind == m.request.kind && op.Key == m.request.key && (op.ID > m.request.after || op.ID == m.request.existing) && op.ID > manual.ID {
			manual = op
		}
		switch op.Status {
		case domain.Running:
			if running.ID == 0 {
				running = op
			}
		case domain.Pending:
			if queued.ID == 0 {
				queued = op
			}
		default:
			if last.ID == 0 || op.Finished.After(last.Finished) {
				last = op
			}
		}
	}
	if manual.ID != 0 && (activeJob(manual) || time.Since(manual.Finished) < 12*time.Second || time.Since(m.request.at) < 12*time.Second) {
		return manual
	}
	if running.ID != 0 {
		return running
	}
	if queued.ID != 0 {
		return queued
	}
	return last
}

func (m model) progressLabel(op domain.Operation, width int) string {
	state := titleCase(string(op.Status))
	prefix := "· "
	switch op.Status {
	case domain.Pending:
		state = "Queued"
	case domain.Running:
		prefix = m.spinner() + " "
		if !op.Started.IsZero() {
			state = max(0, time.Since(op.Started).Truncate(time.Second)).String()
		}
	case domain.Success:
		prefix = "✓ "
	case domain.Failed, domain.Interrupted:
		prefix = "! "
	}
	target := m.operationTarget(op)
	if i := strings.LastIndexByte(target, '/'); i >= 0 && m.row(op.Key) != nil {
		target = target[i+1:]
	}
	name := prefix + m.tr(operationName(op.Kind)) + " "
	suffix := " · " + m.tr(state)
	return name + clipped(clean(target), width-ansi.StringWidth(name+suffix)) + suffix
}

func (m model) progressDetail(op domain.Operation) string {
	if op.Error != "" {
		return "! " + op.Error
	}
	if activeJob(op) {
		return progressBar(op.Progress)
	}
	if op.Status != domain.Success {
		return ""
	}
	if op.Kind != "fetch" && op.Kind != "pull" {
		return ""
	}
	r := m.row(op.Key)
	if r == nil {
		return ""
	}
	if r.Repo.StatusError != "" {
		return "! " + r.Repo.StatusError
	}
	if !r.Repo.Present {
		return ""
	}
	git := r.Repo.Git
	if git.Upstream == "" {
		return m.tr("No upstream configured")
	}
	if git.Behind > 0 {
		if git.Ahead > 0 {
			return m.trf("↑%d ↓%d · Branches diverged", git.Ahead, git.Behind)
		}
		if len(m.selected) == 1 && m.selected[op.Key] {
			return m.trf("↓%d behind · p to pull", git.Behind)
		}
		if current := m.current().row; current != nil && current.Key == r.Key && len(m.selected) == 0 {
			return m.trf("↓%d behind · Space then p to pull", git.Behind)
		}
		return m.trf("↓%d behind %s", git.Behind, git.Upstream)
	}
	if git.Ahead > 0 {
		return m.trf("↑%d ahead of %s", git.Ahead, git.Upstream)
	}
	return git.Branch + m.tr(" up to date")
}

func (m model) progressLines(width, budget int) []string {
	// One operation per row. Long details belong to the queue and notices.
	w := max(1, width-4)
	stateWidth := min(12, max(min(9, w/3), w/4))
	operationWidth := min(14, max(min(9, w/3), w/4))
	projectWidth := max(1, w-stateWidth-operationWidth-2)
	p := m.settings.palette
	row := func(state, operation, project string, style lipgloss.Style) string {
		return style.Render(" "+pad(state, stateWidth)) + p.body.Bold(true).Render(" "+pad(operation, operationWidth)) + p.body.Render(" "+pad(project, projectWidth))
	}
	var lines []string
	if budget >= 4 && m.progressTab != failedJobs && m.request.running && m.request.count > 1 {
		lines = append(lines, m.batchProgress(w))
	}
	if budget > 1 {
		lines = append(lines, p.dashboardLabel.Bold(true).Render(" "+pad(m.tr("State"), stateWidth)+" "+pad(m.tr("Operation"), operationWidth)+" "+pad(m.tr("Project"), projectWidth)))
	}
	ops, cursor := m.progressRows()
	add := func(op domain.Operation, selected bool) {
		state := titleCase(string(op.Status))
		if op.Status == domain.Pending {
			state = "Queued"
		}
		state = m.tr(state)
		if op.Status == domain.Running {
			state = m.spinner() + " " + state
			if _, pct, ok := strings.Cut(op.Progress, ": "); ok && strings.HasSuffix(pct, "%") && strings.Trim(pct, "0123456789%") == "" {
				state = m.spinner() + " " + pct
			}
		}
		target := m.operationTarget(op)
		if r := m.row(op.Key); r != nil {
			target = r.NamespacePath
			if r.Multiple && r.Assignment != nil {
				target = r.Workspace() + "/" + r.Assignment.RelativePath
			}
		}
		if op.Kind == "discovery" || op.Kind == "starred" && activeJob(op) {
			target = op.Instance
			if op.Progress != "" && projectWidth > len(target)+6 {
				target += " · " + m.progressText(op.Progress)
			}
		}
		if target == "" {
			target = "—"
		}
		style := p.body
		switch op.Status {
		case domain.Running:
			style = p.running
		case domain.Pending:
			style = p.behind
		case domain.Success:
			style = p.highlight
		case domain.Cancelled:
			style = p.archived
		case domain.Failed, domain.Interrupted:
			style = p.failure
		}
		line := row(state, m.tr(operationName(op.Kind)), compactProjectPath(clean(target), projectWidth), style)
		if selected {
			line = p.cursor.Render(pad("›"+strings.TrimPrefix(ansi.Strip(line), " "), width-2))
		}
		lines = append(lines, line)
	}
	if budget <= len(lines) {
		return lines
	}
	// Pin active rows when browsing history, keeping one slot for the cursor.
	room := budget - len(lines)
	pinned := 0
	for pinned < len(ops) && activeJob(ops[pinned]) && pinned < room {
		if m.focus == 4 && cursor >= room && pinned == room-1 {
			break
		}
		add(ops[pinned], m.focus == 4 && pinned == cursor)
		pinned++
	}
	room -= pinned
	if m.request.pending != "" && m.progressTab != failedJobs && room > 0 && (m.focus != 4 || cursor < pinned || room > 1 || len(ops) == 0) {
		target := m.request.target
		if r := m.row(m.request.key); r != nil && m.request.count == 1 {
			target = r.NamespacePath
			if r.Multiple && r.Assignment != nil {
				target = r.Workspace() + "/" + r.Assignment.RelativePath
			}
		}
		lines = append(lines, row(m.tr("Submitting"), m.tr(operationName(m.request.kind)), compactProjectPath(clean(target), projectWidth), p.running))
		room--
	}
	if len(ops) == 0 && room > 0 && (m.request.pending == "" || m.progressTab == failedJobs) {
		lines = append(lines, p.menu.Render(" "+m.tr("No operations yet")))
	}
	start := pinned
	if m.focus == 4 {
		start = max(start, cursor-room+1)
	}
	for i := start; i < min(start+room, len(ops)); i++ {
		add(ops[i], m.focus == 4 && i == cursor)
	}
	return lines
}

// A slow foreground operation must remain visible even in compact mode.
// Use the same animation clock as the dashboard, independent of SQLite reads.
func (m model) waitingBar(now time.Time, width int) string {
	var label string
	var done, total int
	if m.busy && !m.busySince.IsZero() && now.Sub(m.busySince) >= 5*time.Second {
		label = m.tr("Working")
		switch {
		case m.checkDelete != nil:
			label = m.tr("Checking folders before deletion")
			done, total = int(m.checkDelete.completed.Load()), m.checkDelete.total
		case m.checkBranches != nil:
			label = m.tr("Checking branches")
		case m.waitLabel != "":
			label = m.tr(m.waitLabel)
		}
	} else if r := m.request; r.kind != "" && !r.at.IsZero() && now.Sub(r.at) >= 5*time.Second && (r.running || !r.submitted) {
		label = m.tr(operationName(r.kind))
		if r.kind == "delete" {
			label = m.tr("Deleting folders")
		}
		if !r.submitted {
			label = m.tr("Submitting") + " · " + label
		}
		done, total = r.done, r.count
	} else if !m.readSince.IsZero() && now.Sub(m.readSince) >= 5*time.Second {
		label = m.tr("Refreshing catalog")
	} else {
		return ""
	}
	p := m.settings.palette
	count := ""
	if total > 0 {
		count = fmt.Sprintf(" %d/%d", done, total)
	}
	cells := min(26, max(4, width/3))
	label = clipped(label, max(1, width-cells-len(count)-4))
	fill := 0
	if total > 0 {
		fill = cells * done / total
	}
	bar := p.running.Render(strings.Repeat("━", fill)) + p.menu.Render(strings.Repeat("─", cells-fill))
	if total == 0 {
		i := m.frame % (cells - 2)
		bar = p.menu.Render(strings.Repeat("─", i)) + p.running.Render("━━━") + p.menu.Render(strings.Repeat("─", cells-i-3))
	}
	return p.running.Render(m.spinner()+" ") + p.body.Render(label+" ") + bar + p.body.Render(count)
}
