package tui

import (
	"strings"
	"testing"

	"gitmate/internal/config"
	"gitmate/internal/domain"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func assignmentCatalog(n int) *model {
	m := demoCatalog(n)
	m.workspace = "/work"
	m.snapshot.Workspaces = []config.Workspace{{Name: "home", Path: "/work/home", Default: true}}
	for i := range m.snapshot.Rows {
		m.selected[m.snapshot.Rows[i].Key] = true
	}
	m.rebuild()
	return m
}

func TestRootGroupLivePreview(t *testing.T) {
	m := assignmentCatalog(2)
	first := &m.snapshot.Rows[0]
	first.Assignment = &domain.Assignment{Key: first.Key, Workspace: "old", RelativePath: "custom/api"}
	first.LocalPath = "/work/old/custom/api"
	m.side.open = true
	typeKey(m, "m")
	pressKey(m, tea.KeyEnter)
	check := func(parts ...string) {
		t.Helper()
		view := ansi.Strip(m.View())
		for _, part := range parts {
			if !strings.Contains(view, part) {
				t.Fatalf("missing %q\n%s", part, view)
			}
		}
		if strings.Contains(view, "[5] Preview") {
			t.Fatal("repository preview obscures assignment preview")
		}
	}
	check("● Root group for the local path", "Preview (2)", "● Full repository path", "Remove path prefix", "○ dev", "/work/home/dev/team/platform/api-001", "[ ] preview")
	pressKey(m, tea.KeyDown)
	check("○ Full repository path", "● dev")
	check("/work/home/team/platform/api-001")
	pressKey(m, tea.KeyTab)
	check("● Preview", "Current path: /work/old/custom/api", "→ /work/home/team/platform/api-001", "→ /work/home/team/platform/api-002")
	typeKey(m, "[")
	if m.dialog.cursor != 1 || m.dialog.pathPreview {
		t.Fatal("lost root choice")
	}
	pressKey(m, tea.KeyEnd)
	check("/work/home/api-001")
	typeKey(m, "]")
	check("● Preview", "/work/home/api-001", "/work/home/api-002")
	typeKey(m, "?")
	pressKey(m, tea.KeyEsc)
	check("● Preview", "/work/home/api-001")
	pressKey(m, tea.KeyEsc)
	if m.dialog != nil || m.busy || first.Assignment.RelativePath != "custom/api" || !m.side.open || len(m.selected) != 2 {
		t.Fatal("cancel changed selection or assignment")
	}
}

func TestRootPreviewMixedCloneAndMouse(t *testing.T) {
	m := assignmentCatalog(2)
	first := &m.snapshot.Rows[0]
	first.Assignment = &domain.Assignment{Key: first.Key, Workspace: "old", RelativePath: "kept"}
	first.LocalPath = "/work/old/kept"
	first.Repo = domain.Repository{}
	typeKey(m, "c")
	if m.dialog.kind != "batch" || len(m.dialog.batch.ready) != 2 {
		t.Fatal("batch review missing")
	}
	pressKey(m, tea.KeyEnter)
	pressKey(m, tea.KeyEnter)
	if len(m.dialog.keys) != 1 || len(m.dialog.cloneAfter) != 2 {
		t.Fatal("mixed clone")
	}
	click := func(x, y int) {
		m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: x, Y: y})
	}
	click(3, 5)
	if !strings.Contains(ansi.Strip(m.View()), "/work/home/api-002") {
		t.Fatal("root click did not change sample")
	}
	_, x := m.rootTabs(m.width - 3)
	click(x+1, 0)
	view := ansi.Strip(m.View())
	if !m.dialog.pathPreview || !strings.Contains(view, "= /work/old/kept") || !strings.Contains(view, "→ /work/home/api-002") {
		t.Fatal(view)
	}
	click(5, 0)
	m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelUp, Action: tea.MouseActionPress, X: 4, Y: 3})
	if m.dialog.pathPreview || m.dialog.cursor != 2 || !strings.Contains(ansi.Strip(m.View()), "/work/home/platform/api-002") {
		t.Fatal("wheel did not update path")
	}
}

func TestRootPreviewNarrowAndScroll(t *testing.T) {
	m := assignmentCatalog(120)
	m.settings.ui.Language = "ru"
	m.workspace = "/work/каталог с пробелами"
	typeKey(m, "m")
	pressKey(m, tea.KeyEnter)
	pressKey(m, tea.KeyShiftTab)
	for _, size := range [][2]int{{24, 9}, {46, 15}, {100, 30}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		pressKey(m, tea.KeyHome)
		lines := strings.Split(ansi.Strip(m.View()), "\n")
		if len(lines) != size[1] || !strings.Contains(lines[0], "Просмотр") {
			t.Fatalf("%v %q", size, lines)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) != size[0] {
				t.Fatalf("%v %q", size, line)
			}
		}
		pressKey(m, tea.KeyPgDown)
		if m.dialog.pathIndex == 0 && m.dialog.pathLine == 0 {
			t.Fatal("page down did not scroll")
		}
		pressKey(m, tea.KeyEnd)
		tail := strings.ReplaceAll(strings.Join(strings.Fields(ansi.Strip(m.View())), ""), "│", "")
		if !strings.Contains(tail, "api-120") {
			t.Fatal(tail)
		}
		pressKey(m, tea.KeyHome)
		if m.dialog.pathIndex != 0 || m.dialog.pathLine != 0 {
			t.Fatal("home")
		}
	}
}

func TestRootPreviewMissingProject(t *testing.T) {
	m := assignmentCatalog(1)
	typeKey(m, "m")
	pressKey(m, tea.KeyEnter)
	delete(m.byKey, m.dialog.keys[0])
	pressKey(m, tea.KeyTab)
	if !strings.Contains(ansi.Strip(m.View()), "Project is no longer in the catalog") {
		t.Fatal("stale path shown")
	}
}

func TestRootPreviewMultipleGroups(t *testing.T) {
	m := assignmentCatalog(6)
	m.snapshot.Rows[1].NamespacePath = "dev/team/infrastructure/second"
	typeKey(m, "m")
	pressKey(m, tea.KeyEnter)
	if opts := m.dialog.options; len(opts) != 3 || opts[1] != "dev" || opts[2] != "dev/team" {
		t.Fatal(opts)
	}
	pressKey(m, tea.KeyEnd)
	view := ansi.Strip(m.View())
	for _, path := range []string{"Preview (6)", "/work/home/platform/api-001", "/work/home/infrastructure/second", "+3 more in Preview"} {
		if !strings.Contains(view, path) {
			t.Fatal(view)
		}
	}
	pressKey(m, tea.KeyEsc)
	m.snapshot.Rows[1].NamespacePath = "other/team/second"
	typeKey(m, "m")
	pressKey(m, tea.KeyEnter)
	if len(m.dialog.options) != 1 || strings.Contains(ansi.Strip(m.View()), "Remove path prefix") {
		t.Fatal("unrelated projects have a shared root")
	}
	pressKey(m, tea.KeyTab)
	view = ansi.Strip(m.View())
	if !strings.Contains(view, "/work/home/other/team/second") || !strings.Contains(view, "/work/home/dev/team/platform/api-001") {
		t.Fatal(view)
	}
}

func TestRootPreviewConflictReview(t *testing.T) {
	m := assignmentCatalog(3)
	a := &m.snapshot.Rows[1]
	a.NamespacePath = "DEV/team/platform/api-003"
	typeKey(m, "m")
	pressKey(m, tea.KeyEnter)
	if len(m.dialog.pathIssues) != 2 || m.dialog.pathOrder[0] != a.Key {
		t.Fatalf("missed conflict: %v", m.dialog)
	}
	pressKey(m, tea.KeyEnter)
	if m.busy || m.dialog == nil || !m.dialog.pathPreview {
		t.Fatal("conflict must stay in the preview")
	}
	if screen := ansi.Strip(m.View()); !strings.Contains(screen, "2 blocked") || !strings.Contains(screen, "Path conflicts with demo · dev/team/platform/api-003") {
		t.Fatal(screen)
	}
	typeKey(m, "[")
	a.NamespacePath = "dev/team/platform/api-002"
	m.Update(snapshotMsg{state: m.snapshot})
	if len(m.dialog.pathIssues) != 0 || m.dialog.pathOrder[0] != m.snapshot.Rows[0].Key {
		t.Fatal("resolved conflict not cleared")
	}
	if m.dialog.keys[0] != m.snapshot.Rows[0].Key || len(m.dialog.keys) != 3 {
		t.Fatal("preview mutated selection order")
	}
}

func TestRootPreviewExistingUnselectedPath(t *testing.T) {
	m := assignmentCatalog(3)
	a := &m.snapshot.Rows[2]
	delete(m.selected, a.Key)
	a.Assignment = &domain.Assignment{Key: a.Key, Workspace: "home", RelativePath: "dev/team"}
	typeKey(m, "m")
	pressKey(m, tea.KeyEnter)
	if len(m.dialog.pathIssues) != 2 || len(m.dialog.pathOrder) != 2 {
		t.Fatal("nested targets should conflict with the unselected repository")
	}
	pressKey(m, tea.KeyEnd)
	if len(m.dialog.pathIssues) != 0 {
		t.Fatal(m.dialog.pathIssues)
	}
}

func TestRootPreviewRefreshWhileHelpOpen(t *testing.T) {
	m := assignmentCatalog(2)
	typeKey(m, "m")
	pressKey(m, tea.KeyEnter)
	typeKey(m, "?")
	next := m.snapshot
	next.Rows = next.Rows[1:]
	m.Update(snapshotMsg{state: next})
	pressKey(m, tea.KeyEsc)
	if !strings.Contains(ansi.Strip(m.View()), "Project is no longer in the catalog") {
		t.Fatal("missing deleted project warning")
	}
	pressKey(m, tea.KeyEnter)
	if m.dialog == nil || !m.dialog.pathPreview || m.busy {
		t.Fatal("cannot apply a stale batch")
	}
}

func TestRootChoicesFrameAndRadioButtons(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		m := assignmentCatalog(1)
		m.settings.ui.Language = lang
		m.snapshot.Rows[0].NamespacePath = "platform/infrastructure/common/image-builds/tool"
		typeKey(m, "m")
		pressKey(m, tea.KeyEnter)
		body := func() string { return ansi.Strip(strings.Join(m.renderDialog(94, 16), "\n")) }
		text := body()
		lines := strings.Split(text, "\n")
		if !strings.HasPrefix(strings.TrimSpace(lines[0]), "● "+m.tr("Full repository path")) ||
			!strings.HasPrefix(strings.TrimSpace(lines[1]), "╭ "+m.tr("Remove path prefix")) ||
			!strings.HasPrefix(strings.TrimSpace(lines[6]), "╰") ||
			strings.Count(text, "●") != 1 || strings.Count(text, "○") != 4 || len(m.dialog.options) != 5 {
			t.Fatal(text)
		}
		m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 4, Y: 2})
		m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 80, Y: 3})
		if m.dialog.cursor != 0 {
			t.Fatal("click outside option changed selection")
		}
		pressKey(m, tea.KeyDown)
		if text = body(); !strings.Contains(text, "● platform") || !strings.Contains(text, "/work/home/infrastructure/common/image-builds/tool") || strings.Count(text, "●") != 1 {
			t.Fatal(text)
		}
		pressKey(m, tea.KeyUp)
		if text = body(); !strings.Contains(text, "● "+m.tr("Full repository path")) || !strings.Contains(text, "/work/home/platform/infrastructure/common/image-builds/tool") {
			t.Fatal(text)
		}
		for _, size := range [][2]int{{24, 9}, {35, 12}, {60, 16}, {120, 30}} {
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			pressKey(m, tea.KeyEnd)
			g := m.geometry()
			rows := m.renderDialog(g.catalogWidth-2, g.catalogHeight-2)
			if len(rows) > g.catalogHeight-2 || strings.Count(ansi.Strip(strings.Join(rows, "\n")), "●") != 1 {
				t.Fatalf("%v %q", size, rows)
			}
			pressKey(m, tea.KeyHome)
			for _, line := range strings.Split(m.View(), "\n") {
				if ansi.StringWidth(line) != size[0] {
					t.Fatalf("%v %q", size, line)
				}
			}
		}
	}
}
