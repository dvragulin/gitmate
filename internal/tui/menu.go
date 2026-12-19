package tui

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gitmate/internal/config"
	"gitmate/themes"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type optionMenu struct {
	original            Settings
	launchers           config.Launchers
	nav                 navigation
	compact             bool
	sortBy, index, page int
	view                string
	skins, order        []string
	enabled             map[string]bool
	err                 string
}

func (m *model) openMenu(name string) {
	o := &optionMenu{original: m.settings, launchers: m.launchers, nav: m.navigation(), compact: m.compact, sortBy: m.sortBy}
	m.popup = o
	if name == "columns" {
		o.view = m.view
		if !hasProjects(o.view) {
			o.view = "projects"
		}
		m.settings.views = maps.Clone(m.settings.views)
		if m.settings.views == nil {
			m.settings.views = map[string]viewSettings{}
		}
		o.setColumns(m.columns())
		return
	}
	o.index = settingPages[0].fields[0]
	o.skins = []string{"auto", "default"}
	builtins, _ := themes.Files.ReadDir(".")
	for _, item := range builtins {
		o.skins = append(o.skins, strings.TrimSuffix(item.Name(), ".yaml"))
	}
	dirs := []string{filepath.Join(m.settings.dir, "themes"), filepath.Join(m.settings.dir, "skins")}
	for _, root := range k9sDirs() {
		dirs = append(dirs, filepath.Join(root, "skins"))
	}
	for _, root := range dirs {
		items, _ := os.ReadDir(root)
		for _, item := range items {
			if name, ok := strings.CutSuffix(item.Name(), ".yaml"); ok && !item.IsDir() && !slices.Contains(o.skins, name) {
				o.skins = append(o.skins, name)
			}
		}
	}
	if skin := m.settings.ui.Skin; skin != "" && !slices.Contains(o.skins, skin) {
		o.skins = append(o.skins, skin)
	}
}

func (o *optionMenu) setColumns(cols []column) {
	o.order = nil
	o.enabled = map[string]bool{}
	for _, col := range cols {
		if indexColumn(projectColumns, col.key) >= 0 {
			o.order = append(o.order, col.key)
			o.enabled[col.key] = true
		}
	}
	for _, c := range projectColumns {
		if !o.enabled[c.key] {
			o.order = append(o.order, c.key)
		}
	}
}

func (o *optionMenu) columns() []string {
	var result []string
	for _, key := range o.order {
		if o.enabled[key] {
			if key == "STATUS" {
				key = "STATE"
			}
			result = append(result, key)
		}
	}
	return result
}

func (m *model) menuItems() []string {
	o := m.popup
	if o.view != "" {
		var rows []string
		for _, key := range o.order {
			label := m.columnLabel(projectColumns[indexColumn(projectColumns, key)].label)
			mark := "[ ] "
			if o.enabled[key] {
				mark = "[✓] "
			}
			rows = append(rows, mark+label)
		}
		return rows
	}
	ui := m.settings.ui
	choice := func(v bool, on, off string) string {
		if v {
			return on
		}
		return off
	}
	toggle := func(v bool) string { return m.tr(choice(v, "On", "Off")) }
	item := func(name, value string) string {
		return pad(m.tr(name), min(21, max(7, (m.width-7)*55/100))) + " " + value
	}
	skin := ui.Skin
	if skin != m.settings.theme && m.settings.theme != "" {
		skin += " (" + m.settings.theme + ")"
	}
	rows := []string{
		item("Skin", skin),
		item("Icons", m.tr(ui.Icons)),
		item("Borders", m.tr(choice(ui.SquareBorders, "Square", "Rounded"))),
		item("Tree guides", toggle(ui.TreeGuides)),
		item("Compact folders", toggle(ui.CompactFolders)),
		item("Default view", m.tr(choice(ui.DefaultTree, "Tree", "List"))),
		item("Scroll offset", fmt.Sprint(ui.ScrollOffset)),
		item("Live search", toggle(ui.LiveSearch)),
		item("Dashboard", toggle(ui.ShowDashboard)),
		item("Language", choice(ui.Language == "ru", "Русский", "English")),
		item("Terminal", launcherName(m.launchers.Terminal)),
		item("Editor", launcherName(m.launchers.Editor)),
		item("Mouse", toggle(ui.EnableMouse)),
		item("Confirm Fetch", toggle(ui.ConfirmFetch)),
		item("Highlight tree path", toggle(ui.HighlightTreePath)),
		item("Scrollbar", toggle(ui.ShowScrollbar)),
		item("Folder sizes", toggle(ui.GroupDiskUsage)),
		item("Auto scan workspaces", toggle(ui.AutoScan)),
	}
	for _, option := range m.colorOptions() {
		label, value := option.label, *option.slot
		if value == "" {
			value = m.tr("Inherit")
		}
		rows = append(rows, item(label, value))
	}
	return rows
}

const firstColorField = 18

type colorOption struct {
	label  string
	slot   *string
	sample lipgloss.TerminalColor
}

func (m *model) colorOptions() []colorOption {
	p, t := &m.settings.palette, &m.settings.ui.Theme
	return []colorOption{
		{"Background", &t.Background, p.body.GetBackground()},
		{"Foreground", &t.Foreground, p.body.GetForeground()},
		{"Accent", &t.Accent, p.highlight.GetForeground()},
		{"Muted", &t.Muted, p.menu.GetForeground()},
		{"Cursor background", &t.CursorBG, p.catalogCursor.GetBackground()},
		{"Cursor text", &t.CursorFG, p.catalogCursor.GetForeground()},
		{"Focused project", &t.ProjectFocusFG, p.projectFocus.GetForeground()},
		{"Selection background", &t.SelectedBG, p.selected.GetBackground()},
		{"Selection text", &t.SelectedFG, p.selected.GetForeground()},
		{"Shortcuts", &t.ShortcutsFG, p.shortcuts.GetForeground()},
		{"Archived", &t.ArchivedFG, p.archived.GetForeground()},
		{"Dirty", &t.DirtyFG, p.dirty.GetForeground()},
		{"Error", &t.ErrorFG, p.failure.GetForeground()},
		{"Behind", &t.BehindFG, p.behind.GetForeground()},
		{"Running", &t.RunningFG, p.running.GetForeground()},
		{"Match", &t.MatchFG, p.match.GetForeground()},
	}
}

func colorFields() []int {
	var m model
	fields := make([]int, len(m.colorOptions()))
	for i := range fields {
		fields[i] = firstColorField + i
	}
	return fields
}

func (m *model) editColor(value string) {
	if value != "" {
		if _, ok := skinColor(value); !ok {
			m.popup.err = "Invalid color"
			return
		}
	}
	*m.colorOptions()[m.popup.index-firstColorField].slot = value
	m.previewTheme(m.settings.ui)
}

func (m *model) previewTheme(ui config.UI) {
	s := LoadSettings(m.settings.dir, ui)
	m.settings.theme, m.settings.palette, m.settings.warning = s.theme, s.palette, s.warning
	m.popup.err = s.warning
}

var settingPages = []struct {
	title  string
	fields []int
}{
	{"General", []int{9, 5, 6, 7, 8, 16, 17, 12}},
	{"Appearance", []int{0, 1, 2, 3, 4, 15, 14}},
	{"Tools", []int{10, 11}},
	{"Git", []int{13}},
	{"Keys", nil},
	{"Colors", colorFields()},
}
var fieldHelp = []string{
	"Preview a GitMate or K9s skin.",
	"Choose icons supported by your terminal font.",
	"Change the corners of panel borders.",
	"Show connecting lines in the tree.",
	"Merge folders with a single child.",
	"Start the catalog in list or tree mode.",
	"Keep this many rows around the cursor.",
	"Update matches as you type.",
	"Show the bottom panels at startup.",
	"Change interface labels and hints.",
	"Open local projects with t. Press e for a custom terminal.",
	"Open local projects with e. Press e for a custom editor.",
	"Enable hover, scrolling and resizing panels.",
	"Ask before fetching a single local repository.",
	"Highlight the path from the root to the current row, one level per row.",
	"Show the scroll position on panel borders.",
	"Calculate disk usage when a folder is in focus.",
	"Find local repositories inside configured workspaces on startup.",
}

func (m model) settingsRows() ([]string, int, string) {
	o := m.popup
	page := settingPages[o.page]
	var rows []string
	if page.fields == nil {
		for _, e := range m.keyEntries() {
			if !e.section {
				rows = append(rows, pad(e.cells[0], 21)+" "+e.cells[1])
			}
		}
		return rows, o.index, m.tr("Press ? to search. Edit custom shortcuts in hotkeys.yaml.")
	}
	items := m.menuItems()
	for _, id := range page.fields {
		rows = append(rows, items[id])
	}
	help := "Enter to edit a color (#RRGGBB or 0–255). Press r to inherit."
	if o.index < firstColorField {
		help = fieldHelp[o.index]
	}
	return rows, max(0, slices.Index(page.fields, o.index)), m.tr(help)
}

func (m model) menuLines(w, h int) (string, []string) {
	o, p := m.popup, m.settings.palette
	title := m.tr("Settings")
	var rows, items []string
	index := o.index
	help := ""
	if o.err != "" {
		h--
	}
	if o.view != "" {
		title = m.tr("Columns") + " · " + o.view
		items = m.menuItems()
	} else {
		labels := []string{}
		for i, page := range settingPages {
			name := m.tr(page.title)
			if i == o.page {
				name = "● " + name
			}
			labels = append(labels, name)
		}
		tabs := strings.Join(labels, "  ")
		if ansi.StringWidth(tabs) > w-2 {
			tabs = fmt.Sprintf("%d/%d %s", o.page+1, len(labels), labels[o.page])
		}
		rows = append(rows, p.highlight.Render(pad(" "+tabs, w)))
		h--
		items, index, help = m.settingsRows()
		if h > 1 {
			h--
		} else {
			help = ""
		}
	}
	var colors []colorOption
	if o.view == "" && settingPages[o.page].fields != nil && o.index >= firstColorField {
		colors = m.colorOptions()
	}
	start := max(0, index-h+1)
	for i := start; i < min(start+h, len(items)); i++ {
		style := p.body
		if i == index {
			style = p.cursor
		}
		if len(colors) > 0 && w >= 32 {
			c := colors[i].sample
			sample := style.Render("  ")
			if _, none := c.(lipgloss.NoColor); !none && c != nil {
				sample = style.Foreground(c).Render("██")
			}
			rows = append(rows, style.Render(pad("  "+items[i], w-5))+sample+style.Render("   "))
		} else {
			rows = append(rows, style.Render(pad("  "+items[i], w)))
		}
	}
	if help != "" {
		for len(rows) < h+1 {
			rows = append(rows, "")
		}
		rows = append(rows, p.dashboardLabel.Render(pad(" "+help, w)))
	}
	if o.err != "" {
		rows = append(rows, p.failure.Render(pad(m.tr(o.err), w)))
	}
	return title, rows
}

func (m model) mouseMode(previous bool) tea.Cmd {
	if m.settings.ui.EnableMouse == previous {
		return nil
	}
	if m.settings.ui.EnableMouse {
		return tea.EnableMouseAllMotion
	}
	return tea.DisableMouse
}

func (m *model) saveMenu() error {
	o := m.popup
	dir := m.settings.dir
	if dir == "" {
		return errors.New("No configuration directory")
	}
	if o.view != "" {
		return config.UpdateColumns(filepath.Join(dir, "views.yaml"), o.view, o.original.views[o.view].Columns, m.settings.views[o.view].Columns)
	}
	if m.core != nil {
		return m.core.SaveUI(o.original.ui, m.settings.ui, o.launchers, m.launchers)
	}
	return config.UpdateUI(filepath.Join(dir, "config.yaml"), o.original.ui, m.settings.ui, o.launchers, m.launchers)
}

func (m *model) menuKey(key string) tea.Cmd {
	o := m.popup
	o.err = ""
	previousMouse := m.settings.ui.EnableMouse
	if o.view == "" {
		if key == "[" || key == "]" || key == "tab" || key == "shift+tab" {
			o.page = adjacentTab(o.page, len(settingPages), key)
			o.index = 0
			if fields := settingPages[o.page].fields; len(fields) > 0 {
				o.index = fields[0]
			}
			return nil
		}
		if o.index >= firstColorField && settingPages[o.page].fields != nil {
			switch key {
			case "e", "enter", " ":
				return m.prompt("color", *m.colorOptions()[o.index-firstColorField].slot)
			case "r":
				m.editColor("")
				return nil
			}
		}
		if settingPages[o.page].fields == nil && key != "esc" && key != "ctrl+s" {
			rows, _, _ := m.settingsRows()
			o.index = moveOffset(key, o.index, len(rows), 1)
			return nil
		}
	}
	switch key {
	case "esc":
		m.launchers = o.launchers
		m.settings, m.compact, m.sortBy = o.original, o.compact, o.sortBy
		m.popup = nil
		m.restoreNavigation(o.nav)
		return m.mouseMode(previousMouse)
	case "e":
		if o.view == "" && (o.index == 10 || o.index == 11) {
			if o.index == 10 {
				return m.prompt("terminal", launcherName(m.launchers.Terminal))
			}
			return m.prompt("editor", launcherName(m.launchers.Editor))
		}
		return nil
	case "ctrl+s":
		if err := m.saveMenu(); err != nil {
			o.err = err.Error()
			return nil
		}
		m.popup = nil
		m.settingsVersion++
		m.settings.trackFiles()
		m.notify(m.tr("Settings saved"), false)
		return nil
	case "up", "down", "k", "j", "home", "end", "g", "G":
		if o.view == "" {
			fields := settingPages[o.page].fields
			o.index = fields[moveOffset(key, slices.Index(fields, o.index), len(fields), 1)]
		} else {
			o.index = moveOffset(key, o.index, len(m.menuItems()), 1)
		}
		return nil
	case " ", "enter", "left", "right", "J", "K", "r":
	default:
		return nil
	}
	if o.view != "" {
		switch key {
		case "J", "K":
			i := o.index
			if key == "J" {
				o.index = min(i+1, len(o.order)-1)
			} else {
				o.index = max(0, i-1)
			}
			o.order[i], o.order[o.index] = o.order[o.index], o.order[i]
		case "r":
			delete(m.settings.views, o.view)
			temp := *m
			temp.view = o.view
			o.setColumns(temp.columns())
			m.ensureSortColumn()
			m.rebuild()
			return nil
		default:
			col := o.order[o.index]
			if o.enabled[col] && len(o.columns()) == 1 {
				o.err = "Keep at least one column"
				return nil
			}
			o.enabled[col] = !o.enabled[col]
		}
		m.settings.views[o.view] = viewSettings{Columns: o.columns()}
	} else {
		if key == "J" || key == "K" {
			return nil
		}
		ui := m.settings.ui
		delta := 1
		if key == "left" {
			delta = -1
		}
		cycle := func(list []string, current string) string {
			return list[(slices.Index(list, current)+len(list)+delta)%len(list)]
		}
		if key == "r" {
			defaults := config.Defaults().UI
			ui.HighlightTreePath = defaults.HighlightTreePath
			ui.AutoScan = defaults.AutoScan
			ui.ShowScrollbar, ui.GroupDiskUsage = defaults.ShowScrollbar, defaults.GroupDiskUsage
			ui.Theme = defaults.Theme
			ui.Language = defaults.Language
			ui.EnableMouse, ui.ConfirmFetch = defaults.EnableMouse, defaults.ConfirmFetch
			m.launchers = config.Defaults().Tools.Launchers()
			ui.Skin, ui.Icons, ui.ScrollOffset = defaults.Skin, defaults.Icons, defaults.ScrollOffset
			ui.TreeGuides, ui.CompactFolders, ui.SquareBorders = defaults.TreeGuides, defaults.CompactFolders, defaults.SquareBorders
			ui.ShowDashboard, ui.LiveSearch, ui.DefaultTree = defaults.ShowDashboard, defaults.LiveSearch, defaults.DefaultTree
		} else {
			switch o.index {
			case 0:
				ui.Skin = cycle(o.skins, ui.Skin)
			case 1:
				ui.Icons = cycle([]string{"nerd", "unicode", "off"}, ui.Icons)
			case 2:
				ui.SquareBorders = !ui.SquareBorders
			case 3:
				ui.TreeGuides = !ui.TreeGuides
			case 4:
				ui.CompactFolders = !ui.CompactFolders
			case 5:
				ui.DefaultTree = !ui.DefaultTree
			case 6:
				ui.ScrollOffset = max(0, min(20, ui.ScrollOffset+delta))
			case 7:
				ui.LiveSearch = !ui.LiveSearch
			case 8:
				ui.ShowDashboard = !ui.ShowDashboard
			case 9:
				ui.Language = cycle([]string{"en", "ru"}, ui.Language)
			case 10:
				m.launchers.Terminal = cycleLauncher("terminal", m.launchers.Terminal, o.launchers.Terminal, delta)
			case 12:
				ui.EnableMouse = !ui.EnableMouse
			case 14:
				ui.HighlightTreePath = !ui.HighlightTreePath
			case 15:
				ui.ShowScrollbar = !ui.ShowScrollbar
			case 17:
				ui.AutoScan = !ui.AutoScan
			case 16:
				ui.GroupDiskUsage = !ui.GroupDiskUsage
			case 13:
				ui.ConfirmFetch = !ui.ConfirmFetch
			case 11:
				m.launchers.Editor = cycleLauncher("editor", m.launchers.Editor, o.launchers.Editor, delta)
			}
		}
		prev := m.settings.ui
		if ui.Skin != prev.Skin || ui.Theme != prev.Theme {
			m.previewTheme(ui)
		}
		m.settings.ui = ui
		if ui.ShowDashboard != prev.ShowDashboard {
			m.compact = !ui.ShowDashboard
		}
		if ui.DefaultTree != prev.DefaultTree && hasProjects(m.view) {
			m.setTree(ui.DefaultTree)
		}
	}
	m.ensureSortColumn()
	m.rebuild()
	return m.mouseMode(previousMouse)
}
