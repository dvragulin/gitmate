package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"gitmate/internal/domain"
)

func (m *model) confirm(title string, lines []string, apply func() tea.Msg) {
	m.dialog = &dialog{kind: "confirm", title: title, lines: lines, apply: apply}
}

func (m *model) confirmProjects(kind string, keys []domain.Key) {
	title := fmt.Sprintf("%s · %d", m.tr(operationName(kind)), len(keys))
	d := &dialog{kind: "confirm", title: title, gitAction: kind, keys: slices.Clone(keys)}
	if kind == "pull" {
		d.kind = "pull"
		d.lines = append(d.lines, "git pull --ff-only")
	}
	if m.selectedOutside > 0 {
		d.lines = append(d.lines, m.trf("%d selected outside this view", m.selectedOutside))
	}
	for _, key := range keys {
		line := key.String()
		if r := m.row(key); r != nil {
			line = r.SourceName() + "  " + r.NamespacePath
			if kind == "pull" {
				g := r.Repo.Git
				branch := g.Branch
				if g.Upstream != "" {
					branch += " → " + g.Upstream
				}
				if g.Behind > 0 {
					branch += fmt.Sprintf("  ↓%d", g.Behind)
				}
				if g.Ahead > 0 {
					branch += fmt.Sprintf("  ↑%d", g.Ahead)
				}
				if g.Dirty {
					branch += m.tr("  · local changes")
				}
				if !r.Repo.Present {
					branch = m.tr("No local checkout")
				}
				if branch != "" {
					line += "\n  " + branch
				}
			}
		}
		d.lines = append(d.lines, line)
	}
	m.dialog = d
}

func (m *model) commonRoots(keys []domain.Key) []string {
	var common []string
	for i, key := range keys {
		row := m.row(key)
		if row == nil {
			return nil
		}
		path, _, ok := strings.Cut(row.NamespacePath, "/")
		if !ok {
			return nil
		}
		parts := strings.Split(row.NamespacePath, "/")
		roots := []string{path}
		for j := 2; j < len(parts); j++ {
			roots = append(roots, strings.Join(parts[:j], "/"))
		}
		if i == 0 {
			common = roots
		} else {
			common = slices.DeleteFunc(common, func(root string) bool { return !slices.Contains(roots, root) })
		}
	}
	return common
}

func (m *model) dialogKey(key string) tea.Cmd {
	d := m.dialog
	if key == "esc" && d.filtering {
		d.filtering = false
		d.filter = ""
		d.actions = d.allActions
		d.cursor = 1
		return nil
	}
	if key == "esc" || d.kind == "confirm" && key == "n" {
		m.dialog = nil
		return nil
	}
	switch d.kind {
	case "branches":
		return m.branchKey(key)
	case "actions-menu", "sort":
		return m.actionKey(key)
	case "batch":
		return m.batchKey(key)
	case "pull", "delete":
		switch key {
		case "left", "right", "tab", "shift+tab":
			d.cursor = 1 - d.cursor
		case "n", "y", "enter":
			m.dialog = nil
			if key == "y" || key == "enter" && d.cursor == 0 {
				if d.kind == "delete" {
					return m.submitDelete(d)
				}
				return m.submitGit(d.gitAction, d.keys)
			}
		default:
			_, height, lines := m.confirmationLayout()
			d.offset = moveOffset(key, d.offset, len(lines), height-3)
		}
	case "confirm", "detail":
		if d.kind == "confirm" && (key == "enter" || key == "y") {
			m.dialog = nil
			if d.visibility {
				m.waitLabel = "Saving visibility"
				m.busy = true
			}
			if d.gitAction != "" {
				return m.submitGit(d.gitAction, d.keys)
			}
			return d.apply
		}
		if d.kind == "detail" && key == "enter" {
			m.dialog = nil
			return nil
		}
		lines := m.wrappedDialogLines()
		d.offset = moveOffset(key, d.offset, len(lines), m.modalHeight())

	}
	return nil
}

func moveOffset(key string, offset, count, height int) int {
	switch key {
	case "up", "k":
		offset--
	case "down", "j":
		offset++
	case "pgup":
		offset -= height
	case "pgdown":
		offset += height
	case "g", "home":
		offset = 0
	case "G", "end":
		offset = count
	}
	return max(0, min(offset, count-height))
}

func (m *model) dialogLines() []string {
	d := m.dialog
	if d.operation > 0 {
		for _, op := range m.snapshot.Operations {
			if op.ID == d.operation {
				return m.operationDetail(op)
			}
		}
		if len(d.lines) > 0 {
			return d.lines
		}
		return []string{m.tr("Operation is no longer in recent history")}
	}
	if d.detail != nil {
		if row := m.row(*d.detail); row != nil {
			return m.projectDetail(*row)
		}
		return []string{m.tr("Project is no longer in the catalog")}
	}
	return d.lines
}
