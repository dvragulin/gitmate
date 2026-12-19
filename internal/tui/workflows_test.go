package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gitmate/internal/config"
	"gitmate/internal/domain"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestPanelLayoutSurvivesRestart(t *testing.T) {
	m := demoCatalog(4)
	m.settings.dir = t.TempDir()
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 36})
	g := m.geometry()
	drag := func(x, y, toX, toY int) {
		m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: x, Y: y})
		m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion, X: toX, Y: toY})
		m.Update(tea.MouseMsg{Action: tea.MouseActionRelease, X: toX, Y: toY})
	}
	w, _ := m.panelSize(2)
	drag(w, g.catalogHeight+1, w+5, g.catalogHeight+1)
	drag(3, g.catalogHeight, 3, g.catalogHeight-3)
	if resized, h := m.panelSize(2); resized != w+5 || h != g.dashboardHeight+3 {
		t.Fatalf("resize %d %d", resized, h)
	}
	typeKey(m, "3")
	typeKey(m, "-")
	if slices.Contains(m.bottomPanels(), 3) {
		t.Fatal("panel not hidden")
	}
	if err := m.SaveState(); err != nil {
		t.Fatal(err)
	}
	restored := NewWithSettings(nil, m.snapshot, m.settings).(*model)
	if restored.layout != m.layout {
		t.Fatal("preferences lost", restored.layout)
	}
	typeKey(restored, "3")
	typeKey(restored, "3")
	if restored.layout.Hidden[3] || !restored.zoom {
		t.Fatal("restore and zoom")
	}
	typeKey(restored, "0")
	if restored.layout != (panelLayout{}) || restored.zoom {
		t.Fatal("reset")
	}
}

func TestGroupCountsSelectionAndParent(t *testing.T) {
	m := demoCatalog(4)
	m.Update(tea.WindowSizeMsg{Width: 180, Height: 36})
	pressKey(m, tea.KeyTab)
	parent := m.current().parent
	pressKey(m, tea.KeyBackspace)
	if !m.current().tree || m.current().id != parent {
		t.Fatal("parent not focused")
	}
	pressKey(m, tea.KeySpace)
	title, lines := m.contextSummary()
	if title != "Selection" || m.groupSelected(m.current()) != 4 {
		t.Fatal(title, lines)
	}
	screen := ansi.Strip(m.View())
	for _, want := range []string{"✓4", "4 · 2 local", "Selected: 4", "Behind: 2", "Remote: 2", "demo (4)", "F fetch (2)", "c clone (2)", "h hide (4)", "? help"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("missing %q\n%s", want, screen)
		}
	}
	pressKey(m, tea.KeySpace)
	if m.groupSelected(m.current()) != 0 {
		t.Fatal("selection count stale")
	}
}

func TestBatchReviewAndRecheck(t *testing.T) {
	m := demoCatalog(6)
	for i := range m.snapshot.Rows {
		r := &m.snapshot.Rows[i]
		r.Repo.Present = true
		r.Repo.Git = domain.GitStatus{Branch: "main", Upstream: "origin/main", Behind: 8}
	}
	m.snapshot.Rows[1].Repo.Git.Dirty = true
	m.snapshot.Rows[2].Repo.Git.Ahead = 1
	m.snapshot.Rows[3].Repo.Git.Behind = 0
	m.snapshot.Rows[4].Repo.Present = false
	pressKey(m, tea.KeyCtrlA)
	typeKey(m, "a")
	typeKey(m, "p")
	if m.dialog == nil || m.dialog.kind != "batch" || len(m.dialog.batch.ready) != 2 || m.request.kind != "" {
		t.Fatal("early submission or wrong targets")
	}
	typeKey(m, "]")
	if !strings.Contains(m.View(), "api-006") {
		t.Fatal(m.View())
	}
	pressKey(m, tea.KeyTab)
	for _, reason := range []string{"Local changes", "Branches diverged", "No known incoming commits", "No local checkout"} {
		if !strings.Contains(m.View(), reason) {
			t.Fatal(reason)
		}
	}
	m.snapshot.Rows[5].Repo.Git.Dirty = true
	pressKey(m, tea.KeyEnter)
	if m.dialog == nil || m.dialog.cursor != 1 || m.request.kind != "" || !strings.Contains(m.View(), "Targets changed") {
		t.Fatal("stale targets submitted")
	}
	pressKey(m, tea.KeyLeft)
	pressKey(m, tea.KeyEnter)
	if m.request.kind != "pull" || m.request.count != 1 || m.request.key.ProjectID != 1 {
		t.Fatal(m.request)
	}
}

func TestBatchFetchCloneHide(t *testing.T) {
	for _, tc := range []struct {
		key, kind string
		count     int
	}{{"F", "fetch", 2}, {"c", "clone", 2}, {"h", "hide", 4}} {
		m := demoCatalog(4)
		pressKey(m, tea.KeyCtrlA)
		typeKey(m, tc.key)
		if m.dialog == nil || m.dialog.gitAction != tc.kind || len(m.dialog.batch.ready) != tc.count || m.busy {
			t.Fatal(tc)
		}
		pressKey(m, tea.KeyRight)
		pressKey(m, tea.KeyEnter)
		if m.dialog != nil || m.busy || m.request.kind != "" || len(m.selected) != 4 {
			t.Fatal("cancel", tc)
		}
	}
	m := demoCatalog(3)
	typeKey(m, "a")
	typeKey(m, "c")
	if m.dialog.kind != "actions-menu" || m.busy {
		t.Fatal("disabled action")
	}
	pressKey(m, tea.KeyEsc)
	pressKey(m, tea.KeyCtrlA)
	typeKey(m, "a")
	typeKey(m, "C")
	if len(m.selected) != 0 {
		t.Fatal("clear selection")
	}
}

func TestProgressTabsAndRetry(t *testing.T) {
	m := demoCatalog(3)
	k := m.snapshot.Rows[0].Key
	m.snapshot.Operations = []domain.Operation{
		{ID: 4, Kind: "discovery", Status: domain.Running},
		{ID: 3, Kind: "clone", Status: domain.Running},
		{ID: 2, Kind: "fetch", Key: k, Status: domain.Running},
		{ID: 1, Kind: "pull", Key: k, Status: domain.Failed, Error: "bad branch"},
	}
	typeKey(m, "4")
	typeKey(m, "[")
	typeKey(m, "j")
	typeKey(m, "j")
	if rows, i := m.progressRows(); len(rows) != 3 || rows[i].ID != 2 {
		t.Fatal(rows, i)
	}
	pressKey(m, tea.KeyEnter)
	if m.dialog == nil || m.dialog.operation != 2 {
		t.Fatal("details")
	}
	pressKey(m, tea.KeyEsc)
	typeKey(m, "[")
	if rows, _ := m.progressRows(); len(rows) != 1 || rows[0].ID != 1 {
		t.Fatal(rows)
	}
	typeKey(m, "r")
	if m.dialog == nil || m.dialog.kind != "pull" || m.request.kind != "" {
		t.Fatal("retry must prompt")
	}
	pressKey(m, tea.KeyEsc)
	if m.request.kind != "" {
		t.Fatal("cancelled retry")
	}
}

func TestNumericSortAndGitCells(t *testing.T) {
	m := demoCatalog(3)
	m.snapshot.Rows[2].Repo.Git.Behind = 23
	m.snapshot.Rows[0].Repo.Git.Changed = 5
	m.snapshot.Rows[0].Repo.Git.Untracked = 7
	if got := gitIndicators(m.snapshot.Rows[0]); got != "↑2 ↓3 ●5 ?7" {
		t.Fatal(got)
	}
	m.Update(tea.WindowSizeMsg{Width: 35, Height: 12})
	typeKey(m, "s")
	for i := 0; i < 5; i++ {
		typeKey(m, "j")
	}
	pressKey(m, tea.KeyEnter)
	if m.entries[0].row.ProjectID != 3 {
		t.Fatal("behind not numeric")
	}
	typeKey(m, "S")
	if m.entries[0].row.ProjectID != 2 {
		t.Fatal("reverse")
	}
	m.snapshot.Rows[0].Repo.LastFetch = time.Now()
	typeKey(m, "s")
	typeKey(m, "j")
	pressKey(m, tea.KeyEnter)
	if m.entries[0].row.ProjectID != 1 {
		t.Fatal("hidden field sort")
	}
}

func TestSettingsPagesAndConfirmation(t *testing.T) {
	m := demoCatalog(1)
	m.settings.dir = t.TempDir()
	path := filepath.Join(m.settings.dir, "config.yaml")
	if err := os.WriteFile(path, []byte("version: 1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	m.command("settings")
	pressKey(m, tea.KeyEnd)
	pressKey(m, tea.KeySpace)
	if m.settings.ui.EnableMouse {
		t.Fatal("mouse stayed enabled")
	}
	for i := 0; i < 3; i++ {
		typeKey(m, "]")
	}
	pressKey(m, tea.KeySpace)
	pressKey(m, tea.KeyTab)
	if !strings.Contains(m.View(), "Open repository actions") {
		t.Fatal(m.View())
	}
	pressKey(m, tea.KeyCtrlS)
	cfg, err := config.Load(path)
	if err != nil || !cfg.UI.ConfirmFetch || cfg.UI.EnableMouse {
		t.Fatal(cfg.UI, err)
	}
	pressKey(m, tea.KeySpace)
	typeKey(m, "F")
	if m.dialog == nil || m.dialog.gitAction != "fetch" || m.request.kind != "" {
		t.Fatal("missing fetch prompt")
	}
}

func TestGroupedErrorsOpenDetails(t *testing.T) {
	m := demoCatalog(2)
	first := domain.Operation{ID: 1, Kind: "fetch", Status: domain.Failed, Error: "first error"}
	next := domain.Operation{ID: 2, Kind: "fetch", Status: domain.Failed, Error: "second error"}
	m.operationNotices(nil, []domain.Operation{first})
	m.operationNotices([]domain.Operation{first}, []domain.Operation{next, first})
	if len(m.events) != 1 || !strings.Contains(m.toast.text, "2 tasks") {
		t.Fatal(m.events)
	}
	pressKey(m, tea.KeyEnter)
	if m.toast != nil || m.dialog == nil || !strings.Contains(m.View(), "first error") || !strings.Contains(m.View(), "second error") {
		t.Fatal("grouped details lost")
	}
}

func TestReviewAndDashboardDimensions(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		for _, size := range [][2]int{{24, 9}, {35, 12}, {64, 20}, {86, 14}, {96, 20}, {154, 40}} {
			m := demoCatalog(12)
			m.settings.ui.Language = lang
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			check := func(stage string) {
				t.Helper()
				lines := strings.Split(m.View(), "\n")
				if len(lines) != size[1] {
					t.Fatalf("%s %v height %d", stage, size, len(lines))
				}
				for _, line := range lines {
					if ansi.StringWidth(line) != size[0] {
						t.Fatalf("%s %v width %d: %s", stage, size, ansi.StringWidth(line), ansi.Strip(line))
					}
				}
			}
			pressKey(m, tea.KeyCtrlA)
			for _, key := range []string{"F", "c", "h", "p", "s", "a"} {
				typeKey(m, key)
				check(key)
				if m.dialog != nil && m.dialog.kind == "batch" {
					pressKey(m, tea.KeyTab)
					check("preview")
					pressKey(m, tea.KeyTab)
					check("conflicts")
				}
				pressKey(m, tea.KeyEsc)
			}
			m.command("settings")
			for range settingPages {
				check("settings")
				pressKey(m, tea.KeyTab)
			}
			pressKey(m, tea.KeyEsc)
			for _, key := range []string{"4", "-", "2", "-", "3", "-", "0"} {
				typeKey(m, key)
				check("layout")
			}
		}
	}
}

func TestLargeReviewAndFilteredTree(t *testing.T) {
	if testing.Short() {
		t.Skip("large catalog")
	}
	m := demoCatalog(13625)
	pressKey(m, tea.KeyTab)
	typeKey(m, "z")
	m.Update(foldMsg(m.foldGeneration))
	pressKey(m, tea.KeyCtrlA)
	if len(m.entries) != 1 || m.groupSelected(m.current()) != 13625 {
		t.Fatal("collapsed group count")
	}
	typeKey(m, "h")
	pressKey(m, tea.KeyTab)
	pressKey(m, tea.KeyEnd)
	if !strings.Contains(m.View(), "api-13625") {
		t.Fatal("preview not scrollable to last project")
	}
	pressKey(m, tea.KeyEsc)
	pressKey(m, tea.KeyEsc)
	typeKey(m, "/")
	typeKey(m, "api-13625")
	if m.projectCount != 1 || m.current().row == nil || m.current().row.ProjectID != 13625 {
		t.Fatal("search did not reveal match")
	}
	pressKey(m, tea.KeyEsc)
	if len(m.entries) != 1 {
		t.Fatal("lost collapsed group")
	}
}
