package tui

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"gitmate/internal/domain"
)

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
}

func clipped(s string, width int) string {
	if width < 1 {
		return ""
	}
	return ansi.Truncate(s, width, "…")
}

func pad(s string, width int) string {
	s = clipped(clean(s), width)
	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}

func columnPad(key, text string, width int) string {
	if key != "GIT" && key != "INSTANCE" {
		return pad(text, width)
	}
	text = clipped(clean(text), width)
	return pad(strings.Repeat(" ", max(0, (width-ansi.StringWidth(text))/2))+text, width)
}

const footerHeight = 4

type geometry struct {
	catalogWidth, catalogHeight int
	dashboardHeight             int
}

func (m model) showSidePreview() bool {
	return m.side.open && hasProjects(m.view) && (m.dialog == nil || m.dialog.centered())
}

func (m model) geometry() geometry {
	height := max(4, m.height-footerHeight)
	dashboard := 0
	if height >= 8 && !m.zoom && !m.compact && len(m.bottomPanels()) > 0 {
		dashboard = min(9, max(3, height/3))
		if m.layout.Height > 0 {
			dashboard = max(3, min(height-5, m.layout.Height))
		}
	}
	width := m.width
	if m.showSidePreview() && width >= 86 && !m.zoom {
		width -= min(80, max(36, width*2/5))
	}
	return geometry{catalogWidth: width, catalogHeight: height - dashboard, dashboardHeight: dashboard}
}

// Bubble Tea asks for View after every mouse message. Reuse an identical frame
// only for motion within the current row. The next Update returns the real model.
type repeatedFrame struct{ *model }

func (r repeatedFrame) View() string { return *r.lastFrame }

// Keep the thumb on the border so it never consumes a table column.
func (m model) scrollbar(lines []string, top, visible, total, offset int) {
	if !m.settings.ui.ShowScrollbar || visible < 1 || total <= visible || top < 0 || top+visible > len(lines) {
		return
	}
	size := max(1, visible*visible/total)
	start := top + (visible-size)*min(max(offset, 0), total-visible)/(total-visible)
	for i := 0; i < size; i++ {
		glyph := "┃"
		if size >= 3 {
			if i == 0 {
				glyph = "╻"
			} else if i == size-1 {
				glyph = "╹"
			}
		}
		line := lines[start+i]
		lines[start+i] = ansi.Cut(line, 0, ansi.StringWidth(line)-1) + m.settings.palette.highlight.Bold(false).Render(glyph)
	}
}

func (m model) View() string {
	if m.width < 24 || m.height < 9 {
		return clipped(m.tr("GitMate · enlarge the terminal"), m.width) + m.logo.clear
	}
	g := m.geometry()
	var lines []string
	if m.zoom && (m.focus >= 2 && m.focus <= 4) {
		lines = m.dashboard(m.width, m.height-footerHeight)
	} else {
		lines = m.catalogPane(g)
		if g.catalogWidth < m.width {
			pane := m.previewLines(m.width-g.catalogWidth, g.catalogHeight)
			for i := range lines {
				lines[i] += pane[i]
			}
		} else if m.showSidePreview() && !m.zoom {
			lines = m.previewLines(m.width, g.catalogHeight)
		}
		if g.dashboardHeight > 0 {
			lines = append(lines, m.dashboard(m.width, g.dashboardHeight)...)
		}
	}
	m.overlays(lines)
	lines = append(lines, m.footer()...)
	output := strings.Join(lines, "\n")
	if m.settings.ui.SquareBorders {
		output = strings.NewReplacer("╭", "┌", "╮", "┐", "╰", "└", "╯", "┘").Replace(output)
	}
	if m.lastFrame != nil {
		*m.lastFrame = output
	}
	return output
}

func (m model) panelFrame(number int) lipgloss.Style {
	p := m.settings.palette
	if number == m.focus && m.mode == "" {
		return p.border.Foreground(p.highlight.GetForeground())
	}
	return p.border.Foreground(p.body.GetForeground())
}

func (m model) panel(number int, title string, body []string, width, height int) []string {
	frame := m.panelFrame(number)
	total, start := len(body), 0
	if m.focus == number {
		start = min(m.panelOffset, max(0, len(body)-height+2))
		body = body[start:]
	}
	label := frame.Bold(number == m.focus).Render(fmt.Sprintf(" [%d] %s ", number, title))
	box := renderPanel(label, "", body, width, height, frame, m.settings.palette.body)
	if m.focus == number {
		m.scrollbar(box, 1, height-2, total, start)
	}
	return box
}

func renderPanel(title, right string, body []string, width, height int, frame, fill lipgloss.Style) []string {
	border := frame.Render
	inside := width - 2
	right = clipped(right, max(0, inside-2))
	title = clipped(title, max(0, inside-1-ansi.StringWidth(right)))
	tail := max(0, inside-ansi.StringWidth(title)-ansi.StringWidth(right))
	lines := []string{border("╭") + title + border(strings.Repeat("─", tail)) + right + border("╮")}
	for i := 0; i < height-2; i++ {
		line := ""
		if i < len(body) {
			line = clipped(body[i], inside)
		}
		line += fill.Render(strings.Repeat(" ", max(0, inside-ansi.StringWidth(line))))
		lines = append(lines, border("│")+line+border("│"))
	}
	if height > 1 {
		lines = append(lines, border("╰"+strings.Repeat("─", inside)+"╯"))
	}
	return lines
}

func (m model) panelTitle(title string) string {
	return m.panelFrame(1).Bold(m.focus == 1).Render(" [1] " + title + " ")
}

func (m model) catalogTitle(width int) string {
	if m.dialog != nil && m.dialog.kind != "" && !m.dialog.centered() && m.mode == "" {
		if m.dialog.kind == "assign-root" {
			title, _ := m.rootTabs(width)
			return title
		}
		return m.panelTitle(m.tr(clean(m.dialog.title)))
	}
	if !hasProjects(m.view) {
		name := m.view
		for _, group := range commands {
			for _, item := range group.items {
				if item.name == m.view {
					name = item.description
				}
			}
		}
		return m.panelTitle(m.tr(name))
	}
	return m.tabTitle(width)
}

func (m model) catalogCount(width int) string {
	count := ""
	if hasProjects(m.view) && (m.mode == "" || m.mode == "filter") && (m.dialog == nil || m.dialog.centered()) {
		label := m.trf(" %d / %d projects ", m.projectCount, m.projectTotal)
		if width < 49 {
			label = fmt.Sprintf(" %d/%d ", m.projectCount, m.projectTotal)
		}
		if n := len(m.selected); n > 0 {
			selected := m.trf(" %d selected", n)
			if m.selectedOutside > 0 {
				selected += m.trf(" · %d outside view", m.selectedOutside)
			}
			if ansi.StringWidth(selected+label) > width-32 {
				selected = fmt.Sprintf(" ✓%d", n)
				if m.selectedOutside > 0 {
					selected += m.trf(" (%d out)", m.selectedOutside)
				}
			}
			if ansi.StringWidth(selected+label) > width-8 {
				label = selected + " "
			} else {
				label = selected + " ·" + label
			}
		}
		count = m.settings.palette.highlight.Render(label)
	}
	return count
}

func (m model) catalogPane(g geometry) []string {
	var body []string
	switch {
	case m.dialog != nil && m.dialog.kind != "" && !m.dialog.centered() && m.mode == "":
		body = m.renderDialog(g.catalogWidth-2, g.catalogHeight-2)
	default:
		body = m.renderTable(g.catalogWidth-2, g.catalogHeight-2)
	}
	count := m.catalogCount(g.catalogWidth)
	p := m.settings.palette
	frame := m.panelFrame(1)
	lines := renderPanel(m.catalogTitle(g.catalogWidth-3-ansi.StringWidth(count)), count, body, g.catalogWidth, g.catalogHeight, frame, p.body)
	if m.dialog == nil && m.mode != "command" {
		m.scrollbar(lines, 2, g.catalogHeight-3, len(m.entries), m.offset)
	}
	if len(m.entries) > 0 && m.dialog == nil && m.mode != "command" {
		pos := m.trf(" %d of %d ", m.cursor+1, len(m.entries))
		path := ""
		if m.tree {
			parent := m.current().parent
			if m.current().tree {
				parent = m.current().id
			}
			if parent != "" && parent != m.view {
				path = " " + clean(strings.TrimPrefix(parent, m.view+"/")) + " "
			}
		}
		if m.visual != nil {
			path = m.tr(" VISUAL ") + path
		}
		if m.horizontal > 0 {
			path = fmt.Sprintf(" ↔ %d ", m.horizontal) + path
		}
		path = clipped(path, max(0, g.catalogWidth-4-ansi.StringWidth(pos)))
		if gap := g.catalogWidth - ansi.StringWidth(path) - 3 - ansi.StringWidth(pos); gap > 0 {
			lines[len(lines)-1] = frame.Render("╰" + path + strings.Repeat("─", gap) + pos + "─╯")
		}
	}
	return lines
}

type column struct {
	key, label   string
	index, share int
}

func (m model) columns() []column {
	cols := m.configuredColumns()
	if hasProjects(m.view) && len(m.snapshot.Workspaces) == 1 {
		if i := indexColumn(cols, "WORKSPACE"); i >= 0 {
			cols = append(cols[:i:i], cols[i+1:]...)
			if len(cols) == 0 {
				return projectColumns[:1]
			}
		}
	}
	return cols
}
func (m model) configuredColumns() []column {
	var cols []column
	switch m.view {
	case "workspaces":
		cols = []column{{"WORKSPACE", "WORKSPACE", 0, 21}, {"PATH", "PATH", 3, 45}, {"PROJECTS", "PROJECTS", 1, 12}, {"LOCAL", "LOCAL", 2, 10}, {"STATUS", "State", 4, 12}}
	case "instances":
		cols = []column{{"INSTANCE", "SOURCE", 0, 19}, {"STATUS", "State", 1, 22}, {"LAST_SUCCESS", "LAST SUCCESS", 2, 24},
			{"URL", "URL", 3, 16}, {"ERROR", "ERROR", 4, 19}}
	case "queue":
		cols = []column{{"ID", "#", 0, 7}, {"KIND", "OPERATION", 1, 20}, {"PROJECT", "PROJECT", 2, 21}, {"STATUS", "State", 3, 18},
			{"CREATED", "CREATED", 4, 15}, {"DETAILS", "DETAILS", 5, 19}}
	case "notifications":
		return []column{{"TIME", "TIME", 0, 15}, {"KIND", "TYPE", 1, 14}, {"TEXT", "MESSAGE", 2, 71}}
	case "logs":
		return []column{{"LOG", "NEWEST FIRST", 0, 100}}
	case "help":
		return []column{{"KEY", "KEYS", 0, 35}, {"DESCRIPTION", "DESCRIPTION", 1, 65}}
	default:
		cols = projectColumns
	}
	custom := m.settings.views[m.view].Columns
	if len(custom) == 0 && hasProjects(m.view) {
		custom = m.settings.views["projects"].Columns
	}
	var picked []column
	for _, key := range custom {
		key = strings.ToUpper(strings.TrimSpace(key))
		if key == "STATE" {
			key = "STATUS"
		}
		if key == "SOURCE" {
			key = "INSTANCE"
		}
		if index := indexColumn(cols, key); index >= 0 && indexColumn(picked, key) < 0 {
			picked = append(picked, cols[index])
		}
	}
	if len(picked) > 0 {
		return picked
	}
	width := m.geometry().catalogWidth
	switch {
	case hasProjects(m.view) && width < 42:
		return cols[:1]
	case hasProjects(m.view) && width < 60:
		return []column{cols[0], cols[3]}
	case hasProjects(m.view) && width < 79:
		return []column{cols[0], cols[1], cols[3]}
	case hasProjects(m.view) && width < 96:
		return []column{cols[0], cols[5], cols[1], cols[3]}
	case hasProjects(m.view) && width < 110:
		return []column{cols[0], cols[5], cols[1], cols[2], cols[3]}
	case hasProjects(m.view):
		return []column{cols[0], cols[4], cols[5], cols[1], cols[2], cols[3]}
	case m.view == "queue" && width < 86:
		return cols[1:4]
	case m.view == "instances" && width < 82:
		return []column{cols[0], cols[1], cols[4]}
	}
	return cols
}

func indexColumn(cols []column, key string) int {
	for i, col := range cols {
		if col.key == key {
			return i
		}
	}
	return -1
}

func (m *model) ensureSortColumn() {
	if m.sortBy < 0 || m.sortBy >= len(projectColumns) {
		m.sortBy = 0
	}
}

func columnWidths(cols []column, width int) []int {
	sum := 0
	for _, col := range cols {
		sum += col.share
	}
	widths := make([]int, len(cols))
	for i, col := range cols {
		widths[i] = width * col.share / sum
	}
	// Keep the first field readable when rounding fractional columns.
	for _, current := range widths {
		width -= current
	}
	widths[0] += width
	return widths
}

func projectColumnWidths(cols []column, width int) []int {
	widths := make([]int, len(cols))
	remaining := width
	project := indexColumn(cols, "PROJECT")
	for i, col := range cols {
		switch col.key {
		case "INSTANCE":
			widths[i] = 9
		case "WORKSPACE":
			widths[i] = 15
		case "STATUS":
			widths[i] = 18
		case "BRANCH":
			widths[i] = 15
		case "GIT":
			widths[i] = 3
		case "ACTIVITY":
			widths[i] = 16
		case "FETCH":
			widths[i] = 11
		case "VISIBILITY":
			widths[i] = 10
		case "PATH":
			widths[i] = 26
		}
		remaining -= widths[i]
	}
	minProject := 0
	if project >= 0 {
		minProject = 16
	}
	// Preserve enough room for names when all columns are requested on a narrow terminal.
	for _, part := range []struct {
		key      string
		minWidth int
	}{{"BRANCH", 8}, {"GIT", 3}, {"STATUS", 10}, {"WORKSPACE", 10}, {"INSTANCE", 6}} {
		if remaining >= minProject {
			break
		}
		if i := indexColumn(cols, part.key); i >= 0 {
			delta := min(widths[i]-part.minWidth, minProject-remaining)
			widths[i] -= delta
			remaining += delta
		}
	}
	if remaining < minProject {
		return columnWidths(cols, width)
	}
	if project >= 0 {
		widths[project] = remaining
	}
	return widths
}

func tableGaps(cols []column, catalog bool) []string {
	gaps := make([]string, max(0, len(cols)-1))
	for i := range gaps {
		gaps[i] = " "
		if catalog {
			gaps[i] = "  "
		}
	}
	return gaps
}

func joinCells(cells, gaps []string) string {
	var row strings.Builder
	for i, cell := range cells {
		if i > 0 {
			row.WriteString(gaps[i-1])
		}
		row.WriteString(cell)
	}
	return row.String()
}

func (m model) renderTable(width, height int) []string {
	p := m.settings.palette
	cols := m.columns()
	catalog := hasProjects(m.view)
	gaps := tableGaps(cols, catalog)
	widths := m.tableWidths(cols, width)
	styledGaps := make([]string, len(gaps))
	for i, gap := range gaps {
		styledGaps[i] = p.border.Render(gap)
	}
	title := make([]string, 0, len(cols))
	for i, col := range cols {
		name := m.columnLabel(col.label)
		style := p.header
		if catalog && !m.tree && m.sortBy == col.index {
			arrow := " ↑"
			if m.reverse {
				arrow = " ↓"
			}
			name += arrow
			style = p.sorter
		}
		title = append(title, style.Render(columnPad(col.key, name, widths[i])))
	}
	headerGaps := styledGaps
	if catalog && m.settings.ui.EnableMouse {
		headerGaps = make([]string, len(gaps))
		for i := range gaps {
			headerGaps[i] = p.border.Faint(true).Render("╷ ")
		}
	}
	lines := []string{p.body.Render("   ") + joinCells(title, headerGaps)}
	path := m.treePath()
	for i := m.offset; i < min(m.offset+height-1, len(m.entries)); i++ {
		e := m.entries[i]
		active := i == m.cursor
		if e.section {
			lines = append(lines, m.sectionLine(e.cells[0], width, active))
			continue
		}
		focus, selection := " ", " "
		if active {
			focus = "›"
		}
		selected := e.row != nil && m.selected[e.row.Key]
		if e.tree {
			any, all := m.groupSelection(e)
			if all {
				selection = "✓"
			} else if any {
				selection = "◐"
			}
		}
		if selected {
			selection = "✓"
		}
		mark := focus + selection + " "
		success := e.row != nil && time.Now().Before(m.successUntil[e.row.Key])
		marker := func(style lipgloss.Style) string {
			if success {
				return style.Render(focus+selection) + style.Foreground(lipgloss.Color("#62C982")).Render("✓")
			}
			return style.Render(mark)
		}
		cells, skipped := m.rowCells(e, cols, widths)
		if active || selected {
			style := p.cursor
			if catalog {
				style = p.catalogCursor
				if e.tree && m.mouseCursor {
					// Keep the folder label color while the cursor crosses it.
					style = style.Foreground(p.highlight.GetForeground()).Bold(true)
				}
			}
			focused := active && e.row != nil
			if selected {
				style = p.selected
			}
			if focused {
				style = p.projectFocus.Background(p.catalogCursor.GetBackground())
				if selected {
					style = p.selected.Background(style.GetBackground()).Foreground(style.GetForeground()).Bold(true)
				}
			}
			if col := indexColumn(cols, "PROJECT"); catalog && (success || col >= 0 && (e.guide != "" || len(m.filter) > 0)) {
				var line strings.Builder
				line.WriteString(marker(style))
				for j, cell := range cells {
					if j > 0 {
						line.WriteString(style.Render(gaps[j-1]))
					}
					if j == col {
						line.WriteString(m.projectCell(cell, e.guide, skipped, path[i], style, focused))
					} else {
						line.WriteString(style.Render(cell))
					}
				}
				line.WriteString(style.Render(strings.Repeat(" ", max(0, width-ansi.StringWidth(line.String())))))
				lines = append(lines, line.String())
			} else {
				lines = append(lines, style.Render(pad(mark+joinCells(cells, gaps), width)))
			}
			continue
		}
		for j, cell := range cells {
			style := p.table
			switch {
			case e.tree:
				style = p.highlight.Bold(true)
			case m.view == "logs":
				style = p.logs
			case m.view == "help":
				style = p.help
			case catalog && cols[j].key == "PROJECT":
				style = p.table.Foreground(p.highlight.GetForeground())
				if e.row != nil && e.row.Archived {
					style = p.archived
				}
			case catalog && cols[j].key == "WORKSPACE":
				style = p.menu
			case catalog && cols[j].key != "PROJECT":
				style = p.body
			}
			if catalog && cols[j].key == "GIT" && !e.tree {
				cells[j] = p.gitCell(cell)
				continue
			}
			if cols[j].key == "STATUS" {
				style = p.statusStyle(e.cells[cols[j].index], style)
			}
			if cols[j].key == "ERROR" {
				style = p.failure
			}
			if catalog && cols[j].key == "PROJECT" {
				counter := ""
				if e.tree {
					if start := strings.LastIndex(cell, " ("); start >= 0 && strings.HasSuffix(cell, ")") {
						counter = p.menu.Bold(false).Render(cell[start:])
						cell = cell[:start]
					}
				}
				cells[j] = m.projectCell(cell, e.guide, skipped, path[i], style, false) + counter
			} else {
				cells[j] = style.Render(cell)
			}
		}
		lines = append(lines, marker(p.accent)+joinCells(cells, styledGaps))
	}
	if len(m.entries) == 0 && height > 1 {
		lines = append(lines, p.menu.Render(pad("  "+m.tr(m.emptyMessage()), width)))
	}
	return lines
}

func (p palette) statusStyle(status string, fallback lipgloss.Style) lipgloss.Style {
	status = strings.ToUpper(status)
	switch {
	case statusWarning(status):
		return p.failure
	case strings.Contains(status, "DELETING"), strings.Contains(status, "PULLING"), strings.Contains(status, "FETCHING"), strings.Contains(status, "CLONING"), strings.Contains(status, "QUEUED"), status == "PENDING", status == "RUNNING", status == "SYNCING":
		return p.running
	case strings.Contains(status, "*"):
		return p.dirty
	case strings.Contains(status, "↓"):
		return p.behind
	case strings.Contains(status, "ARCHIVED"):
		return p.archived
	case status == "SYNCED", status == "SUCCESS", status == "ONLINE":
		return p.highlight
	}
	return fallback
}

func statusWarning(status string) bool {
	for _, flag := range strings.Split(status, " · ") {
		switch flag {
		case "ERROR", "FAILED", "MISSING", "OFFLINE", "NO TOKEN", "INTERRUPTED":
			return true
		}
	}
	return false
}

func (m model) rowCells(e entry, cols []column, widths []int) ([]string, int) {
	skipped := 0
	cells := make([]string, len(cols))
	for i, col := range cols {
		word := ""
		if col.index < len(e.cells) {
			word = e.cells[col.index]
			if col.key == "GIT" && word == "⠋" {
				word = m.spinner()
			}
		}
		if col.key == "PROJECT" && (e.tree || e.row != nil) {
			word, skipped = m.projectLabel(e, word, widths[i])
		}
		if col.key == "STATUS" && !hasProjects(m.view) {
			word = m.stateLabel(titleCase(word))
		}
		if col.key == "INSTANCE" {
			word = m.sourceIcon(e) + word
		}
		if col.key == "BRANCH" && word != "" && word != "—" && m.settings.ui.Icons == "nerd" {
			word = " " + word
		}
		if e.tree && col.key == "PROJECT" {
			total := e.groupEnd - e.groupStart
			n := m.groupSelected(e)
			suffix := m.trf(" (%d · %d local)", total, e.localCount)
			if n > 0 {
				suffix = fmt.Sprintf(" ✓%d", n) + suffix
			}
			if ansi.StringWidth(suffix)+6 > widths[i] {
				suffix = fmt.Sprintf(" (%d)", total)
				if n > 0 {
					suffix = fmt.Sprintf(" ✓%d/%d", n, total)
				}
			}
			if room := widths[i] - ansi.StringWidth(suffix); room > 4 {
				word, skipped = m.projectLabel(e, e.cells[0], room)
				word = pad(word, room) + suffix
			}
		}
		if e.row != nil {
			switch {
			case col.key == "STATUS":
				word = compactProjectStatus(m.stateLabel(word), widths[i])
			}
		}
		if m.view == "queue" {
			if col.key == "KIND" {
				word = m.tr(operationName(word))
			}
			if col.key == "DETAILS" && e.activeOp {
				word = m.progressText(word)
			}
		}
		if m.view == "notifications" && col.key == "KIND" {
			word = m.tr(word)
		}
		cells[i] = columnPad(col.key, word, widths[i])
	}
	return cells, skipped
}

func compactProjectStatus(status string, width int) string {
	if ansi.StringWidth(status) <= width {
		return status
	}
	flags := strings.Split(status, " · ")
	for i, flag := range flags {
		if strings.EqualFold(flag, "ERROR") {
			copy(flags[1:i+1], flags[:i])
			flags[0] = flag
			break
		}
	}
	for n := len(flags) - 1; n > 0; n-- {
		line := fmt.Sprintf("%s +%d", strings.Join(flags[:n], " · "), len(flags)-n)
		if ansi.StringWidth(line) <= width {
			return line
		}
	}
	if len(flags) > 1 {
		suffix := fmt.Sprintf(" +%d", len(flags)-1)
		return clipped(flags[0], width-ansi.StringWidth(suffix)) + suffix
	}
	return clipped(status, width)
}

func compactProjectPath(path string, width int) string {
	slash := strings.LastIndexByte(path, '/')
	if slash < 0 || ansi.StringWidth(path) <= width {
		return path
	}
	name := path[slash+1:]
	budget := width - ansi.StringWidth(name) - 1
	if budget < 2 {
		return clipped(name, width)
	}
	return clipped(path[:slash], budget) + "/" + name
}

func (m model) sectionLine(title string, width int, selected bool) string {
	p := m.settings.palette
	style := p.highlight
	line := "  " + title
	if selected {
		style = p.cursor
		line = "› " + title
	}
	return style.Render(pad(line, width))
}

func (m model) emptyMessage() string {
	if hasProjects(m.view) && m.query != "" {
		return "No projects match this filter"
	}
	if m.view == "selected" {
		return "No selections · press Esc to return to the catalog"
	}
	if m.view == "queue" {
		return "No operations yet"
	}
	if m.view == "hidden" {
		return "No manually hidden projects"
	}
	if hasProjects(m.view) {
		for _, op := range m.snapshot.Operations {
			if op.Kind == "discovery" && (op.Status == domain.Pending || op.Status == domain.Running) {
				return "Running the first catalog sync…"
			}
		}
		if len(m.snapshot.Instances) == 0 {
			return "Add a repository source in config.yaml"
		}
		if len(m.snapshot.Rows) == 0 {
			for _, inst := range m.snapshot.Instances {
				if inst.Status == "OFFLINE" || inst.Status == "NO TOKEN" {
					return "Catalog empty · check :instances"
				}
			}
		}
		return "No projects in this view yet"
	}
	return "No entries"
}

func (m model) modalHeight() int { return max(1, m.geometry().catalogHeight-2) }

func (m *model) wrappedDialogLines() []string {
	lines := m.dialogLines()
	if len(m.dialog.options) > 0 {
		return lines
	}
	var result []string
	for _, line := range lines {
		result = append(result, strings.Split(ansi.Hardwrap(clean(line), max(1, m.geometry().catalogWidth-5), true), "\n")...)
	}
	return result
}

func (d *dialog) optionOffset(height int) int {
	offset := min(d.offset, max(0, len(d.options)-height))
	return max(0, min(offset, d.cursor), d.cursor-height+1)
}

func (m model) renderDialog(width, height int) []string {
	p := m.settings.palette
	d := m.dialog
	if d.kind == "assign-root" {
		if d.pathPreview {
			return m.renderPaths(width, height)
		}
		return m.renderRootChoices(width, height)
	}
	content := m.wrappedDialogLines()
	offset := min(d.offset, max(0, len(content)-height))
	if len(d.options) > 0 {
		offset = d.optionOffset(height)
	}
	var lines []string
	for i := offset; i < min(offset+height, len(content)); i++ {
		prefix, style := "  ", p.body
		if len(d.options) > 0 && i == d.cursor {
			prefix, style = "› ", p.cursor
		}
		lines = append(lines, style.Render(pad(prefix+content[i], width)))
	}
	return lines
}

func (m model) footer() []string {
	return append(m.promptPanel(), m.renderShortcuts(m.footerActions()))
}

// Keep the fast path short. The command palette still lists every action.
func (m model) footerActions() []shortcut {
	if m.popup != nil && m.mode == "" && m.popup.view == "" && settingPages[m.popup.page].fields == nil {
		return []shortcut{{"[ ]", "tab"}, {"↑/↓", "scroll"}, {"Esc", "back"}, {"Ctrl+S", "save"}}
	}
	if m.popup != nil && m.mode == "" && m.popup.view == "" && m.popup.page == 2 {
		return []shortcut{{"[ ]", "tab"}, {"←/→", "change"}, {"e", "custom"}, {"Ctrl+S", "save"}, {"Esc", "cancel"}}
	}
	if m.popup != nil && m.mode == "" && m.popup.view == "" {
		return m.contextActions()
	}
	if m.checkBranches != nil || m.checkDelete != nil || m.focus != 1 || m.dialog != nil || m.mode != "" || m.popup != nil || !hasProjects(m.view) {
		keys := m.contextActions()
		return keys[:min(len(keys), 3)]
	}
	e := m.current()
	if len(m.selected) > 0 {
		return m.selectionHints()
	}
	if e.tree {
		action, arrow := "collapse", "←"
		if m.isCollapsed(e.id) {
			action, arrow = "expand", "→"
		}
		return []shortcut{{"Space", "select group"}, {arrow, action}, {"Shift+←/→", "siblings"}}
	}
	if e.row == nil {
		return []shortcut{{"[ ]", "tab"}, {"/", "search"}, {":", "commands"}}
	}
	if len(m.undo) > 0 {
		return []shortcut{{"Space", "select"}, {"u", "undo hide"}}
	}
	if e.row.Repo.Present {
		return []shortcut{{"Space", "select"}, {"v", "preview"}, {"a", "actions"}}
	}
	return []shortcut{{"Space", "select"}, {"Enter", "details"}, {"a", "actions"}}
}

func (m model) promptPanel() []string {
	p := m.settings.palette
	title, prefix, frame := "Command", "> ", p.promptBorder
	var content, notice string
	switch m.mode {
	case "":
		label := ":" + m.view
		if m.space != "" {
			label += " " + m.space
		}
		if m.query != "" && hasProjects(m.view) {
			label += " / " + m.query
		}

		content = p.prompt.Render(clean(label))
		if status := m.statusNotice(); status != "" {
			content += p.menu.Render("  ·  " + clean(status))
		}
	case "actions":
		title = "Actions"
	case "help":
		title = "Search help"
	case "command":
		prefix, frame = ": ", p.promptCommandBorder
	case "filter":
		title, prefix = "Filter", "/ "
	case "color":
		title = "Color"
	case "terminal":
		title = "Terminal"
	case "editor":
		title = "Editor"
	case "workspace-path":
		title = "Workspace path"
	case "new-space":
		title = "New workspace"
	case "edit-workspace":
		title = "Edit workspace"
	}
	if m.mode != "" {
		input := m.input
		input.Prompt = prefix
		input.PromptStyle, input.TextStyle = p.prompt, p.prompt
		input.Cursor.TextStyle = p.prompt
		content = input.View()
		if m.mode == "filter" {
			if choice, ok := m.currentSuggestion(m.suggestions()); ok {
				notice = p.highlight.Render(" Tab " + clean(choice.cells[0]) + " ")
			}
		}
		if m.notice != "" && notice == "" {
			notice = p.warning.Render(" " + clean(m.tr(m.notice)) + " ")
		}
	}
	if m.mode == "" {
		if bar := m.waitingBar(time.Now(), m.width-5); bar != "" {
			content = bar
			title = "Progress"
		}
	}
	body := []string{p.prompt.Render(" ") + content}
	title = m.tr(title)
	notice = clipped(notice, max(0, m.width-ansi.StringWidth(title)-6))
	return renderPanel(frame.Bold(m.mode != "").Render(" "+title+" "), notice, body, m.width, 3, frame, p.prompt)
}

func (m model) statusNotice() string {
	if m.busy {
		if m.checkBranches != nil {
			return m.tr("Checking branches")
		}
		return m.tr("Checking…")
	}
	if m.notice != "" {
		return m.tr(m.notice)
	}
	if m.settings.warning != "" {
		return m.settings.warning
	}
	if m.geometry().dashboardHeight == 0 {
		if m.request.pending != "" {
			return m.request.pending
		}
		if op := m.primaryOperation(); op.ID != 0 && (activeJob(op) || time.Since(op.Finished) < 12*time.Second) {
			return m.progressLabel(op, max(20, m.width-23)) + " · 4 " + m.tr("progress")
		}
	}
	return ""
}

type shortcut struct{ key, description string }

func (m model) shortcutLayout(items []shortcut) (left, version string, showLogo bool) {
	help := "? " + m.tr("help")
	version = clipped(clean(m.version), max(3, m.width-ansi.StringWidth(help)-4))
	remaining := m.width - ansi.StringWidth(help) - ansi.StringWidth(version) - 3
	var labels []string
	for _, item := range items {
		label := item.key + " " + m.tr(item.description)
		if ansi.StringWidth(label)+3 <= remaining {
			labels = append(labels, label)
			remaining -= ansi.StringWidth(label) + 3
		}
	}
	labels = append(labels, help)
	// Only use space left after fitting the shortcuts and version.
	showLogo = m.logo.dark != "" && remaining >= logoColumns+1
	margin := 1
	if showLogo {
		margin += logoColumns + 1
	}
	left = pad(" "+strings.Join(labels, " | "), m.width-ansi.StringWidth(version)-margin)
	return left, version, showLogo
}

func (m model) renderShortcuts(items []shortcut) string {
	left, version, showLogo := m.shortcutLayout(items)
	p := m.settings.palette
	line := p.shortcuts.Render(left) + p.menu.Render(version+" ")
	if !showLogo {
		return line + m.logo.clear
	}
	return line + m.logoLink()
}

func (m model) contextActions() []shortcut {
	if m.checkDelete != nil || m.checkBranches != nil {
		return []shortcut{{"Esc", "cancel"}}
	}
	if m.popup != nil && m.mode == "" {
		if m.popup.view == "" && m.popup.index >= firstColorField && settingPages[m.popup.page].fields != nil {
			return []shortcut{{"[ ]", "tab"}, {"Enter", "change"}, {"r", "reset"}, {"Ctrl+S", "save"}, {"Esc", "cancel"}}
		}
		if m.popup.view == "" {
			return []shortcut{{"[ ]", "tab"}, {"Ctrl+S", "save"}, {"Esc", "cancel"}, {"←/→", "change"}, {"r", "reset"}}
		}
		return []shortcut{{"Ctrl+S", "save"}, {"Esc", "cancel"}, {"Space", "change"}, {"J/K", "move"}, {"r", "reset"}}
	}
	if m.focus == 5 && m.mode == "" {
		return []shortcut{{"[ ]", "tab"}, {"j/k", "scroll"}, {"Esc", "back"}, {"v", "close"}}
	}
	if m.mode != "" {
		switch m.mode {
		case "help":
			return []shortcut{{"Esc", "close"}, {"↑/↓", "navigate"}, {"PgUp/PgDn", "page"}, {"type", "search"}}
		case "command", "actions":
			return []shortcut{{"Enter", "open"}, {"Esc", "cancel"}, {"Tab", "complete"}, {"↑/↓", "navigate"}, {"PgUp/PgDn", "page"}}
		case "filter":
			keys := []shortcut{{"Enter", "apply"}, {"Esc", "cancel"}}
			if len(m.suggestions()) > 0 {
				keys = append(keys, shortcut{"Tab", "complete"}, shortcut{"↑/↓", "suggestion"})
			}
			return append(keys, shortcut{"Ctrl+P/N", "history"}, shortcut{"~", "fuzzy"})
		default:
			return []shortcut{{"Enter", "save"}, {"Esc", "cancel"}}
		}
	}
	if d := m.dialog; d != nil {
		switch d.kind {
		case "assign-root":
			if d.pathPreview {
				return []shortcut{{"[ ]", "tab"}, {"↑/↓", "scroll"}, {"Enter", "continue"}, {"Esc", "cancel"}}
			}
			return []shortcut{{"↑/↓", "select"}, {"[ ]", "preview"}, {"Enter", "continue"}, {"Esc", "cancel"}}
		case "branches":
			if d.gitAction == "upstream" {
				return []shortcut{{"/", "search"}, {"Enter", "continue"}, {"Esc", "cancel"}}
			}
			return []shortcut{{"[ ]", "tab"}, {"/", "search"}, {"Enter", "continue"}, {"Esc", "cancel"}}
		case "batch":
			if len(d.batch.ready) == 0 {
				return []shortcut{{"[ ]", "tab"}, {"↑/↓", "scroll"}, {"Esc", "close"}}
			}
			return []shortcut{{"[ ]", "tab"}, {"←/→", "choose"}, {"Enter", "confirm"}, {"Esc", "cancel"}}
		case "actions-menu":
			return []shortcut{{"/", "search"}, {"Enter", "apply"}, {"Esc", "cancel"}}
		case "sort":
			return []shortcut{{"↑/↓", "navigate"}, {"Enter", "apply"}, {"Esc", "cancel"}}
		case "pull", "delete":
			return []shortcut{{"←/→", "choose"}, {"Enter", "confirm"}, {"Esc", "cancel"}, {"j/k", "scroll"}}
		case "confirm":
			return []shortcut{{"Enter / y", "confirm"}, {"Esc", "cancel"}, {"j/k", "scroll"}}
		case "detail":
			return []shortcut{{"Esc", "close"}, {"j/k", "scroll"}}
		default:
			return []shortcut{{"Enter", "continue"}, {"Esc", "cancel"}, {"↑/↓", "select"}}
		}
	}
	if m.focus == 4 {
		return m.progressHints()
	}
	if m.focus != 1 {
		return []shortcut{{"Esc", "back"}, {"j/k", "scroll"}, {"+", "zoom"}, {"1/2/3/4", "focus"}}
	}
	active := m.current()
	var selectedActions []shortcut
	if hasProjects(m.view) && len(m.selected) > 0 {
		action := "hide selected"
		if m.view == "hidden" {
			action = "unhide selected"
		}
		selectedActions = append(selectedActions, shortcut{"h", action}, shortcut{"Esc", "clear"}, shortcut{"m", "workspace"})
		if m.localSelected > 0 {
			selectedActions = append(selectedActions, shortcut{"F", "fetch"}, shortcut{"p", "pull"}, shortcut{"d", "delete local"})
		}
		if m.localSelected == 0 && m.stats.ready["missing"] > 0 {
			selectedActions = append(selectedActions, shortcut{"d", "Forget missing checkouts"})
		}
		if m.localSelected < len(m.selected) {
			selectedActions = append(selectedActions, shortcut{"c", "clone"})
		}
		if !active.tree {
			if active.row != nil {
				selectedActions = append(selectedActions, shortcut{"Space", "select"})
			}
			return append(selectedActions, shortcut{"i", "invert"})
		}
	}
	switch {
	case m.view == "notifications":
		return []shortcut{{"Enter", "details"}, {"Esc", "back"}}
	case active.row != nil:
		r := active.row
		keys := []shortcut{{"Enter", "details"}, {"Space", "select"}}
		if r.Repo.Present {
			return append(keys, shortcut{"l", "Lazygit"}, shortcut{"e", "editor"}, shortcut{"t", "terminal"}, shortcut{"o", "files"}, shortcut{"y", "copy path"})
		}
		if r.Web != "" {
			keys = append(keys, shortcut{"b", "browser"})
		}
		return keys
	case active.tree:
		action := "collapse group"
		if m.isCollapsed(active.id) {
			action = "expand group"
		}
		keys := append(selectedActions, shortcut{"Enter", action})
		if active.groupStart != active.groupEnd {
			selectAction := "select group projects"
			if _, all := m.groupSelection(active); all {
				selectAction = "deselect group projects"
			}
			keys = append(keys, shortcut{"Space", selectAction})
		}
		return append(keys, shortcut{"←/→", "navigate"}, shortcut{"z/Z", "fold / expand"})
	case active.space != "":
		return []shortcut{{"Enter", "view projects"}, {"n", "create"}, {"e", "edit"}, {"s", "scan"}, {"D", "default"}, {"d", "remove"}}
	case active.operation > 0:
		keys := []shortcut{{"Enter", "operation details"}}
		if active.activeOp {
			keys = append(keys, shortcut{"x", "cancel"})
		}
		return keys
	case active.command != "":
		return []shortcut{{"Enter", "open view"}, {"j/k", "choose command"}}
	case m.view == "workspaces":
		return []shortcut{{"n", "create workspace"}}
	case hasProjects(m.view) || m.view == "instances":
		return []shortcut{{"r", "refresh catalog"}}
	default:
		return []shortcut{{"j/k", "scroll"}, {"Esc", "back to catalog"}}
	}
}

func (m model) tableWidths(cols []column, width int) []int {
	catalog := hasProjects(m.view)
	gaps := tableGaps(cols, catalog)
	available := width - 3
	if catalog {
		available--
	} // Keep a gutter at the right frame.
	for _, gap := range gaps {
		available -= ansi.StringWidth(gap)
	}
	available = max(1, available)
	var widths []int
	if catalog {
		widths = projectColumnWidths(cols, available)
		if i := indexColumn(cols, "GIT"); i >= 0 {
			target := m.gitWidth
			if m.sortBy == cols[i].index && !m.tree {
				target = max(target, 5)
			}
			if j := indexColumn(cols, "PROJECT"); j >= 0 {
				extra := min(max(0, target-widths[i]), max(0, widths[j]-12))
				widths[i] += extra
				widths[j] -= extra
			} else {
				spare := available
				for _, w := range widths {
					spare -= w
				}
				widths[i] = min(target, widths[i]+max(0, spare))
			}
		}
	} else {
		widths = columnWidths(cols, available)
	}

	if catalog {
		m.applyColumnWidths(cols, widths, available)
	}
	return widths
}
