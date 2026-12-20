package tui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func (m model) searchWindow() bool {
	return m.mode == "command" || m.mode == "actions" || m.mode == "help"
}

func (m model) choices() []suggestion {
	query := strings.ToLower(strings.TrimSpace(m.input.Value()))
	var rows []entry
	if m.mode == "help" {
		rows = m.keyEntries()
	} else {
		m.mode = ""
		actions := m.contextActions()
		if hasProjects(m.view) {
			actions = append(actions, shortcut{"a", "Repository actions"}, shortcut{"s", "Sort by"}, shortcut{"v", "Toggle preview"}, shortcut{"V", "Select range"}, shortcut{"Ctrl+A", "Select all filtered projects"}, shortcut{"/", "Search projects"}, shortcut{"r", "Refresh catalog"})
			if len(m.undo) > 0 {
				actions = append(actions, shortcut{"u", "Undo hide"})
			}
			if m.view != "hidden" {
				actions = append(actions, shortcut{"H", "Toggle archived projects"})
			}
			if m.tree {
				actions = append(actions, shortcut{"Tab", "Show list"}, shortcut{"z", "Collapse all"}, shortcut{"Z", "Expand all"})
			} else {
				actions = append(actions, shortcut{"Tab", "Show tree"})
			}
			if r := m.current().row; r != nil && r.Web != "" {
				actions = append(actions, shortcut{"b", "Open browser"})
			}
		}
		seen := map[string]bool{}
		for _, a := range actions {
			if seen[a.key] || len(a.key) > 1 && strings.Contains(a.key, "/") {
				continue
			}
			seen[a.key] = true
			rows = append(rows, entry{id: "action:" + a.key, cells: []string{a.key, m.tr(a.description)}})
		}
		rows = append(rows, m.commandEntries("")...)
	}
	var options []suggestion
	for _, row := range rows {
		if row.section && query != "" {
			continue
		}
		if !strings.Contains(strings.ToLower(strings.Join(row.cells, " ")), query) {
			continue
		}
		value := row.cells[len(row.cells)-1]
		if row.command != "" {
			value = ":" + row.command
		}
		options = append(options, suggestion{entry: row, value: value, caret: utf8.RuneCountInString(value)})
	}
	return options
}

func (m *model) executeChoice(mode string) tea.Cmd {
	if mode == "actions" && (m.current().id != m.actionTarget || m.actionCount != len(m.selected)) {
		m.notify(m.tr("Selection changed. Reopen actions to review."), false)
		return nil
	}
	m.mode = mode
	choice, ok := m.currentSuggestion(m.choices())
	m.mode = ""
	if !ok {
		return nil
	}
	if choice.command != "" {
		return m.command(choice.command)
	}
	if mode == "help" {
		return nil
	}
	key := choice.cells[0]
	if typ, ok := map[string]tea.KeyType{"Tab": tea.KeyTab, "Space": tea.KeySpace, "Enter": tea.KeyEnter, "Esc": tea.KeyEsc, "Ctrl+A": tea.KeyCtrlA}[key]; ok {
		return m.key(tea.KeyMsg{Type: typ})
	}
	return m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
}

// Slice by terminal cells. Cutting a wide glyph at a panel edge can leave a blank cell.
func overlay(lines, box []string, x, y, width int) {
	for i, row := range box {
		line := lines[i+y]
		left := ansi.Cut(line, 0, x)
		end := x + ansi.StringWidth(row)
		right := ansi.Cut(line, end, width)
		if ansi.StringWidth(right) > width-end {
			right = ansi.Cut(line, end+1, width)
		}
		gap := max(0, width-end-ansi.StringWidth(right))
		lines[i+y] = left + strings.Repeat(" ", max(0, x-ansi.StringWidth(left))) + row + strings.Repeat(" ", gap) + right
	}
}

func (m model) menuLayout(available int) (int, int) {
	w, h := min(m.width-2, 76), min(available, 17)
	if m.popup.view != "" {
		h = min(h, len(m.menuItems())+3)
	} else if fields := settingPages[m.popup.page].fields; fields != nil {
		h = min(available, max(11, len(fields)+5))
	}
	return w, h
}

func (m model) overlays(lines []string) {
	p := m.settings.palette
	if m.dialog.centered() || m.searchWindow() || m.popup != nil {
		for i, line := range lines {
			lines[i] = p.menu.Faint(true).Render(ansi.Strip(line))
		}
	}
	if m.dialog != nil && m.dialog.placement != nil {
		box, _ := m.placementBox()
		overlay(lines, box, (m.width-ansi.StringWidth(box[0]))/2, (len(lines)-len(box))/2, m.width)
		return
	}
	if m.dialog != nil && (m.dialog.kind == "actions-menu" || m.dialog.kind == "sort") {
		m.actionOverlay(lines)
		return
	}
	if m.dialog != nil && m.dialog.kind == "branches" {
		m.branchOverlay(lines)
		return
	}
	if m.dialog != nil && m.dialog.kind == "batch" {
		m.batchOverlay(lines)
		return
	}
	if m.dialog != nil && (m.dialog.kind == "pull" || m.dialog.kind == "delete") {
		m.confirmationOverlay(lines)
		return
	}
	if m.searchWindow() || m.popup != nil {
		var w, h int
		right := ""
		title := m.tr("Command")
		var rows []string
		if m.popup != nil {
			w, h = m.menuLayout(len(lines))
			title, rows = m.menuLines(w-2, h-2)
		} else {
			if m.mode == "help" {
				title = m.tr("Help · Keyboard shortcuts")
			}
			if m.mode == "actions" {
				title = m.tr("Command · Actions")
				if n := len(m.selected); n > 0 {
					title += m.trf(" · %d selected", n)
				}
			}
			if query := strings.TrimSpace(m.input.Value()); query != "" {
				title += " · " + clean(query)
			}
			items := m.suggestions()
			w, h, rows, right = m.suggestionLayout(items, len(lines))
		}
		box := renderPanel(p.highlight.Render(" "+title+" "), right, rows, w, h, p.promptCommandBorder, p.body)
		overlay(lines, box, (m.width-w)/2, (len(lines)-h)/2, m.width)
		return
	}
	if m.toast != nil && m.mode == "" && m.dialog == nil {
		n := m.toast
		style := p.highlight
		if n.failed {
			style = p.failure
		}
		w := min(m.width, max(28, min(74, ansi.StringWidth(clean(n.text))+4)))
		suffix := ""
		if n.failed && m.focus == 1 {
			suffix = " Enter " + m.tr("details") + " | Esc "
		}
		// Keep the target and outcome readable even for deeply nested names.
		bottom := m.geometry().catalogHeight
		if m.zoom {
			bottom = len(lines)
		}
		text := clean(n.text)
		if i := strings.LastIndex(text, " · "); i > 0 && ansi.StringWidth(text) > w-4 && ansi.StringWidth(text[i+len(" · "):]) <= w-4 {
			text = text[:i] + "\n" + text[i+len(" · "):]
		}
		parts := strings.Split(ansi.Hardwrap(text, w-4, true), "\n")
		var body []string
		limit := min(3, bottom-2)
		for i, part := range parts[:min(limit, len(parts))] {
			if i == limit-1 && len(parts) > limit {
				part = clipped(part, w-5) + "…"
			}
			body = append(body, p.body.Render(" "+pad(part, w-4)+" "))
		}
		box := renderPanel(style.Render(" "+m.tr(n.kind())+" "), style.Render(suffix), body, w, len(body)+2, style, p.body)
		overlay(lines, box, m.width-w, bottom-len(box), m.width)
	}
}

func (m model) confirmationLayout() (int, int, []string) {
	width := min(86, m.width-2)
	var lines []string
	for _, field := range m.dialog.lines {
		for _, line := range strings.Split(field, "\n") {
			lines = append(lines, strings.Split(ansi.Hardwrap(clean(line), max(1, width-4), true), "\n")...)
		}
	}
	height := min(m.height-footerHeight, len(lines)+4)
	return width, height, lines
}

func (m model) confirmationOverlay(screen []string) {
	p, d := m.settings.palette, m.dialog
	w, h, content := m.confirmationLayout()
	start := min(d.offset, max(0, len(content)-h+3))
	var rows []string
	for _, line := range content[start:min(len(content), start+h-3)] {
		rows = append(rows, p.body.Render(" "+pad(line, w-4)+" "))
	}
	for len(rows) < h-3 {
		rows = append(rows, "")
	}
	accent := p.highlight
	if d.kind == "delete" {
		accent = p.failure
	}
	label := operationName(d.kind)
	if d.gitAction == "forget" {
		label = "Forget"
	}
	choices := []string{" " + m.tr(label) + " ", " " + m.tr("Cancel") + " "}
	for i, choice := range choices {
		style := p.menu
		if d.cursor == i {
			style = p.cursor
		}
		choices[i] = style.Render(choice)
	}
	buttons := strings.Join(choices, "  ")
	rows = append(rows, strings.Repeat(" ", max(0, (w-2-ansi.StringWidth(buttons))/2))+buttons)
	right := ""
	if len(content) > h-3 {
		right = fmt.Sprintf(" %d/%d ", start+h-3, len(content))
	}
	box := renderPanel(accent.Render(" "+d.title+" "), p.menu.Render(right), rows, w, h, p.promptCommandBorder, p.body)
	m.scrollbar(box, 1, h-3, len(content), start)
	overlay(screen, box, (m.width-w)/2, min(len(screen)-h, (m.height-h)/2), m.width)
}

// Grow to the available height before splitting long menus into columns.
// Page through the remaining items on small terminals and with many aliases.
type suggestionGrid struct{ width, height, cols, start, index, keyWidth, count int }

func (m model) suggestionGrid(items []suggestion, available int) suggestionGrid {
	maxWidth := m.width - 2
	width := min(maxWidth, 76)
	capacity := max(1, available-2)
	if len(items) == 0 {
		return suggestionGrid{width: width, height: 1, cols: 1}
	}
	count, index, keyWidth := 0, 0, 8
	for i, item := range items {
		if item.section {
			continue
		}
		keyWidth = max(keyWidth, ansi.StringWidth(clean(item.cells[0])))
		if count == m.suggestionCursor {
			index = i
		}
		count++
	}
	if m.suggestionCursor >= count {
		index = len(items) - 1
	}
	cols := 1
	minCol := 36
	if m.mode == "help" {
		minCol = 63
	}
	if len(items) > capacity && maxWidth >= 2*minCol+3 {
		cols = 2
		width = min(maxWidth, 2*minCol+23)
	}
	height := min(capacity, (len(items)+cols-1)/cols)
	span := height * cols
	start := index / span * span
	return suggestionGrid{width, height, cols, start, index, keyWidth, count}
}

func (m model) suggestionLayout(items []suggestion, available int) (int, int, []string, string) {
	p := m.settings.palette
	g := m.suggestionGrid(items, available)
	if len(items) == 0 {
		return g.width, 3, []string{p.menu.Render("  " + m.tr("No matching entries"))}, ""
	}
	width, height, cols, start, index, keyWidth, count := g.width, g.height, g.cols, g.start, g.index, g.keyWidth, g.count
	span := height * cols
	right := ""
	if span < len(items) {
		right = p.menu.Render(fmt.Sprintf(" %d/%d ", min(count, m.suggestionCursor+1), count))
	}
	cellWidth := (width - 2 - (cols - 1)) / cols
	keyWidth = min(keyWidth, max(6, cellWidth-5))
	rows := make([]string, height)
	for col := 0; col < cols; col++ {
		for y := range rows {
			if col > 0 {
				rows[y] += p.menu.Render("│")
			}
			i := start + y + col*height
			if i >= len(items) {
				continue
			}
			item := items[i]
			if item.section {
				rows[y] += m.sectionLine(item.cells[0], cellWidth, false)
				continue
			}
			mark, style := "  ", p.help
			if i == index {
				mark, style = "› ", p.cursor
			}
			line := mark + pad(item.cells[0], keyWidth) + " " + item.cells[1]
			rows[y] += style.Render(pad(line, cellWidth))
		}
	}
	return width, height + 2, rows, right
}
