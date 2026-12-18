package tui

import (
	"fmt"
	"slices"

	"gitmate/internal/domain"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type actionItem struct {
	key, name string
	count     int // negative for actions without a count
}

func (m model) repositoryActions() []actionItem {
	n := len(m.selected)
	verb := "Hide"
	if m.view == "hidden" {
		verb = "Restore"
	}
	pull := m.stats.ready["pull"]
	if n == 1 {
		pull = m.localSelected
	}
	var rows []actionItem
	group := func(name string) { rows = append(rows, actionItem{"", name, -2}) }
	add := func(key, label string, count int) { rows = append(rows, actionItem{key, label, count}) }
	local := m.localSelected
	if n > 0 {
		group("Repository")
		if local < n {
			add("c", "Clone", m.stats.ready["clone"])
		}
		if local > 0 {
			add("F", "Fetch", m.stats.ready["fetch"])
			add("p", "Pull", pull)
			add("s", "Sync", local)
			add("P", "Prune origin", local)
		}
		if count := local + m.stats.ready["missing"]; count > 0 {
			label := "Delete local folders"
			if local == 0 {
				label = "Forget missing checkouts"
			}
			add("d", label, count)
		}
		if local > 0 {
			group("Branches")
			add("m", "Switch to default branch", local)
			add("b", "Switch branch", local)
			up := m.stats.ready["upstream"]
			if n == 1 {
				up = 1
			}
			add("u", "Set upstream", up)
			add("D", "Clean merged branches", local)
		}
		group("Organization")
		add("a", "Assign a category", n)
		add("h", verb, n)
		if local > 0 {
			add("Y", "Copy paths", local)
		}
	}
	if r := m.current().row; r != nil && (r.Repo.Present || r.Web != "") {
		group("Current project")
		if r.Web != "" {
			add("B", "Browser", -1)
		}
		if r.Repo.Present {
			add("l", "Lazygit", -1)
			add("e", "Editor", -1)
			add("t", "Terminal", -1)
			add("o", "File manager", -1)
			add("y", "Copy path", -1)
		}
	}
	group("Selection")
	if n > 0 {
		add("C", "Clear selection", n)
	} else {
		add(" ", "Select", -1)
	}
	return rows
}

func (m *model) openActions() {
	items := m.repositoryActions()
	i := slices.IndexFunc(items, func(item actionItem) bool { return item.key != "" && item.count != 0 })
	m.dialog = &dialog{kind: "actions-menu", title: m.tr("Actions") + " · " + m.trf("Selected: %d", len(m.selected)), actions: items, keys: m.keys(), targetID: m.current().id, cursor: max(0, i)}
}

var sortFields = []string{"Project", "Source", "Category", "State", "Branch", "Commits behind", "Last fetch", "Last activity", "Visibility", "Local path"}

func (m *model) openSort() {
	d := &dialog{kind: "sort", title: m.tr("Sort by"), cursor: m.sortBy}
	for i, field := range sortFields {
		name := m.tr(field)
		if i == m.sortBy {
			if m.reverse {
				name += " ↓"
			} else {
				name += " ↑"
			}
		}
		d.actions = append(d.actions, actionItem{name: name, count: -1})
	}
	m.dialog = d
}

func (d *dialog) centered() bool {
	return d != nil && (d.kind == "branches" || d.kind == "pull" || d.kind == "delete" || d.kind == "batch" || d.kind == "actions-menu" || d.kind == "sort")
}

func (m *model) actionKey(key string) tea.Cmd {
	d := m.dialog
	if key == "up" || key == "down" || key == "k" || key == "j" || key == "home" || key == "end" || key == "pgdown" || key == "pgup" {
		next := moveOffset(key, d.cursor, len(d.actions), 1)
		if d.kind != "sort" && d.actions[next].key == "" {
			if next == 0 || next > d.cursor {
				next++
			} else {
				next--
			}
		}
		d.cursor = next
		return nil
	}
	if d.kind == "sort" {
		if key == "enter" || key == " " {
			if m.sortBy == d.cursor {
				m.reverse = !m.reverse
			} else {
				m.sortBy = d.cursor
				m.reverse = d.cursor >= 5 && d.cursor <= 7
			}
			m.dialog = nil
			m.rebuild()
		}
		return nil
	}
	if key == "b" && m.localSelected == 0 {
		key = "B"
	}
	if key != "enter" {
		index := slices.IndexFunc(d.actions, func(item actionItem) bool { return item.key == key })
		if index < 0 {
			return nil
		}
		d.cursor = index
	}
	item := d.actions[d.cursor]
	if item.count == 0 {
		return nil
	}
	if d.targetID != m.current().id || len(d.keys) != len(m.selected) || slices.ContainsFunc(d.keys, func(k domain.Key) bool { return !m.selected[k] || m.row(k) == nil }) || !slices.Equal(d.actions, m.repositoryActions()) {
		m.openActions()
		return nil
	}
	m.dialog = nil
	switch item.key {
	case "m", "b", "u", "s", "P", "D":
		return m.startBranches(map[string]string{"m": "default", "b": "switch", "u": "upstream", "s": "sync", "P": "prune", "D": "clean"}[item.key])
	case "a":
		item.key = "m"
	case "B":
		item.key = "b"
	case " ":
		m.toggleEntry(m.current(), true)
		return nil
	case "Y":
		core := m.core
		var local []domain.Key
		for _, k := range d.keys {
			if m.row(k).Repo.Present {
				local = append(local, k)
			}
		}
		return func() tea.Msg {
			return resultMsg{clearKeys: d.keys, notice: "Local paths copied", err: core.CopyPaths(local)}
		}
	}
	if item.key == "C" {
		clear(m.selected)
		m.mouseAnchor = ""
		m.selectionChanged()
		return nil
	}
	return m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(item.key)})
}

func (m model) actionOverlay(screen []string) {
	d, p := m.dialog, m.settings.palette
	w, h := min(56, m.width-2), min(len(d.actions)+2, len(screen))
	start := max(0, d.cursor-h+3)
	var rows []string
	for i := start; i < min(start+h-2, len(d.actions)); i++ {
		item := d.actions[i]
		name := item.name
		if d.kind != "sort" {
			if item.key == "" {
				rows = append(rows, p.highlight.Bold(true).Render(" "+pad(m.tr(name), w-4)))
				continue
			}
			key := item.key
			if key == " " {
				key = "Space"
			}
			name = "  " + pad(key, 6) + m.tr(name)
		}
		count := ""
		if item.count >= 0 {
			count = fmt.Sprintf(" (%d)", item.count)
		}
		style := p.body
		if item.key == "u" && m.stats.ready["upstream"] > 0 {
			style = p.warning
		}
		if i == d.cursor {
			style = p.cursor
		}
		if item.count == 0 {
			style = style.Faint(true)
		}
		rows = append(rows, style.Render(" "+pad(name, w-4-ansi.StringWidth(count))+count+" "))
	}
	box := renderPanel(p.highlight.Render(" "+d.title+" "), "", rows, w, h, p.promptCommandBorder, p.body)
	overlay(screen, box, (m.width-w)/2, (len(screen)-h)/2, m.width)
}
