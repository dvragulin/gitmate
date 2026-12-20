package tui

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gitmate/internal/app"
	"gitmate/internal/config"
	"gitmate/internal/domain"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func clickAt(m *model, x, y int, shift bool) {
	m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: x, Y: y, Shift: shift})
	m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease, X: x, Y: y, Shift: shift})
}

func TestMouseMarksRangesAndTreeFolders(t *testing.T) {
	m := demoCatalog(11)
	clickAt(m, 5, 7, false)
	if len(m.selected) != 1 || !m.selected[m.entries[5].row.Key] || m.cursor != 5 {
		t.Fatal("click did not mark in place")
	}
	m.Update(tea.MouseMsg{Action: tea.MouseActionMotion, X: 5, Y: 2})
	clickAt(m, 5, 4, true)
	if len(m.selected) != 4 || m.cursor != 2 {
		t.Fatal("reverse range did not include both endpoints", m.selected)
	}
	clickAt(m, 5, 5, false)
	if len(m.selected) != 3 || m.selected[m.entries[3].row.Key] {
		t.Fatal("toggle lost range")
	}
	pressKey(m, tea.KeyEsc)
	pressKey(m, tea.KeyTab)
	clickAt(m, 6, 2, false)
	if !m.isCollapsed(m.entries[0].id) || len(m.selected) > 0 {
		t.Fatal("folder icon selected repositories")
	}
	clickAt(m, 12, 2, false)
	if len(m.selected) != 11 || !m.isCollapsed(m.entries[0].id) {
		t.Fatal("collapsed group not selected")
	}
	clickAt(m, 12, 2, false)
	if len(m.selected) != 0 {
		t.Fatal("group still selected")
	}
	clickAt(m, 6, 2, false)
	if len(m.entries) <= 1 {
		t.Fatal("folder did not expand")
	}
	m.settings.ui.EnableMouse = false
	clickAt(m, 12, 2, false)
	if len(m.selected) != 0 {
		t.Fatal("mouse disabled")
	}
}

func TestTabPositionAndIssueScope(t *testing.T) {
	m := demoCatalog(100)
	m.settings.ui.Tabs = []string{"projects", "local", "remote", "dirty", "outdated"}
	if !slices.Equal(m.catalogTabs(), []string{"projects", "local", "remote", "starred", "hidden", "outdated", "issues"}) {
		t.Fatal(m.catalogTabs())
	}
	m.move(54)
	m.horizontal = 8
	before := m.navigation()
	typeKey(m, "]")
	m.move(7)
	other := m.navigation()
	typeKey(m, "[")
	if m.navigation() != before {
		t.Fatal("projects", m.navigation(), before)
	}
	typeKey(m, "]")
	if m.navigation() != other {
		t.Fatal("local", m.navigation(), other)
	}
	if strings.Count(ansi.Strip(m.View()), "┃") < 1 {
		t.Fatal("no scroll thumb")
	}
	m.snapshot.Rows[1].Assignment = &domain.Assignment{Managed: true}
	m.snapshot.Rows[3].Repo.FetchError = "offline"
	m.snapshot.Visibility.HiddenProjects = map[domain.Key]bool{m.snapshot.Rows[0].Key: true}
	m.command("issues")
	if m.view != "issues" || m.projectCount != 51 || m.tabCounts["issues"] != 51 {
		t.Fatal(m.view, m.projectCount, m.tabCounts)
	}
	m.command("hidden")
	m.setTree(false)
	if len(m.entries) != 1 || m.current().row.ProjectID != 1 || strings.Contains(m.View(), "┃") {
		t.Fatal("hidden tab")
	}
}

func TestGroupBreakdownAndTreeGuideToggle(t *testing.T) {
	m := demoCatalog(8)
	pressKey(m, tea.KeyTab)
	m.focusEntry(m.entries[0].id)
	group := m.current()
	m.usage = groupUsage{target: group.id, version: 3}
	m.usage.result = usageResult{version: 3, bytes: 1024}
	_, lines := m.contextSummary()
	for _, s := range []string{"Local: 4", "Remote: 4", "Issues: 4", "Disk: 1.0 KiB", "Dirty: 4"} {
		if !strings.Contains(strings.Join(lines, " "), s) {
			t.Fatal(lines)
		}
	}
	m.move(5)
	path := m.treePath()
	if !path[0].elbow || !path[m.cursor].elbow || path[m.cursor-1].elbow || !path[m.cursor-1].active || path[m.cursor+1].active {
		t.Fatal(path)
	}
	m.settings.ui.HighlightTreePath = false
	if len(m.treePath()) != 0 {
		t.Fatal("highlight could not be disabled")
	}
}

func TestHighlightAncestorPathOneConnectorPerRow(t *testing.T) {
	m := demoCatalog(5)
	m.settings.ui.CompactFolders = false
	for i, path := range []string{"a/b/first", "a/b/second", "a/b/third", "a/c/other", "z/more"} {
		m.snapshot.Rows[i].NamespacePath = path
	}
	m.setTree(true)
	m.focusEntry("projects/demo/a/b")
	parent := m.cursor
	m.cursor += 2
	m.selected[m.current().row.Key] = true
	m.selected[m.entries[parent+1].row.Key] = true
	// Mark the guide spans independently of the terminal's color support.
	p := &m.settings.palette
	p.accent = p.accent.Transform(func(s string) string {
		if strings.ContainsAny(s, "│├└─") {
			return strings.NewReplacer("├", "T", "└", "L", "─", "-", "│", "|").Replace(s)
		}
		return s
	})
	p.menu = p.menu.Transform(func(s string) string { return strings.ReplaceAll(s, "│", ":") })
	check := func(row int, want string) {
		t.Helper()
		line := ansi.Strip(m.renderTable(110, 20)[row-m.offset+1])
		if !strings.HasPrefix(string([]rune(line)[3:]), want) {
			t.Fatalf("row %d: want guide %q in %q", row, want, line)
		}
	}
	check(0, "L-")
	check(parent-1, "  L-")
	check(parent, "  : L-")
	check(parent+1, "  : : T─")
	check(m.cursor, "  : : L-")
	check(m.cursor+1, "  : : └─")
	// Moving to the last project restores the previous sibling's junction.
	m.cursor++
	check(m.cursor-1, "  : : T─")
	check(m.cursor, "  : : L-")
	m.cursor--
	m.offset = parent + 1
	check(m.cursor, "  : : L-")
	m.settings.ui.HighlightTreePath = false
	check(m.cursor, "  : : ├─")
	m.settings.ui.HighlightTreePath = true
	m.offset = 0
	m.cursor = parent
	check(parent, "  : L-")
	check(parent+1, "  : : ├─")

	// Crossing an earlier sibling subtree highlights only the vertical
	// at the active ancestor's depth, even through selected projects.
	m.focusEntry("projects/demo/a/c")
	check(parent, "  : T─")
	check(parent+1, "  : | ├─")
	check(parent+2, "  : | ├─")
	check(m.cursor, "  : L-")

	// A narrow column can hide part or all of the guide.
	m.settings.ui.Icons = "off"
	m.cursor = parent + 3
	e := m.current()
	for _, tc := range []struct {
		scroll int
		want   string
	}{{0, "… L-"}, {2, "‹: : L-"}, {8, "‹long"}} {
		m.horizontal = tc.scroll
		label, skipped := m.projectLabel(e, "long-repository-name", 16)
		rendered := m.projectCell(pad(label, 16), e.guide, skipped, m.treePath()[m.cursor], p.projectFocus, true)
		if !strings.HasPrefix(ansi.Strip(rendered), tc.want) || ansi.StringWidth(rendered) != 16 {
			t.Fatalf("scroll %d: want prefix %q in %q", tc.scroll, tc.want, ansi.Strip(rendered))
		}
	}
}

func TestCatalogDragPersistsAndFits(t *testing.T) {
	m := demoCatalog(30)
	m.settings.dir = t.TempDir()
	m.Update(tea.WindowSizeMsg{Width: 152, Height: 30})
	cols := m.columns()
	before := m.tableWidths(cols, 150)
	x := 4 + before[0]
	m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: x, Y: 1})
	m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion, X: x - 8, Y: 3})
	m.Update(tea.MouseMsg{Action: tea.MouseActionRelease, X: x - 8, Y: 3})
	if m.cursor != 0 || len(m.selected) != 0 || m.columnDrag != nil {
		t.Fatal("drag changed focus")
	}
	if err := m.SaveState(); err != nil {
		t.Fatal(err)
	}
	restored := NewWithSettings(nil, m.snapshot, m.settings).(*model)
	after := restored.tableWidths(cols, 150)
	if after[0] != before[0]-8 || after[1] != before[1]+8 {
		t.Fatal(before, after)
	}
	for _, width := range []int{32, 57, 79, 98, 110, 152, 239} {
		restored.Update(tea.WindowSizeMsg{Width: width, Height: 30})
		for _, line := range strings.Split(ansi.Strip(restored.View()), "\n") {
			if ansi.StringWidth(line) != width {
				t.Fatalf("%d: %q", width, line)
			}
		}
	}
	typeKey(restored, "0")
	if !slices.Equal(restored.tableWidths(cols, 150), before) {
		t.Fatal("layout reset failed")
	}
}

func TestAcceptedOperationClearsMarksAndShowsSuccess(t *testing.T) {
	m := demoCatalog(70)
	m.move(42)
	pressKey(m, tea.KeySpace)
	m.move(1)
	pressKey(m, tea.KeySpace)
	keys := m.keys()
	nav := m.navigation()
	m.Update(submittedMsg{clearKeys: keys, err: errors.New("failed")})
	if len(m.selected) != 2 {
		t.Fatal("failed command cleared selection")
	}
	m.Update(submittedMsg{clearKeys: keys})
	if len(m.selected) != 0 || m.navigation() != nav {
		t.Fatal(m.selected, m.navigation(), nav)
	}
	for i, kind := range []string{"fetch", "pull", "clone"} {
		op := domain.Operation{ID: int64(i + 1), Kind: kind, Key: m.current().row.Key, Status: domain.Success}
		m.operationNotices(nil, []domain.Operation{op})
		until := m.successUntil[op.Key]
		if remains := time.Until(until); remains < 2900*time.Millisecond || remains > 3*time.Second {
			t.Fatal(remains)
		}
		row := ansi.Strip(m.renderTable(98, m.bodyHeight()+1)[m.cursor-m.offset+1])
		if !strings.HasPrefix(row, "› ✓") {
			t.Fatal(row)
		}
		m.Update(frameMsg(until))
		m.operationNotices([]domain.Operation{op}, []domain.Operation{op})
		if len(m.successUntil) != 0 {
			t.Fatal("stale success")
		}
	}
}

func TestNativeThemesAndEditableColors(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("K9S_CONFIG_DIR", dir)
	t.Setenv("K9S_SKIN", "")
	ui := config.Defaults().UI
	for _, skin := range []string{"nord", "gruvbox-dark", "tokyo-night", "catppuccin-mocha", "dracula"} {
		ui.Skin = skin
		s := LoadSettings(dir, ui)
		if s.warning != "" || s.theme != skin || s.palette.catalogCursor.GetBackground() == s.palette.body.GetBackground() {
			t.Fatal(skin, s.warning)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "themes"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "themes", "dracula.yaml"), []byte("accent: '#abc'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if p := LoadSettings(dir, ui).palette; p.highlight.GetForeground() != lipgloss.Color("#aabbcc") {
		t.Fatal("local theme ignored")
	}
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("version: 1\nui:\n  theme:\n    accent: '#aabbcc' # keep this\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	m := demoCatalog(2)
	m.settings = LoadSettings(dir, cfg.UI)
	m.command("settings")
	typeKey(m, "[")
	pressKey(m, tea.KeyEnter)
	typeKey(m, "bad-color")
	pressKey(m, tea.KeyEnter)
	if m.popup.err == "" || m.settings.ui.Theme.Background != "" {
		t.Fatal("bad color accepted")
	}
	pressKey(m, tea.KeyEnter)
	typeKey(m, "#123456")
	pressKey(m, tea.KeyEnter)
	if m.settings.palette.body.GetBackground() != lipgloss.Color("#123456") {
		t.Fatal("no preview")
	}
	typeKey(m, "]")
	typeKey(m, "]")
	pressKey(m, tea.KeyEnd)
	pressKey(m, tea.KeySpace)
	pressKey(m, tea.KeyCtrlS)
	if m.popup != nil {
		t.Fatal(m.popup.err)
	}
	cfg, err = config.Load(path)
	if err != nil || cfg.UI.Theme.Background != "#123456" || cfg.UI.HighlightTreePath {
		t.Fatal(cfg.UI, err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "# keep this") {
		t.Fatal("lost YAML comments")
	}
	m.command("settings")
	typeKey(m, "[")
	typeKey(m, "r")
	if m.settings.ui.Theme.Background != "" {
		t.Fatal("could not reset override")
	}
	pressKey(m, tea.KeyEsc)
	if m.settings.ui.Theme.Background != "#123456" {
		t.Fatal("cancel lost override")
	}
}

func TestMouseKeepsFullCursorRowAcrossProjectsAndFolders(t *testing.T) {
	m := demoCatalog(3)
	m.setTree(true)
	first := slices.IndexFunc(m.entries, func(e entry) bool { return e.row != nil })
	if first < 1 {
		t.Fatal("missing tree rows")
	}
	clickAt(m, 12, first+2, false)
	marked := m.current().row.Key
	// Row fragments may use different foreground colors but must share the cursor background.
	r := lipgloss.NewRenderer(io.Discard)
	r.SetColorProfile(termenv.TrueColor)
	p := &m.settings.palette
	for _, style := range []*lipgloss.Style{&p.catalogCursor, &p.projectFocus, &p.selected, &p.menu, &p.accent} {
		*style = style.Renderer(r)
	}
	p.catalogCursor = p.catalogCursor.Background(lipgloss.Color("#123456"))
	check := func(row int) {
		t.Helper()
		line := m.renderTable(110, 20)[row-m.offset+1]
		if m.cursor != row || !m.selected[marked] || len(m.selected) != 1 {
			t.Fatalf("cursor %d selection %v", m.cursor, m.selected)
		}
		if !strings.HasPrefix(ansi.Strip(line), "›") || ansi.StringWidth(line) != 110 {
			t.Fatalf("no full-width cursor on row %d: %q", row, line)
		}
		for _, span := range strings.Split(line, "\x1b[0m") {
			if ansi.StringWidth(span) > 0 && !strings.Contains(span, "48;2;18;52;86") {
				t.Fatalf("cursor background missing on row %d: %q", row, span)
			}
		}
	}
	for _, row := range []int{first, first + 1, first - 1, 0, first + 1} {
		m.Update(tea.MouseMsg{Action: tea.MouseActionMotion, X: 12, Y: row + 2})
		check(row)
	}
	m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelUp, Action: tea.MouseActionPress, X: 12, Y: 3})
	check(max(0, first+1-3))
}

func TestShiftArrowOnlyFoldsSiblingFolders(t *testing.T) {
	for _, compact := range []bool{false, true} {
		m := demoCatalog(7)
		m.settings.ui.CompactFolders = compact
		for i, path := range []string{"1/1.1/app", "2/2.1/app", "2/2.1/nested/app", "2/2.2/app", "2/direct", "3/3.1/app", "3/3.2/app"} {
			m.snapshot.Rows[i].NamespacePath = path
		}
		m.setTree(true)
		const parent = "projects/demo/2"
		focus := parent + "/2.2"
		m.focusEntry(focus)
		if !m.current().tree || m.current().id != focus {
			t.Fatal(m.current())
		}
		m.setCollapsed(parent+"/2.1/nested", true)
		m.setCollapsed("projects/demo/3/3.1", true)
		m.rebuild()
		original := len(m.entries)
		pressKey(m, tea.KeyShiftLeft)
		if m.current().id != focus || len(m.entries) != original-3 || !m.isCollapsed(parent+"/2.1") || !m.isCollapsed(focus) ||
			m.isCollapsed("projects/demo/1/1.1") || m.isCollapsed("projects/demo/3/3.2") || m.isCollapsed(parent) || len(m.collapsed) != 4 {
			t.Fatal(compact, m.current().id, m.collapsed)
		}
		pressKey(m, tea.KeyShiftLeft)
		if m.current().id != parent || len(m.collapsed) != 4 || m.isCollapsed(parent) || len(m.entries) != original-3 {
			t.Fatal("second Shift+Left should only move to the parent", m.current().id, m.collapsed)
		}
		m.focusEntry(focus)
		pressKey(m, tea.KeyShiftRight)
		if m.current().id != focus || len(m.entries) != original || len(m.collapsed) != 2 || !m.isCollapsed(parent+"/2.1/nested") || !m.isCollapsed("projects/demo/3/3.1") {
			t.Fatal("expand disturbed other branches", m.collapsed)
		}
		m.move(1)
		if m.current().row == nil {
			t.Fatal("expected project")
		}
		pressKey(m, tea.KeyShiftLeft)
		if len(m.collapsed) != 2 {
			t.Fatal("project folded siblings")
		}
	}
}

func TestShiftLeftWithPartlyFoldedSiblingsAndAtRoot(t *testing.T) {
	m := demoCatalog(2)
	m.snapshot.Rows[0].NamespacePath = "team/a/one"
	m.snapshot.Rows[1].NamespacePath = "team/b/two"
	m.setTree(true)
	const folder = "projects/demo/team/a"
	m.focusEntry(folder)
	pressKey(m, tea.KeyLeft)
	pressKey(m, tea.KeyShiftLeft)
	if m.current().id != folder || !m.isCollapsed("projects/demo/team/b") {
		t.Fatal("moved up while another folder was open")
	}
	pressKey(m, tea.KeyShiftLeft)
	if m.current().id != "projects/demo/team" {
		t.Fatal("did not move to parent")
	}
	m.focusEntry("projects/demo")
	pressKey(m, tea.KeyShiftLeft)
	pressKey(m, tea.KeyShiftLeft)
	if m.cursor != 0 || m.current().id != "projects/demo" || !m.isCollapsed("projects/demo") {
		t.Fatal("moved past the top of the tree")
	}
}

func TestTreeFirstAndFocusedName(t *testing.T) {
	m := New(nil, demoCatalog(3).snapshot).(*model)
	if !m.tree || !strings.Contains(ansi.Strip(m.tabTitle(140)), "● Tree / List") {
		t.Fatal("expected Tree first")
	}
	pressKey(m, tea.KeyTab)
	if m.tree || !strings.Contains(ansi.Strip(m.tabTitle(140)), "Tree / ● List") {
		t.Fatal("list not active")
	}
	if !m.settings.palette.projectFocus.GetBold() {
		t.Fatal("focus must be bold")
	}
	m.settings.palette.projectFocus = m.settings.palette.projectFocus.Transform(func(s string) string { return "focus:" + s })
	m.Update(tea.MouseMsg{Action: tea.MouseActionMotion, X: 10, Y: 3})
	rows := m.renderTable(130, 20)
	if !strings.Contains(rows[2], "focus:") || strings.Contains(rows[1], "focus:") {
		t.Fatal("focus did not follow mouse")
	}
	pressKey(m, tea.KeyUp)
	rows = m.renderTable(130, 20)
	if !strings.Contains(rows[1], "focus:") || strings.Contains(rows[2], "focus:") {
		t.Fatal("focus did not follow keyboard")
	}
	pressKey(m, tea.KeyTab)
	m.move(-len(m.entries))
	if strings.Contains(m.renderTable(130, 20)[1], "focus:") {
		t.Fatal("folder received project color")
	}
	dir := t.TempDir()
	m.settings.dir = dir
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("version: 1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	m.command("settings")
	pressKey(m, tea.KeyDown)
	pressKey(m, tea.KeyRight)
	pressKey(m, tea.KeyCtrlS)
	cfg, err := config.Load(path)
	if err != nil || cfg.UI.DefaultTree || NewWithSettings(nil, app.Snapshot{}, LoadSettings(dir, cfg.UI)).(*model).tree {
		t.Fatal("list preference lost", err)
	}
}
