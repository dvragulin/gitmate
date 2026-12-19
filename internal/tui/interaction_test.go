package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gitmate/internal/app"
	"gitmate/internal/config"
	"gitmate/internal/domain"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func demoCatalog(n int) *model {
	var s app.Snapshot
	for i := 1; i <= n; i++ {
		r := domain.Row{Project: domain.Project{Key: domain.Key{Instance: "demo", ProjectID: int64(i)}, NamespacePath: fmt.Sprintf("dev/team/platform/api-%03d", i), Available: true}}
		if i%2 == 1 {
			r.Repo = domain.Repository{Present: true, Git: domain.GitStatus{Branch: "feature", Upstream: "origin/feature", Ahead: 2, Behind: 3, Dirty: true}}
		}
		s.Rows = append(s.Rows, r)
	}
	m := New(nil, s).(*model)
	m.setTree(false)
	return m
}

func pressKey(m *model, k tea.KeyType) { m.Update(tea.KeyMsg{Type: k}) }
func typeKey(m *model, s string)       { m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}) }

func TestCatalogTabsRangeAndVim(t *testing.T) {
	m := demoCatalog(100)
	m.Update(tea.WindowSizeMsg{Width: 152, Height: 30})
	screen := ansi.Strip(m.View())
	for _, label := range []string{"Projects 100", "Local 50", "Branch", "State", "↑2 ↓3 *", "Dirty", "Remote"} {
		if !strings.Contains(screen, label) {
			t.Errorf("missing %s", label)
		}
	}
	typeKey(m, "]")
	if m.view != "local" || m.projectCount != 50 {
		t.Fatal("wrong tab")
	}
	typeKey(m, "[")
	typeKey(m, "V")
	typeKey(m, "j")
	typeKey(m, "j")
	typeKey(m, "k")
	if len(m.selected) != 2 {
		t.Fatalf("range did not shrink: %v", m.selected)
	}
	typeKey(m, "V")
	pressKey(m, tea.KeyEsc)
	pressKey(m, tea.KeyCtrlD)
	if m.cursor != 1+m.bodyHeight()/2 {
		t.Fatal("half page")
	}
	typeKey(m, "G")
	pressKey(m, tea.KeyCtrlU)
	pressKey(m, tea.KeyCtrlU)
	typeKey(m, "z")
	typeKey(m, "z")
	if m.cursor-m.offset != m.bodyHeight()/2 {
		t.Fatal("center")
	}
	typeKey(m, "g")
	typeKey(m, "g")
	if m.cursor != 0 || m.offset != 0 {
		t.Fatal("top")
	}
	m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 4, Y: 3})
	m.Update(tea.MouseMsg{Action: tea.MouseActionMotion, X: 4, Y: 5})
	m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, Shift: true, X: 4, Y: 5})
	if len(m.selected) != 3 {
		t.Fatal("shift-click lost anchor")
	}
	pressKey(m, tea.KeyEsc)
	pressKey(m, tea.KeyTab)
	if !strings.Contains(ansi.Strip(m.View()), "dev/team/platform") || !strings.Contains(ansi.Strip(m.View()), "├─") {
		t.Fatal("missing tree guides or compact folders")
	}
	pressKey(m, tea.KeyLeft)
	pressKey(m, tea.KeySpace)
	if len(m.selected) != 100 {
		t.Fatal("compact group selection")
	}
	typeKey(m, "z")
	m.Update(foldMsg(m.foldGeneration))
	if len(m.entries) != 1 {
		t.Fatal("single z should fold the tree")
	}
}

func TestPreviewAndCommandWindows(t *testing.T) {
	m := demoCatalog(5)
	if m.side.open {
		t.Fatal("preview was enabled on startup")
	}
	pressKey(m, tea.KeyCtrlK)
	typeKey(m, "preview")
	if !strings.Contains(ansi.Strip(m.View()), "Toggle preview") {
		t.Fatal("context action missing")
	}
	pressKey(m, tea.KeyEnter)
	if !m.side.open || !strings.Contains(ansi.Strip(m.View()), "[5] Preview") {
		t.Fatal("preview did not open")
	}
	typeKey(m, "5")
	typeKey(m, "]")
	old := m.side.request
	pressKey(m, tea.KeyEsc)
	typeKey(m, "j")
	m.Update(previewResult{old, []string{"stale content"}, time.Now().Add(time.Hour)})
	if strings.Contains(m.View(), "stale content") || !strings.Contains(m.View(), "local checkout") {
		t.Fatal("stale preview")
	}
	typeKey(m, "j")
	fresh := m.side.request
	m.Update(previewResult{fresh, []string{"# Sample README"}, time.Now().Add(time.Hour)})
	if !strings.Contains(m.View(), "Sample README") {
		t.Fatal("missing README")
	}
	typeKey(m, "?")
	typeKey(m, "half page")
	if !strings.Contains(ansi.Strip(m.View()), "Ctrl+D/U") {
		t.Fatal("help search")
	}
	pressKey(m, tea.KeyEsc)
	typeKey(m, ":")
	typeKey(m, "notif")
	pressKey(m, tea.KeyTab)
	pressKey(m, tea.KeyEnter)
	if m.view != "notifications" {
		t.Fatal("command completion")
	}
}

func TestLiveOptionsCancelSaveAndReload(t *testing.T) {
	m := demoCatalog(4)
	dir := t.TempDir()
	m.settings.dir = dir
	cfg := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfg, []byte("version: 1\n# retain this\nui:\n  skin: auto\n"), 0600); err != nil {
		t.Fatal(err)
	}
	m.command("settings")
	pressKey(m, tea.KeyTab)
	typeKey(m, "j")
	pressKey(m, tea.KeySpace)
	if m.settings.ui.Icons != "unicode" {
		t.Fatal("live preview")
	}
	pressKey(m, tea.KeyEsc)
	if m.settings.ui.Icons != "nerd" {
		t.Fatal("cancel")
	}
	m.command("settings")
	pressKey(m, tea.KeyTab)
	typeKey(m, "j")
	pressKey(m, tea.KeySpace)
	pressKey(m, tea.KeyCtrlS)
	if m.popup != nil {
		t.Fatal(m.popup.err)
	}
	loaded, err := config.Load(cfg)
	if err != nil || loaded.UI.Icons != "unicode" {
		t.Fatalf("saved UI: %v", err)
	}
	data, _ := os.ReadFile(cfg)
	if !strings.Contains(string(data), "# retain this") {
		t.Fatal("lost unrelated configuration")
	}
	m.command("columns")
	typeKey(m, "J")
	pressKey(m, tea.KeyCtrlS)
	if m.popup != nil {
		t.Fatal(m.popup.err)
	}
	s := LoadSettings(dir, loaded.UI)
	if len(s.views["projects"].Columns) < 2 || s.views["projects"].Columns[1] != "PROJECT" {
		t.Fatal("column order not saved")
	}
	m.command("columns")
	typeKey(m, "r")
	pressKey(m, tea.KeyCtrlS)
	if m.popup != nil || len(LoadSettings(dir, loaded.UI).views["projects"].Columns) != 0 {
		t.Fatal("columns did not reset")
	}
}

func TestNotificationLifecycleAndProgress(t *testing.T) {
	m := demoCatalog(2)
	ops := []domain.Operation{{ID: 1, Kind: "clone", Status: domain.Running, Progress: "Receiving objects: 40%"}, {ID: 2, Kind: "clone", Status: domain.Running}}
	if !strings.Contains(m.operationLine(ops[0]), "████░░░░░░ 40%") {
		t.Fatal("progress bar")
	}
	m.snapshot.Operations = ops
	done := append([]domain.Operation{}, ops...)
	for i := range done {
		done[i].Status = domain.Success
	}
	m.Update(snapshotMsg{state: app.Snapshot{Operations: done}})
	if len(m.events) != 1 || !strings.Contains(m.toast.text, "2 tasks") {
		t.Fatal("grouped completion")
	}
	m.toast.at = time.Now().Add(-4 * time.Second)
	m.expireToast()
	if m.toast != nil {
		t.Fatal("expired notification")
	}
	m.notify("Failure", true)
	m.toast.at = time.Now().Add(-time.Hour)
	m.notify("Success", false)
	m.expireToast()
	if m.toast == nil || !m.toast.failed {
		t.Fatal("error disappeared")
	}
	pressKey(m, tea.KeyEsc)
	if m.toast != nil {
		t.Fatal("error not dismissed")
	}
}

func TestOverlayAndPreviewDimensions(t *testing.T) {
	for _, size := range [][2]int{{24, 9}, {35, 12}, {64, 20}, {86, 14}, {100, 30}, {165, 40}} {
		m := demoCatalog(3)
		m.snapshot.Rows[0].NamespacePath = strings.Repeat("選択", 40)
		m.rebuild()
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		check := func() {
			t.Helper()
			rows := strings.Split(m.View(), "\n")
			if len(rows) != size[1] {
				t.Fatalf("height %d != %d", len(rows), size[1])
			}
			for i, row := range rows {
				if n := ansi.StringWidth(row); n != size[0] {
					t.Fatalf("%v row %d has %d cells: %q", size, i, n, ansi.Strip(row))
				}
			}
		}
		m.notify("operation finished", false)
		check()
		for _, mode := range []string{"help", "actions", "command"} {
			m.prompt(mode, "")
			check()
			pressKey(m, tea.KeyEsc)
		}
		m.command("settings")
		check()
		pressKey(m, tea.KeyEsc)
		typeKey(m, "v")
		check()
		typeKey(m, "v")
		pressKey(m, tea.KeyShiftRight)
		check()
	}
}

func TestDashboardPaddingAndActionTarget(t *testing.T) {
	m := demoCatalog(3)
	m.width = 160
	for _, line := range m.dashboard(160, m.geometry().dashboardHeight) {
		if strings.Contains(ansi.Strip(line), "…│") {
			t.Fatalf("spurious truncation: %s", line)
		}
	}
	pressKey(m, tea.KeyCtrlK)
	typeKey(m, "preview")
	changed := m.snapshot
	changed.Rows = changed.Rows[1:]
	m.Update(snapshotMsg{state: changed})
	pressKey(m, tea.KeyEnter)
	if m.side.open || m.toast == nil || !strings.Contains(m.toast.text, "Selection changed") {
		t.Fatal("action followed stale target")
	}
}

func TestCatalogArrowsAndTab(t *testing.T) {
	for _, compact := range []bool{false, true} {
		m := demoCatalog(4)
		m.settings.ui.CompactFolders = compact
		project := m.current().id
		pressKey(m, tea.KeyRight)
		if m.view != "projects" || m.current().id != project {
			t.Fatal("list arrow changed the view")
		}
		pressKey(m, tea.KeyTab)
		if !m.tree || m.current().id != project {
			t.Fatal("Tab lost the focused project")
		}
		parent := m.current().parent
		pressKey(m, tea.KeyRight)
		if m.current().id != project {
			t.Fatal("right moved off a leaf")
		}
		pressKey(m, tea.KeyDown)
		if m.current().id == project {
			t.Fatal("down did not move to next row")
		}
		pressKey(m, tea.KeyUp)
		pressKey(m, tea.KeyLeft)
		if m.current().id != parent || m.isCollapsed(parent) {
			t.Fatal("left did not focus the parent")
		}
		pressKey(m, tea.KeyLeft)
		if m.current().id != parent || !m.isCollapsed(parent) {
			t.Fatal("left did not collapse the folder")
		}
		ancestor := m.current().parent
		pressKey(m, tea.KeyLeft)
		if m.current().id != ancestor {
			t.Fatal("left on a closed folder did not go up")
		}
		pressKey(m, tea.KeyRight)
		if m.current().id != parent || !m.isCollapsed(parent) {
			t.Fatal("right did not focus first child")
		}
		pressKey(m, tea.KeyRight)
		if m.current().id != parent || m.isCollapsed(parent) {
			t.Fatal("right did not expand in place")
		}
		pressKey(m, tea.KeyRight)
		if m.view != "projects" || m.current().id != project {
			t.Fatal("right did not reach first repository")
		}
		pressKey(m, tea.KeyTab)
		if m.tree || m.current().id != project {
			t.Fatal("Tab lost project returning to list")
		}
	}
}

func TestBracketsStayInFocusedPanel(t *testing.T) {
	m := demoCatalog(4)
	m.settings.ui.Tabs = []string{"projects", "local", "remote"}
	typeKey(m, "[")
	if m.view != "remote" {
		t.Fatal("previous catalog tab did not wrap")
	}
	typeKey(m, "]")
	if m.view != "projects" {
		t.Fatal("next catalog tab did not wrap")
	}
	typeKey(m, "v")
	typeKey(m, "5")
	typeKey(m, "[")
	if m.side.tab != len(previewTabs)-1 || m.view != "projects" {
		t.Fatal("preview tabs")
	}
	typeKey(m, "]")
	pressKey(m, tea.KeyRight)
	if m.side.tab != 0 {
		t.Fatal("right arrow switched preview")
	}
	typeKey(m, "4")
	typeKey(m, "]")
	if m.progressTab != failedJobs || m.view != "projects" {
		t.Fatal("progress tabs")
	}
	typeKey(m, "[")
	pressKey(m, tea.KeyLeft)
	if m.progressTab != recentJobs {
		t.Fatal("left arrow switched progress")
	}
	for _, panel := range []string{"2", "3"} {
		typeKey(m, panel)
		typeKey(m, "]")
		if m.view != "projects" || m.progressTab != recentJobs || m.side.tab != 0 {
			t.Fatal("bracket escaped panel", panel)
		}
	}
	typeKey(m, "1")
	pressKey(m, tea.KeyCtrlK)
	typeKey(m, "Show tree")
	pressKey(m, tea.KeyEnter)
	if !m.tree || m.view != "projects" {
		t.Fatal("palette did not toggle tree mode")
	}
	typeKey(m, "/")
	typeKey(m, "[")
	typeKey(m, "]")
	if m.input.Value() != "[]" || m.view != "projects" || !m.tree {
		t.Fatal("brackets not passed to search")
	}
}

func TestQuitShortcutOutsidePrompts(t *testing.T) {
	q := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}
	for _, focus := range []int{1, 2, 3, 4, 5} {
		m := New(nil, app.Snapshot{}).(*model)
		m.focus = focus
		cmd := m.key(q)
		if cmd == nil {
			t.Fatalf("q ignored in panel %d", focus)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatalf("q did not quit from panel %d", focus)
		}
	}
	for _, prompt := range []string{"/", ":", "?"} {
		m := New(nil, app.Snapshot{}).(*model)
		typeKey(m, prompt)
		m.key(q)
		if m.input.Value() != "q" {
			t.Fatalf("q was not entered after %s", prompt)
		}
	}
}

func TestFetchSkipsOfflineSources(t *testing.T) {
	m := demoCatalog(3)
	offline, online := m.snapshot.Rows[0].Key, m.snapshot.Rows[2].Key
	m.row(offline).SourceOffline = true
	m.selected[offline] = true
	m.selectionChanged()
	typeKey(m, "F")
	if m.toast == nil || m.request.kind != "" || m.dialog != nil {
		t.Fatal("expected a notification without a fetch request")
	}
	m.selected[online] = true
	m.selectionChanged()
	for _, kind := range []string{"fetch", "sync"} {
		b := m.reviewBatch(kind, m.keys())
		if len(b.ready) != 1 || b.ready[0] != online || len(b.conflicts) != 1 || !strings.Contains(b.conflicts[0], fetchPausedReason) || m.stats.ready[kind] != 1 {
			t.Fatalf("%s review: %+v", kind, b)
		}
	}
	if batchReason("default", m.row(offline)) != "" {
		t.Fatal("local branch switch should still be available")
	}
}
