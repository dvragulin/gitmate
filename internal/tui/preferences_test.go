package tui

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"gitmate/internal/app"
	"gitmate/internal/config"
	"gitmate/internal/domain"
	"gitmate/internal/tools"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestExplicitProjectSelection(t *testing.T) {
	for _, key := range []string{"c", "m", "F", "p", "h"} {
		m := demoCatalog(2)
		typeKey(m, key)
		if m.dialog != nil || m.request.kind != "" || m.busy || m.toast == nil || !strings.Contains(m.toast.text, "Space") {
			t.Fatalf("%s acted without selection", key)
		}
	}
	m := demoCatalog(2)
	pressKey(m, tea.KeySpace)
	if m.current().row.ProjectID != 1 {
		t.Fatal("selection moved the cursor")
	}
	typeKey(m, "j")
	typeKey(m, "p")
	if m.dialog == nil || len(m.dialog.keys) != 1 || m.dialog.keys[0].ProjectID != 1 || m.current().row.ProjectID != 2 {
		t.Fatal("pull followed cursor instead of selection")
	}
	pressKey(m, tea.KeyEsc)
	typeKey(m, "F")
	if m.request.key.ProjectID != 1 || m.request.count != 1 {
		t.Fatal("F expanded selection")
	}
	m = demoCatalog(2)
	m.snapshot.Workspaces = []config.Workspace{{Name: "home", Path: "/work/home", Default: true}}
	typeKey(m, "j")
	pressKey(m, tea.KeySpace)
	typeKey(m, "c")
	if m.dialog == nil || m.dialog.kind != "placement" || len(m.dialog.keys) != 1 {
		t.Fatal("selected clone did not advance")
	}
}

func TestSettingsChangeToolsAndLanguage(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	core, err := app.Open(context.Background(), paths)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	settings := LoadSettings(paths.Dir, core.UI())
	settings.Version = "v1.2.3"
	m := NewWithSettings(core, demoCatalog(2).snapshot, settings).(*model)
	m.setTree(false)
	m.Update(tea.WindowSizeMsg{Width: 154, Height: 30})
	m.command("settings")
	pressKey(m, tea.KeyTab)
	if !m.settings.ui.CompactFolders || !strings.Contains(m.View(), "Compact folders") {
		t.Fatal("compact folders default")
	}
	pressKey(m, tea.KeyShiftTab)
	pressKey(m, tea.KeySpace)
	if !strings.Contains(m.View(), "Русский") || !strings.Contains(m.View(), "Язык") {
		t.Fatal("live language preview")
	}
	pressKey(m, tea.KeyTab)
	pressKey(m, tea.KeyTab)
	pressKey(m, tea.KeyRight)
	pressKey(m, tea.KeyDown)
	if runtime.GOOS == "darwin" && launcherName(m.launchers.Editor) != "Visual Studio Code" {
		t.Fatal("default editor")
	}
	pressKey(m, tea.KeyRight)
	if runtime.GOOS == "darwin" && launcherName(m.launchers.Editor) != "Cursor" {
		t.Fatal("cannot change editor")
	}
	pressKey(m, tea.KeyLeft)
	if runtime.GOOS == "darwin" && (launcherName(m.launchers.Terminal) != "iTerm" || launcherName(m.launchers.Editor) != "Visual Studio Code") {
		t.Fatal("missing macOS presets")
	}
	pressKey(m, tea.KeyCtrlS)
	if m.popup != nil {
		t.Fatal(m.popup.err)
	}
	cfg, err := config.Load(paths.Config)
	if err != nil || cfg.UI.Language != "ru" || launcherName(cfg.Tools.Terminal) != launcherName(core.Launchers().Terminal) || launcherName(cfg.Tools.Editor) != launcherName(core.Launchers().Editor) {
		t.Fatalf("saved preferences: %v", err)
	}
	if runtime.GOOS == "darwin" {
		projectPath := filepath.Join(t.TempDir(), "demo project")
		resolver := tools.Tools{Config: cfg.Tools}
		for key, appName := range map[string]string{"terminal": "iTerm", "editor": "Visual Studio Code"} {
			cmd, err := resolver.Command(context.Background(), key, projectPath, "")
			if err != nil {
				t.Fatal(err)
			}
			if filepath.Base(cmd.Path) != "open" || !slices.Equal(cmd.Args[1:], []string{"-a", appName, projectPath}) {
				t.Fatal(cmd.Args)
			}
		}
	}
	if m.toast == nil || m.toast.text != "Настройки сохранены" {
		t.Fatal("missing translated confirmation")
	}
	m.dismissToast()
	screen := ansi.Strip(m.View())
	for _, label := range []string{"Список", "Проект", "Статус", "Операции", "? справка", "v1.2.3", "dev/team/platform/api-001", "origin/feature"} {
		if !strings.Contains(screen, label) {
			t.Fatalf("missing %s\n%s", label, screen)
		}
	}
	m.command("settings")
	pressKey(m, tea.KeyTab)
	pressKey(m, tea.KeyTab)
	pressKey(m, tea.KeyDown)
	typeKey(m, "e")
	pressKey(m, tea.KeyCtrlU)
	editorPath := filepath.Join(t.TempDir(), "My Editor")
	typeKey(m, editorPath)
	pressKey(m, tea.KeyEnter)
	if m.launchers.Editor.Command != editorPath {
		t.Fatal("custom executable path split")
	}
	pressKey(m, tea.KeyEsc)
	if launcherName(m.launchers.Editor) != launcherName(cfg.Tools.Editor) {
		t.Fatal("cancel failed")
	}
	data, err := os.ReadFile(filepath.Join(paths.Dir, "config.yaml"))
	if err != nil || strings.Contains(string(data), editorPath) {
		t.Fatal("cancel saved changes")
	}
}

func TestActionPanelAndDashboard(t *testing.T) {
	m := demoCatalog(3)
	key := m.snapshot.Rows[0].Key
	m.snapshot.Operations = []domain.Operation{
		{ID: 4, Kind: "discovery", Status: domain.Running, Key: domain.Key{Instance: "lab"}, Progress: "Page 1"},
		{ID: 3, Kind: "fetch", Key: key, Status: domain.Running, Progress: "Receiving objects: 15%"},
		{ID: 2, Kind: "clone", Key: key, Status: domain.Cancelled},
		{ID: 1, Kind: "pull", Key: key, Status: domain.Failed, Error: "details not in table"},
	}
	m.Update(tea.WindowSizeMsg{Width: 156, Height: 34})
	if header := strings.Join(strings.Fields(ansi.Strip(m.progressLines(31, 7)[0])), " "); header != "State Operation Project" {
		t.Fatal(header)
	}
	rows := m.progressLines(50, 7)
	if len(rows) != 5 || strings.Join(strings.Fields(ansi.Strip(rows[0])), " ") != "State Operation Project" {
		t.Fatalf("progress rows %v", rows)
	}
	table := strings.Join(rows, "\n")
	for _, s := range []string{"details not in table", "Receiving objects", "Running:"} {
		if strings.Contains(table, s) {
			t.Fatal(table)
		}
	}
	for _, s := range []string{"Discovery", "Page 1", "Fetch", "Pull", "Clone", "Cancelled", "Failed", "15%"} {
		if !strings.Contains(table, s) {
			t.Fatal(table)
		}
	}
	if !strings.Contains(ansi.Strip(strings.Join(m.statusLines(72, 7), " ")), "Discovery") {
		t.Fatal("discovery missing in status")
	}
	if m.gitWidth != 7 {
		t.Fatalf("git width %d", m.gitWidth)
	}
	if columnPad("INSTANCE", "lab", 9) != "   lab   " || columnPad("GIT", "✓", 5) != "  ✓  " {
		t.Fatal("column centering")
	}
	footer := ansi.Strip(m.footer()[3])
	if !strings.Contains(footer, "? help") || strings.Contains(footer, "browser") || strings.Contains(footer, "fetch") || strings.Count(footer, "|") > 3 {
		t.Fatal(footer)
	}
	pressKey(m, tea.KeySpace)
	if !strings.Contains(m.footer()[3], "p pull") {
		t.Fatal("missing selected action")
	}
}

func TestRussianPreservesNamesAndShortcuts(t *testing.T) {
	m := demoCatalog(1)
	m.settings.ui.Language = "ru"
	r := m.snapshot.Rows[0]
	r.NamespacePath = "Project/Settings"
	r.Repo.Git.Branch = "Local"
	r.LocalPath = "/demo/Project/Settings"
	data := strings.Join(m.projectDetail(r), "\n")
	for _, want := range []string{"Проект: Project/Settings", "Ветка: Local", "Локальный путь: /demo/Project/Settings"} {
		if !strings.Contains(data, want) {
			t.Fatal(data)
		}
	}
	for _, row := range m.keyEntries() {
		if row.section {
			continue
		}
		if row.cells[1] == "Lazygit" {
			continue
		}
		if !strings.ContainsAny(row.cells[1], "абвгдежзийклмнопрстуфхцчшщыьэюя") {
			t.Errorf("untranslated shortcut %v", row.cells)
		}
	}
	for _, size := range [][2]int{{24, 9}, {44, 15}, {86, 24}, {120, 30}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for _, mode := range []string{"help", "actions", "command"} {
			m.prompt(mode, "")
			rows := strings.Split(ansi.Strip(m.View()), "\n")
			for _, line := range rows {
				if ansi.StringWidth(line) != size[0] {
					t.Fatalf("%v %q", size, line)
				}
			}
			if !strings.Contains(rows[len(rows)-1], "? справка") {
				t.Fatal("missing help")
			}
			pressKey(m, tea.KeyEsc)
		}
	}
}

func TestHelpReturnsToUnfinishedAction(t *testing.T) {
	m := demoCatalog(2)
	m.command("settings")
	pressKey(m, tea.KeyTab)
	pressKey(m, tea.KeyTab)
	typeKey(m, "e")
	pressKey(m, tea.KeyCtrlU)
	typeKey(m, "My App")
	typeKey(m, "?")
	if m.mode != "help" {
		t.Fatal("missing help in settings")
	}
	pressKey(m, tea.KeyEsc)
	if m.popup == nil || m.popup.index != 10 || m.mode != "terminal" || m.input.Value() != "My App" {
		t.Fatal("lost draft")
	}
	pressKey(m, tea.KeyEsc)
	pressKey(m, tea.KeyEsc)
	pressKey(m, tea.KeySpace)
	typeKey(m, "p")
	dialog := m.dialog
	typeKey(m, "?")
	pressKey(m, tea.KeyEnter)
	if dialog == nil || m.dialog != dialog || m.request.kind != "" {
		t.Fatal("help affected pending pull")
	}
}

func TestSourceTableDiscovery(t *testing.T) {
	m := demoCatalog(3)
	now := time.Now()
	m.workspace = "/demo"
	m.snapshot.Instances = []domain.InstanceState{
		{Name: "platform", Status: "ONLINE", LastSuccess: now},
		{Name: "github", Provider: config.GitHubProvider, Status: "ONLINE", LastSuccess: now.Add(-3 * time.Minute)},
		{Name: "acme", Status: "ONLINE", LastSuccess: now.Add(-time.Minute)},
	}
	status := func(width, budget int) string {
		rows := m.statusLines(width, budget)
		for _, line := range rows {
			if strings.HasPrefix(strings.TrimSpace(ansi.Strip(line)), m.tr("Source")+" ") {
				t.Fatalf("unexpected source header: %s", ansi.Strip(line))
			}
		}
		if len(rows) > budget {
			t.Fatal(rows)
		}
		for _, line := range rows {
			if ansi.StringWidth(line) > width-2 {
				t.Fatalf("overflow: %q", ansi.Strip(line))
			}
		}
		return ansi.Strip(strings.Join(rows, "\n"))
	}
	for _, language := range []string{"en", "ru"} {
		m.settings.ui.Language = language
		m.snapshot.Operations = nil
		screen := status(50, 7)
		for _, old := range []string{"Projects:", "Local:", "Dirty:", "Локально:", "Изменены:"} {
			if strings.Contains(screen, old) {
				t.Fatal(screen)
			}
		}
		lines := strings.Split(screen, "\n")
		first := lines[len(lines)-3]
		offset := func(line, term string) int {
			before, _, ok := strings.Cut(line, term)
			if !ok {
				t.Fatalf("missing %q in %q", term, line)
			}
			return ansi.StringWidth(before)
		}
		for i, source := range m.snapshot.Instances {
			line := lines[len(lines)-3+i]
			if !strings.HasPrefix(strings.TrimSpace(line), source.Name+" ") || offset(line, m.tr("online")) != offset(first, m.tr("online")) || offset(line, m.age(source.LastSuccess)) != offset(first, m.age(now)) {
				t.Fatal(screen)
			}
		}
		m.snapshot.Operations = []domain.Operation{
			{ID: 1, Kind: "discovery", Key: domain.Key{Instance: "acme"}, Status: domain.Running, Progress: "Page 42 · projects · 4100 loaded"},
			{ID: 2, Kind: "discovery", Key: domain.Key{Instance: "github"}, Status: domain.Pending},
		}
		screen = status(75, 7)
		lines = strings.Split(screen, "\n")
		last := lines[len(lines)-1]
		if strings.Count(screen, "acme") != 1 || !strings.Contains(last, "acme") || !strings.Contains(last, m.tr("Discovery")) || !strings.Contains(last, "42") || !strings.Contains(lines[len(lines)-2], m.tr("queued")) {
			t.Fatal(screen)
		}
		for _, w := range []int{24, 32, 45, 68} {
			if short := status(w, 2); !strings.Contains(short, "acme") || !strings.Contains(short, "42") {
				t.Fatal(short)
			}
		}
		m.snapshot.Operations[0].Status = domain.Success
		m.snapshot.Operations[1].Status = domain.Cancelled
		if finished := status(50, 7); strings.Contains(finished, m.tr("Discovery")) || !strings.Contains(finished, m.age(now.Add(-time.Minute))) {
			t.Fatal(finished)
		}
	}
}

func TestLastActivityIncludesYearAndSortsByDate(t *testing.T) {
	m := demoCatalog(2)
	a := time.Date(2025, 12, 31, 23, 59, 0, 0, time.Local)
	m.snapshot.Rows[1].LastActivity = a
	m.snapshot.Rows[0].LastActivity = a.Add(time.Minute)
	m.settings.views = map[string]viewSettings{"projects": {Columns: []string{"PROJECT", "ACTIVITY"}}}
	m.sortBy = 7
	m.rebuild()
	for _, lang := range []string{"en", "ru"} {
		m.settings.ui.Language = lang
		screen := ansi.Strip(m.View())
		details := strings.Join(m.projectDetail(*m.entries[0].row), "\n")
		if !strings.Contains(details, "31.12.2025 23:59") || !strings.Contains(screen, "31.12.2025 23:59") || !strings.Contains(screen, "01.01.2026 00:00") || activityStamp(time.Time{}) != "—" {
			t.Fatal(screen, details)
		}
	}
}

func TestSelectingRepositoryLeavesGroupAndSiblingsUnstyled(t *testing.T) {
	m := demoCatalog(3)
	pressKey(m, tea.KeyTab)
	for i, e := range m.entries {
		if e.row != nil {
			m.cursor = i
			break
		}
	}
	first := m.cursor
	if first == 0 || !m.entries[first-1].tree {
		t.Fatal("missing parent group")
	}
	// Mark styles explicitly so the test also exercises non-color terminals.
	p := &m.settings.palette
	p.behind = p.behind.Transform(func(s string) string { return "partial:" + s })
	p.selected = p.selected.Transform(func(s string) string { return "selected:" + s })
	render := func() []string { return m.renderTable(130, 20)[1:] }
	m.mouseCursor = true
	baseline := render()
	m.mouseCursor = false
	if rows := render(); rows[first-1] != baseline[first-1] || rows[first+1] != baseline[first+1] {
		t.Fatal("keyboard focus changed the group or a sibling")
	}
	for i := first; i < len(m.entries); i++ {
		m.selected[m.entries[i].row.Key] = true
		m.selectionChanged()
		rows := render()
		if strings.Contains(rows[first-1], "partial:") || strings.Contains(rows[first-1], "selected:") || !strings.Contains(rows[i], "selected:") {
			t.Fatal(rows)
		}
	}
	if !strings.Contains(render()[first-1], "✓") {
		t.Fatal("missing group marker")
	}
}

func TestLegacyVSCodeWithoutCLI(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS application launcher")
	}
	t.Setenv("PATH", "/usr/bin")
	editor := config.Tool{Command: "code", Args: []string{"{path}"}}
	projectPath := filepath.Join(t.TempDir(), "demo project")
	resolver := tools.Tools{Config: config.Tools{Editor: editor}}
	cmd, err := resolver.Command(context.Background(), "editor", projectPath, "")
	if err != nil || launcherName(editor) != "Visual Studio Code" || !slices.Equal(cmd.Args[1:], []string{"-a", "Visual Studio Code", projectPath}) {
		t.Fatalf("legacy launcher: %v %v", cmd, err)
	}
	resolver.Config.Editor.Args = []string{"--custom", "{path}"}
	if _, err := resolver.Command(context.Background(), "editor", projectPath, ""); err == nil {
		t.Fatal("overrode a custom editor")
	}
}
