package tui

import (
	"fmt"
	"slices"
	"strings"

	"gitmate/internal/domain"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

const (
	recentJobs = iota
	failedJobs
	activeJobs
)

func jobFailed(op domain.Operation) bool {
	return op.Status == domain.Failed || op.Status == domain.Interrupted
}

func (m model) progressTitle(width int) string {
	active, failed := 0, 0
	for _, op := range m.snapshot.Operations {
		if op.Kind == "discovery" && !activeJob(op) {
			continue
		}
		if activeJob(op) {
			active++
		}
		if jobFailed(op) {
			failed++
		}
	}
	names := []string{m.tr("Recent"), fmt.Sprintf("%s %d", m.tr("Failed"), failed), fmt.Sprintf("%s %d", m.tr("Active"), active)}
	names[m.progressTab] = "● " + names[m.progressTab]
	label := m.tr("Progress")
	all := strings.Join([]string{names[2], names[0], names[1]}, " / ")
	if ansi.StringWidth(label+all)+10 <= width {
		return label + " · " + all
	}
	if m.focus == 4 && ansi.StringWidth(all)+7 <= width {
		return all
	}
	if ansi.StringWidth(label+names[m.progressTab])+10 <= width {
		return label + " · " + names[m.progressTab]
	}
	if m.focus == 4 {
		return names[m.progressTab]
	}
	return label
}

// Keep snapshot order within each state. A recently completed manual
// request must never displace a running job.
func (m model) progressRows() ([]domain.Operation, int) {
	var running, queued, history []domain.Operation
	for _, op := range m.snapshot.Operations {
		if op.Kind == "discovery" && !activeJob(op) || m.progressTab == failedJobs && !jobFailed(op) {
			continue
		}
		switch op.Status {
		case domain.Running:
			running = append(running, op)
		case domain.Pending:
			queued = append(queued, op)
		default:
			if m.progressTab != activeJobs {
				history = append(history, op)
			}
		}
	}
	rows := append(append(running, queued...), history...)
	i := slices.IndexFunc(rows, func(op domain.Operation) bool { return op.ID == m.progressID })
	return rows, max(0, i)
}

func retryable(op domain.Operation) bool {
	return (jobFailed(op) || op.Status == domain.Cancelled) && (op.Kind == "fetch" || op.Kind == "pull" || op.Kind == "clone")
}

func (m *model) pinProgressRow() {
	if m.progressID == 0 && m.progressTab == recentJobs && m.request.kind != "" {
		if op := m.primaryOperation(); op.Kind == m.request.kind && op.Key == m.request.key {
			m.progressID = op.ID
		}
	}
	rows, i := m.progressRows()
	m.progressID = 0
	if len(rows) > 0 {
		m.progressID = rows[i].ID
	}
}

func (m *model) progressKey(key string) tea.Cmd {
	if key == "[" || key == "]" {
		m.progressTab = adjacentTab(m.progressTab, 3, key)
		m.progressID = 0
		m.pinProgressRow()
		return nil
	}
	rows, i := m.progressRows()
	if len(rows) == 0 {
		return nil
	}
	op := rows[i]
	switch key {
	case "enter":
		m.zoom = false
		m.dismissToast()
		m.progressID = op.ID
		m.dialog = &dialog{kind: "detail", title: m.trf("Operation #%d", op.ID), operation: op.ID, lines: m.operationDetail(op)}
	case "x":
		if activeJob(op) {
			return m.run("Cancellation requested", func() error { return m.core.Cancel(op.ID) })
		}
	case "r":
		if !retryable(op) {
			return nil
		}
		r := m.row(op.Key)
		if r == nil {
			m.notify(m.tr("Project is no longer in the catalog"), true)
			return nil
		}
		if op.Kind != "pull" || !r.Repo.Present || (r.Operation != nil && activeJob(*r.Operation)) {
			if why := batchReason(op.Kind, r); why != "" {
				m.notify(m.tr(why), true)
				return nil
			}
		}
		m.zoom = false
		m.dismissToast()
		m.confirmProjects(op.Kind, []domain.Key{op.Key})
	default:
		_, h := m.panelSize(4)
		switch key {
		case "pgdown":
			i = min(len(rows)-1, i+max(1, h-3))
		case "pgup":
			i = max(0, i-max(1, h-3))
		default:
			i = moveOffset(key, i, len(rows), 1)
		}
		m.progressID = rows[i].ID
	}
	return nil
}

func (m model) progressHints() []shortcut {
	keys := []shortcut{{"[ ]", "tab"}, {"Enter", "details"}}
	rows, i := m.progressRows()
	if len(rows) > 0 {
		if activeJob(rows[i]) {
			keys = append(keys, shortcut{"x", "cancel"})
		}
		if retryable(rows[i]) {
			keys = append(keys, shortcut{"r", "retry"})
		}
	}
	return append(keys, shortcut{"Esc", "back"})
}
