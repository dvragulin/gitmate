package tui

import tea "github.com/charmbracelet/bubbletea"

// Clicks move the cursor only. Execution and destructive confirmations
// still require an explicit keyboard action.
func (m *model) modalMouse(msg tea.MouseMsg) tea.Cmd {
	if msg.Action != tea.MouseActionPress || m.height < 9 || m.width < 24 || m.busy {
		return nil
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		return m.key(tea.KeyMsg{Type: tea.KeyUp})
	case tea.MouseButtonWheelDown:
		return m.key(tea.KeyMsg{Type: tea.KeyDown})
	case tea.MouseButtonLeft:
	default:
		return nil
	}
	available := m.height - footerHeight
	point := func(w, h int) (int, int, bool) {
		x, y := msg.X-(m.width-w)/2-1, msg.Y-(available-h)/2-1
		return x, y, x >= 0 && x < w-2 && y >= 0 && y < h-2
	}
	if m.searchWindow() {
		items := m.suggestions()
		g := m.suggestionGrid(items, available)
		x, y, ok := point(g.width, g.height+2)
		if !ok {
			return nil
		}
		col := x / ((g.width-2-(g.cols-1))/g.cols + 1)
		i := g.start + y + col*g.height
		if i >= len(items) || items[i].section {
			return nil
		}
		m.suggestionCursor = 0
		for _, item := range items[:i] {
			if !item.section {
				m.suggestionCursor++
			}
		}
		m.suggestionMoved = true
		return nil
	}
	if o := m.popup; o != nil {
		w, h := m.menuLayout(available)
		_, y, ok := point(w, h)
		if !ok || m.mode != "" {
			return nil
		}
		room := h - 2
		if o.err != "" {
			room--
		}
		if o.view != "" {
			i := max(0, o.index-room+1) + y
			if i < len(m.menuItems()) {
				o.index = i
			}
			return nil
		}
		items, index, _ := m.settingsRows()
		room = max(1, room-2)
		i := max(0, index-room+1) + y - 1
		if y < 1 || y > room || i >= len(items) {
			return nil
		}
		if fields := settingPages[o.page].fields; fields != nil {
			o.index = fields[i]
		} else {
			o.index = i
		}
		return nil
	}
	d := m.dialog
	switch d.kind {
	case "sort", "actions-menu":
		w, h, start := m.actionLayout(available)
		_, y, ok := point(w, h)
		if i := start + y; ok && i < len(d.actions) && (d.kind == "sort" || d.actions[i].key != "") {
			d.cursor = i
		}
	case "branches":
		w, h := min(78, m.width-2), min(20, available)
		_, y, ok := point(w, h)
		if !ok {
			return nil
		}
		headers := 1
		if d.gitAction == "upstream" && h >= 7 {
			headers++
		}
		if (d.branches.search || d.branches.query != "") && h >= 6 {
			headers++
		}
		names, _ := d.branches.choices(d.tab == 1)
		i := max(0, d.cursor-(h-headers-2)+1) + y - headers
		if y >= headers && i < len(names) {
			d.cursor = i
		}
	case "assign-category":
		if i := msg.Y - 1 + d.offset; msg.Y > 0 && i < len(d.options) {
			d.cursor = i
		}
	case "pull", "delete":
		w, h, _ := m.confirmationLayout()
		y := min(available-h, (m.height-h)/2) + h - 2
		if msg.Y == y && msg.X > (m.width-w)/2 && msg.X < (m.width+w)/2-1 {
			d.cursor = 0
			if msg.X >= m.width/2 {
				d.cursor = 1
			}
		}
	}
	return nil
}
