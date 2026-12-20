package tui

import (
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type commandItem struct{ name, description string }
type commandGroup struct {
	title string
	items []commandItem
}

var commands = []commandGroup{
	{"Catalog", []commandItem{
		{"projects", "Projects without stars"}, {"local", "Local checkouts"}, {"remote", "Remote only"}, {"starred", "Projects you starred on GitHub or GitLab"},
		{"issues", "Repository issues"}, {"dirty", "Local changes"}, {"outdated", "Behind upstream"}, {"unassigned", "Unassigned"},
		{"hidden", "Manually hidden projects"}, {"selected", "Selected projects"},
	}},
	{"Trees", []commandItem{
		{"gitlab", "GitLab groups and projects"}, {"github", "GitHub owners and repositories"}, {"workspace", "Workspace paths"},
	}},
	{"Overview", []commandItem{
		{"workspaces", "Workspaces"}, {"instances", "Repository sources"},
		{"notifications", "Notification history"}, {"settings", "Interface settings"}, {"columns", "Project columns"}, {"queue", "Operation queue"}, {"logs", "Logs"}, {"help", "Keyboard shortcuts"},
	}},
}

var starScopes = []commandItem{
	{"github", "provider:github"}, {"gitlab", "provider:gitlab"},
	{"local", "local:true"}, {"remote", "local:false"},
}

func starredFilter(arg string) string {
	first, rest, _ := strings.Cut(arg, " ")
	for _, scope := range starScopes {
		if strings.EqualFold(first, scope.name) {
			return strings.TrimSpace(scope.description + " " + rest)
		}
	}
	return arg
}

func commandView(name string) bool {
	for _, group := range commands {
		if slices.ContainsFunc(group.items, func(item commandItem) bool { return item.name == name }) {
			return true
		}
	}
	return false
}

func (m *model) validCommand(raw string) bool {
	name, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(raw), ":"), " ")
	return commandView(name) || name == "q" || name == "quit" || m.settings.aliases[name] != ""
}

func (m *model) command(raw string) tea.Cmd {
	name, arg, _ := strings.Cut(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), ":")), " ")
	arg = strings.TrimSpace(arg)
	if alias := m.settings.aliases[name]; !commandView(name) && name != "q" && name != "quit" && alias != "" {
		name, raw, _ = strings.Cut(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(alias), ":")), " ")
		arg = strings.TrimSpace(raw + " " + arg)
	}
	switch {
	case name == "settings" || name == "columns":
		if m.demo {
			m.readOnly()
			return nil
		}
		m.openMenu(name)
	case name == "workspace" && slices.Contains(m.workspaceNames(), arg):
		m.setView("workspace", arg)
	case commandView(name):
		if name == "starred" {
			arg = starredFilter(arg)
		}
		if (name == "selected" || name == "starred") && arg == "" {
			m.query, m.filter, m.filteredCollapsed = "", nil, nil
		}
		if arg != "" {
			if !hasProjects(name) {
				m.notice = m.trf(":%s does not accept a filter", name)
				return nil
			}
			filter, err := m.parseFilter(arg)
			if err != nil {
				m.notice = err.Error()
				return nil
			}
			m.query, m.filter = arg, filter
			m.filteredCollapsed = make(map[string]bool)
			m.remember(arg)
		}
		m.setView(name, "")
	case name == "q" || name == "quit":
		return tea.Quit
	case name != "":
		m.notice = m.trf("Unknown command %q. Press : to list commands.", name)
	}
	return nil
}

func (m *model) commandEntries(text string) []entry {
	search := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(text), ":"))
	var result []entry
	add := func(title string, items []commandItem) {
		var rows []entry
		for _, item := range items {
			if title != "Aliases" {
				item.description = m.tr(item.description)
			}
			if search != "" && !strings.HasPrefix(item.name, search) && !strings.Contains(strings.ToLower(item.description), search) {
				continue
			}
			rows = append(rows, entry{id: "cmd:" + item.name, command: item.name, cells: []string{":" + item.name, item.description}})
		}
		if len(rows) == 0 {
			return
		}
		result = append(result, entry{id: "group:" + title, section: true, cells: []string{m.tr(title)}})
		result = append(result, rows...)
	}
	for _, group := range commands {
		add(group.title, group.items)
	}
	add("Other", []commandItem{{"q", "Quit"}, {"quit", "Quit"}})
	var aliases []commandItem
	for _, name := range sortedKeys(m.settings.aliases) {
		aliases = append(aliases, commandItem{name, m.settings.aliases[name]})
	}
	add("Aliases", aliases)
	return result
}

// Both help surfaces use the same keyboard reference, independent of the
// amount of space available for the context-sensitive footer.
func (m model) keyEntries() []entry {
	groups := []commandGroup{
		{"Repository actions", []commandItem{
			{"Space", "Select repositories before changing them"}, {"a", "Open repository actions"}, {"C", "Clear selection in the actions menu"},
			{"p", "Confirm Pull and fast-forward the branch"},
			{"d", "Delete local folders or forget missing checkouts"},
			{"F", "Fetch origin refs, keep the current branch"},
			{"c", "Clone or restore a checkout"},
			{"m", "Assign a workspace"},
			{"r", "Refresh the catalog"},
			{"Enter", "Details or expand/collapse group"},
			{"x", "Cancel an active job in :queue"},
		}},
		{"Navigation", []commandItem{
			{"[ / ]", "Previous or next catalog tab in panel 1"},
			{"Tab", "Tree / List"},
			{"←/→", "Collapse or parent / expand or child"},
			{"z / Z", "Fold / expand all groups"},
			{"j/k · ↑/↓", "Move down / up"},
			{"Ctrl+D/U · gg/G · zz", "Half page, first/last row, center cursor"},
			{"PgUp/PgDn · Ctrl+B/F", "Previous / next page"},
			{"Home / End", "First / last row"},
			{"Shift+←", "Fold sibling folders or move to parent if all folded"},
			{"Shift+→", "Expand sibling folders"},
			{"Shift+←/→", "Scroll project names horizontally"},
			{"s / S", "Choose sort field / reverse sort"}, {"Backspace", "Go to parent group"},
		}},
		{"Actions", []commandItem{
			{"a m", "Switch to default branch"}, {"a b", "Switch branch"}, {"a u", "Set upstream"},
			{"a s", "Fetch and pull with fast-forward only"}, {"a P", "Prune origin"}, {"a D", "Clean merged branches"},
			{"a Y", "Copy paths"}, {"a B", "Open current project in browser"}, {"a a", "Assign a workspace"},
		}},
		{"Clone and move", []commandItem{
			{"Tab / Shift+Tab", "Focus the next or previous block"},
			{"[ / ]", "Preview, conflicts and skipped projects"},
			{"e / Tab", "Edit the relative path / complete a directory"},
			{"n", "Create a workspace here"},
			{"K", "Keep or replace assigned clone paths"},
			{"r", "Check destinations again"},
			{"Enter", "Submit from the action button"},
		}},
		{"Panels and commands", []commandItem{
			{"1 / 2 / 3", "Catalog / Status / Project"},
			{"Click", "Switch catalog tab or Tree / List"},
			{"4", "Progress, Enter shows operation details"},
			{"[ / ] · j/k", "Progress tabs / select operation"},
			{"x / r", "Cancel or retry a job in Progress"},
			{"11 / 22 / 33 / 44", "Toggle full screen for a panel"},
			{"- / 0", "Hide focused panel / reset layout"},
			{"Drag", "Resize lower panels by their borders"},
			{"v / 5", "Toggle preview / focus preview"},
			{"[ / ] · j/k", "Preview tabs / scroll preview"},
			{"+ / -", "Zoom / toggle dashboard"},
			{": / Ctrl+K", "All commands / context actions"},
			{"?", "Search keyboard shortcuts"},
			{"Esc", "Close or return to the catalog"},
			{"q / Ctrl+C", "Quit"},
		}},
		{"Selection", []commandItem{
			{"Space / Click", "Select a project or a group"}, {"Drag header", "Resize adjacent columns"},
			{"V · Shift+Click", "Select a range"},
			{"Ctrl+A / i", "Select all filtered / invert selection"},
			{"Alt+Space", "Clear group selection"},
			{"h / H", "Hide or restore selection / toggle archives"},
			{"u / Esc", "Undo last hide / clear selection"},
		}},
		{"Search and popups", []commandItem{
			{"/", "Filter projects"},
			{"~text · !term", "Fuzzy match or exclude a term"},
			{"Ctrl+P/N", "Previous / next search"},
			{"Tab · ↑/↓", "Complete / move between suggestions"},
			{"PgUp/PgDn", "Page through actions, commands or help"},
			{"Enter / Esc", "Apply / cancel"},
			{"y / n", "Confirm / cancel an operation"},
		}},
		{"Tools", []commandItem{
			{"l", "Lazygit"}, {"t", "Terminal"}, {"o", "File manager"}, {"e", "Editor"}, {"b", "Browser"}, {"y", "Copy path"},
		}},
		{"Workspaces and settings", []commandItem{
			{"n / e / d", "Add / edit / remove workspace"}, {"s / D", "Scan workspace / set default"},
			{"[ / ]", "Switch tabs in settings, batch review and path preview"},
			{"Space · ←/→", "Change option or toggle column"},
			{"J/K", "Move column down / up"},
			{"e", "Custom terminal or editor in settings"}, {"r", "Reset settings or columns"},
			{"Ctrl+S / Esc", "Save changes / cancel"},
		}},
	}
	var result []entry
	for _, group := range groups {
		result = append(result, entry{id: "group:" + group.title, section: true, cells: []string{m.tr(group.title)}})
		for _, item := range group.items {
			result = append(result, entry{id: "key:" + group.title + ":" + item.name, cells: []string{item.name, m.tr(item.description)}})
		}
	}
	if len(m.settings.hotkeys) > 0 {
		result = append(result, entry{id: "group:hotkeys", section: true, cells: []string{m.tr("Custom shortcuts")}})
		for _, key := range sortedKeys(m.settings.hotkeys) {
			h := m.settings.hotkeys[key]
			desc := h.Description
			if desc == "" {
				desc = h.Command
			}
			result = append(result, entry{id: "hotkey:" + key, cells: []string{h.Shortcut, desc}})
		}
	}
	return result
}
