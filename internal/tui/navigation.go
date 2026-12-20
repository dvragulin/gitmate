package tui

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gitmate/internal/config"
	"gitmate/internal/domain"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type tabKey struct {
	view, space string
	tree        bool
}
type navigation struct {
	cursor, horizontal     int
	view, space, id, query string
	tree                   bool
	offset                 int
}

func (m model) navigation() navigation {
	return navigation{cursor: m.cursor, horizontal: m.horizontal, view: m.view, space: m.space, id: m.current().id, query: m.query, tree: m.tree, offset: m.offset}
}

func (m *model) restoreNavigation(nav navigation) {
	m.view, m.space, m.tree = nav.view, nav.space, nav.tree
	m.rebuild()
	m.offset, m.horizontal = nav.offset, nav.horizontal
	m.focusEntry(nav.id)
}

func (m *model) focusEntry(id string) {
	if index := slices.IndexFunc(m.entries, func(e entry) bool { return e.id == id }); index >= 0 {
		m.cursor = index
	}
	m.ensureVisible()
}

type uiState struct {
	Layout panelLayout

	History   []string
	Collapsed []string
}

func (m *model) loadState() {
	if m.settings.dir == "" {
		return
	}
	var state uiState
	err := config.ReadYAML(filepath.Join(m.settings.dir, "ui-state.yaml"), &state)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		m.stateError = err
		m.notice = err.Error()
		return
	}
	for _, id := range state.Collapsed {
		m.collapsed[id] = true
	}
	m.history = state.History
	m.layout = state.Layout
}

// SaveState runs on clean shutdown, while the application's directory lock is held.
func (m model) SaveState() error {
	if m.settings.dir == "" || m.stateError != nil {
		return nil
	}
	state := uiState{History: m.history, Collapsed: sortedKeys(m.collapsed), Layout: m.layout}
	return config.WriteYAML(filepath.Join(m.settings.dir, "ui-state.yaml"), state)
}

func (m model) treeState() map[string]bool {
	if m.filteredCollapsed != nil {
		return m.filteredCollapsed
	}
	return m.collapsed
}

func (m model) isCollapsed(id string) bool { return m.treeState()[id] }

func (m *model) setCollapsed(id string, collapsed bool) {
	if collapsed {
		m.treeState()[id] = true
	} else {
		delete(m.treeState(), id)
	}
}

func (m *model) treeKey(key string) {
	current := m.current()
	switch key {
	case "shift+left", "shift+right":
		if !current.tree {
			return
		}
		collapse := key == "shift+left"
		changed := false
		// Compare rendered parents, including compact folder chains.
		for _, e := range m.entries {
			if e.tree && e.parent == current.parent && m.isCollapsed(e.id) != collapse {
				m.setCollapsed(e.id, collapse)
				changed = true
			}
		}
		if !changed {
			if collapse && current.parentIndex >= 0 {
				m.cursor = current.parentIndex
				m.ensureVisible()
			}
			return
		}
	case "left":
		if !current.tree || m.isCollapsed(current.id) {
			m.focusEntry(current.parent)
			return
		}
		m.setCollapsed(current.id, true)
	case "right":
		if !current.tree {
			return
		}
		if !m.isCollapsed(current.id) {
			m.move(1)
			return
		}
		m.setCollapsed(current.id, false)
	case "z":
		for _, r := range m.treeProjects {
			id := m.view
			for _, part := range m.projectFolders(r) {
				id += "/" + part
				m.setCollapsed(id, true)
			}
		}
		id := current.parent
		if id == m.view {
			id = current.id
		}
		m.rebuild()
		root, _, _ := strings.Cut(strings.TrimPrefix(id, m.view+"/"), "/")
		m.focusEntry(m.view + "/" + root)
		return
	case "Z":
		for id := range m.treeState() {
			if strings.HasPrefix(id, m.view+"/") {
				m.setCollapsed(id, false)
			}
		}
	}
	m.rebuild()
}

func (m *model) selectionChanged() {
	if m.view == "selected" {
		m.rebuild()
		return
	}
	m.countOutside()
}

func (m *model) countOutside() {
	m.updateSelectionStats()
	if m.tabCounts != nil {
		m.tabCounts["selected"] = len(m.selected)
	}
}

func (m *model) hideSelected() tea.Cmd {
	keys := m.keys()
	if len(keys) == 0 {
		m.notice = "Select projects with Space first"
		return nil
	}
	hide := m.view != "hidden"
	if m.selectedOutside == 0 {
		return m.changeProjects(keys, hide)
	}
	verb := "Hide"
	if !hide {
		verb = "Restore"
	}
	lines := []string{m.trf("%d selected outside this view. Review all targets below.", m.selectedOutside)}
	for _, k := range keys {
		lines = append(lines, m.row(k).SourceName()+"  "+m.row(k).NamespacePath)
	}
	m.confirm(m.trf("%s %d projects?", m.tr(verb), len(keys)), lines, m.projectChange(keys, hide))
	m.dialog.visibility = true
	return nil
}

func (m *model) changeProjects(keys []domain.Key, hide bool) tea.Cmd {
	m.waitLabel = "Saving visibility"
	m.busy = true
	return m.projectChange(keys, hide)
}

func (m *model) projectChange(keys []domain.Key, hide bool) tea.Cmd {
	restored, hidden := m.trf("Projects restored: %d", len(keys)), m.trf("Projects hidden: %d · u undo", len(keys))
	return func() tea.Msg {
		state, err := m.core.SetProjectsHidden(keys, hide)
		msg := visibilityMsg{state: state, err: err, projects: true, notice: restored}
		if hide {
			msg.undo = keys
			msg.notice = hidden
		}
		return msg
	}
}

func (m *model) panelKey(key string) tea.Cmd {
	if m.focus == 4 && slices.Contains([]string{"[", "]", "up", "down", "j", "k", "g", "G", "home", "end", "pgdown", "pgup", "enter", "r", "x"}, key) {
		return m.progressKey(key)
	}
	switch key {
	case "0":
		m.layout = panelLayout{}
		m.zoom = false
		m.compact = false
		m.focus = 1
	case "1", "2", "3", "4":
		m.focusPanel(int(key[0] - '0'))
	case "+":
		m.zoom = !m.zoom
		if m.focus != 1 && m.geometry().dashboardHeight == 0 {
			m.focus = 1
		}
		m.panelOffset = 0
	case "-":
		if m.focus >= 2 && m.focus <= 4 {
			m.layout.Hidden[m.focus] = true
		} else {
			m.compact = !m.compact
		}
		m.zoom = false
		m.focus = 1
		m.lastPanel = 0
	case "esc":
		m.focus = 1
		m.zoom = false
		m.panelOffset = 0
	default:
		width, height := m.panelSize(m.focus)
		_, rows := m.panelContent(m.focus, width, height)
		m.panelOffset = moveOffset(key, m.panelOffset, len(rows), height-2)
	}
	m.ensureVisible()
	return nil
}

type foldMsg int

type rangeSelection struct {
	anchor string
	base   map[domain.Key]bool
}

func (m *model) toggleVisual() {
	if m.visual != nil {
		m.visual = nil
		return
	}
	if !hasProjects(m.view) || len(m.entries) == 0 {
		return
	}
	m.visual = &rangeSelection{anchor: m.current().id, base: maps.Clone(m.selected)}
	m.selectRange(m.visual)
}

func (m *model) selectRange(selection *rangeSelection) {
	anchor := slices.IndexFunc(m.entries, func(e entry) bool { return e.id == selection.anchor })
	if anchor < 0 || len(m.entries) == 0 {
		m.visual = nil
		return
	}
	m.selected = maps.Clone(selection.base)
	for k := range m.selected {
		if r := m.row(k); r == nil || !m.visibilityMatches(*r) {
			delete(m.selected, k)
		}
	}
	for _, e := range m.entries[min(anchor, m.cursor) : max(anchor, m.cursor)+1] {
		if e.row != nil {
			m.selected[e.row.Key] = true
		}
		if e.tree && m.isCollapsed(e.id) {
			for _, r := range m.treeProjects[e.groupStart:e.groupEnd] {
				m.selected[r.Key] = true
			}
		}
	}
	m.countOutside()
}

func (m *model) centerCursor() {
	height := m.bodyHeight()
	m.offset = max(0, min(m.cursor-height/2, len(m.entries)-height))
}

func (m *model) scrollRight() {
	if !hasProjects(m.view) {
		return
	}
	limit := 0
	for _, e := range m.entries {
		limit = max(limit, ansi.StringWidth(e.cells[0]))
	}
	if m.horizontal+8 < limit {
		m.horizontal += 8
	}
}

// Dialogs also accept Tab and Shift+Tab. In the catalog Tab toggles Tree/List.
func adjacentTab(current, count int, key string) int {
	if key == "[" || key == "shift+tab" {
		return (max(0, current) + count - 1) % count
	}
	return (current + 1) % count
}

func (m model) catalogTabs() []string {
	tabs := m.settings.ui.Tabs
	// Existing generated configs contain the old default explicitly.
	if slices.Equal(tabs, []string{"projects", "local", "remote", "dirty", "outdated"}) ||
		slices.Equal(tabs, []string{"projects", "local", "remote", "hidden", "outdated", "issues"}) {
		return config.Defaults().UI.Tabs
	}
	return tabs
}

func (m *model) cycleTab(key string) {
	tabs := m.catalogTabs()
	if len(tabs) == 0 {
		return
	}
	index := adjacentTab(slices.Index(tabs, m.view), len(tabs), key)
	m.selectTab(tabs[index])
}

func (m *model) selectTab(tab string) {
	if tab == m.view {
		return
	}
	tree := m.tree
	current := m.current()
	if current.tree {
		current.id = tab + strings.TrimPrefix(current.id, m.view)
	}
	m.switchView(tab, "", tree, current.id)
}
