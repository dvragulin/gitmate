package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type columnDrag struct {
	left, right column
	x, a, b     int
}

func (m model) applyColumnWidths(cols []column, widths []int, available int) {
	// Project absorbs terminal resizes. Keep preferred widths for a wider terminal.
	flex := indexColumn(cols, "PROJECT")
	if flex < 0 {
		flex = len(cols) - 1
	}
	spare := available
	for _, w := range widths {
		spare -= w
	}
	for _, grow := range []bool{false, true} {
		for i, col := range cols {
			preferred := m.layout.Columns[col.index]
			if i == flex || preferred < 3 || (preferred > widths[i]) != grow {
				continue
			}
			delta := preferred - widths[i]
			minFlex := min(10, widths[flex])
			if cols[flex].key != "PROJECT" {
				minFlex = min(3, widths[flex])
			}
			delta = min(delta, spare+widths[flex]-minFlex)
			widths[i] += delta
			if cols[flex].key == "PROJECT" {
				widths[flex] -= delta
			} else {
				spare -= delta
				if spare < 0 {
					widths[flex] += spare
					spare = 0
				}
			}
		}
	}
	if w := m.layout.Columns[cols[flex].index]; cols[flex].key != "PROJECT" && w >= 3 {
		widths[flex] = min(w, widths[flex]+spare)
	}
}

func (m *model) columnMouse(msg tea.MouseMsg, g geometry) bool {
	if d := m.columnDrag; d != nil {
		if msg.Action == tea.MouseActionRelease {
			m.columnDrag = nil
			return true
		}
		if msg.Action == tea.MouseActionMotion {
			minimum := func(c column) int {
				if c.key == "PROJECT" {
					return 10
				}
				return 3
			}
			delta := max(minimum(d.left)-d.a, min(msg.X-d.x, d.b-minimum(d.right)))
			if d.left.key != "PROJECT" {
				m.layout.Columns[d.left.index] = d.a + delta
			}
			if d.right.key != "PROJECT" {
				m.layout.Columns[d.right.index] = d.b - delta
			}
			return true
		}
		m.columnDrag = nil
	}
	if !hasProjects(m.view) || msg.Y != 1 || msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft || (m.zoom && m.focus != 1) {
		return false
	}
	cols := m.columns()
	widths := m.tableWidths(cols, g.catalogWidth-2)
	x := 4
	for i := 0; i+1 < len(cols); i++ {
		x += widths[i]
		if msg.X == x || msg.X == x+1 {
			m.columnDrag = &columnDrag{cols[i], cols[i+1], msg.X, widths[i], widths[i+1]}
			return true
		}
		x += 2
	}
	return false
}

func (m model) onFolderIcon(e entry, x int) bool {
	cols := m.columns()
	widths := m.tableWidths(cols, m.geometry().catalogWidth-2)
	start := 4
	for i, col := range cols {
		if col.key == "PROJECT" {
			cells, _ := m.rowCells(e, cols, widths)
			word := cells[i]
			icon := m.icon(e)
			if icon == "" {
				icon = strings.Fields(e.cells[0])[0]
			}
			prefix, _, ok := strings.Cut(word, icon)
			start += ansi.StringWidth(prefix)
			return ok && x >= start && x < start+ansi.StringWidth(icon)
		}
		start += widths[i] + 2
	}
	return false
}

// Each edge covers the rows after a parent through its child. These ranges
// never overlap, so a row can highlight only one depth along the entire path.
type connector struct {
	depth         int
	elbow, active bool
}

func (m model) treePath() map[int]connector {
	if !m.tree || !m.settings.ui.TreeGuides || !m.settings.ui.HighlightTreePath || m.cursor < m.offset || m.cursor >= len(m.entries) {
		return nil
	}
	path := make(map[int]connector, m.cursor-m.offset+1)
	for child := m.cursor; child >= m.offset; {
		e := m.entries[child]
		if e.parentIndex >= child || e.guide == "" {
			break
		}
		depth := ansi.StringWidth(e.guide) - 2
		for i := max(m.offset, e.parentIndex+1); i <= child; i++ {
			path[i] = connector{depth: depth, elbow: i == child, active: true}
		}
		child = e.parentIndex
	}
	return path
}

func (m *model) projectCell(cell, guide string, skipped int, path connector, style lipgloss.Style, focused bool) string {
	if guide == "" {
		return m.highlightMatch(cell, style, focused)
	}

	prefix, depth := guide, path.depth
	if skipped > 0 || !strings.HasPrefix(cell, guide) {
		width := ansi.StringWidth(guide)
		if width <= skipped {
			return m.highlightMatch(cell, style, focused)
		}
		// A scrolled or abbreviated label replaces the skipped columns with ‹ or ….
		if skipped > 0 {
			width -= skipped - 1
			depth -= skipped - 1
		}
		prefix = ansi.Cut(cell, 0, width)
	}
	label := m.highlightMatch(strings.TrimPrefix(cell, prefix), style, focused)
	muted := m.settings.palette.menu.Faint(true).Background(style.GetBackground())
	if !path.active || path.depth < skipped {
		return muted.Render(prefix) + label
	}
	chars := []rune(prefix)
	if depth >= len(chars) || !strings.ContainsRune("│├└", chars[depth]) {
		return muted.Render(prefix) + label
	}
	end := depth + 1
	if path.elbow {
		// The highlighted path turns here even when the folder has more siblings.
		chars[depth] = '└'
		if end < len(chars) && chars[end] == '─' {
			end++
		}
	}
	accent := m.settings.palette.accent.Background(style.GetBackground())
	return muted.Render(string(chars[:depth])) + accent.Render(string(chars[depth:end])) + muted.Render(string(chars[end:])) + label
}
