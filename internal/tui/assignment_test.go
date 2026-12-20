package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitmate/internal/app"
	"gitmate/internal/config"
	"gitmate/internal/domain"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func assignmentCatalog(t *testing.T, n int) *model {
	m := demoCatalog(n)
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m.workspace = base
	m.snapshot.Workspaces = []config.Workspace{{Name: "home", Path: filepath.Join(base, "home"), Default: true}}
	for i := range m.snapshot.Rows {
		m.selected[m.snapshot.Rows[i].Key] = true
	}
	m.rebuild()
	return m
}

func reviewPlacement(t *testing.T, m *model) {
	t.Helper()
	cmd := m.checkPlacement(false)
	msg := cmd().(placementMsg)
	m.Update(msg)
	if msg.err != nil {
		t.Fatal(msg.err)
	}
}

func TestPlacementLiveTree(t *testing.T) {
	m := assignmentCatalog(t, 3)
	m.snapshot.Rows[0].Repo = domain.Repository{}
	m.side.open = true
	typeKey(m, "c")
	reviewPlacement(t, m)
	d := m.dialog.placement
	if d.ready != 2 || len(d.skipped) != 1 || !d.options.Clone || d.focus != focusPath {
		t.Fatal(d.review)
	}
	view := ansi.Strip(m.View())
	for _, part := range []string{"Clone", "Full repository path", "Custom path", "api-001", "api-002", "Ready: 2", "Skipped: 1", "✓"} {
		if !strings.Contains(view, part) {
			t.Fatal(view)
		}
	}
	old := m.checkPlacement(false)()
	pressKey(m, tea.KeyEnd)
	reviewPlacement(t, m)
	m.Update(old)
	if d.options.Prefix != "dev/team/platform" || d.review.Items[0].Change.To != filepath.Join(m.snapshot.Workspaces[0].Path, "api-001") {
		t.Fatal("stale preview", d.review)
	}
	typeKey(m, "[")
	if d.tab != 2 || !strings.Contains(ansi.Strip(m.View()), "Already cloned") {
		t.Fatal(m.View())
	}
	typeKey(m, "?")
	pressKey(m, tea.KeyEsc)
	if d.tab != 2 || d.options.Prefix != "dev/team/platform" {
		t.Fatal("help reset path selection")
	}
	pressKey(m, tea.KeyEsc)
	m.Update(old)
	if m.dialog != nil || len(m.selected) != 3 {
		t.Fatal("cancel lost selection or reopened preview")
	}
}

func TestPlacementMixedAndMouse(t *testing.T) {
	m := assignmentCatalog(t, 2)
	r := &m.snapshot.Rows[0]
	r.Repo = domain.Repository{}
	r.Assignment = &domain.Assignment{Key: r.Key, Workspace: "home", WorkspacePath: m.snapshot.Workspaces[0].Path, RelativePath: "keep"}
	r.LocalPath = filepath.Join(m.snapshot.Workspaces[0].Path, "keep")
	typeKey(m, "c")
	reviewPlacement(t, m)
	d := m.dialog.placement
	click := func(f, i int) {
		t.Helper()
		g := m.placementLayout()
		_, hits := m.placementBox()
		for _, h := range hits {
			if h.focus == f && h.index == i {
				m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: (m.width-g.width)/2 + 1 + h.x, Y: (m.height-footerHeight-g.height)/2 + 1 + h.y})
				return
			}
		}
		t.Fatal("missing clickable target", f, i)
	}
	click(focusPath, d.customIndex()+len(d.prefixes))
	reviewPlacement(t, m)
	if d.ready != 2 || d.review.Items[0].Change.To != r.LocalPath || !d.review.Items[0].Kept || d.review.Items[1].Change.To != filepath.Join(m.snapshot.Workspaces[0].Path, "api-002") {
		t.Fatal(d.review)
	}
	click(hitKeep, 0)
	reviewPlacement(t, m)
	if d.review.Items[0].Kept || d.review.Items[0].Change.To != filepath.Join(m.snapshot.Workspaces[0].Path, "api-001") {
		t.Fatal(d.review)
	}
	click(hitTab, 1)
	if d.tab != 1 {
		t.Fatal(d.tab)
	}
	click(focusSubmit, 1)
	if m.dialog != nil {
		t.Fatal("cancel button")
	}
}

func TestPlacementCustomAndCompletion(t *testing.T) {
	m := assignmentCatalog(t, 2)
	for i := range m.snapshot.Rows {
		m.snapshot.Rows[i].Repo = domain.Repository{}
	}
	if err := os.MkdirAll(filepath.Join(m.snapshot.Workspaces[0].Path, "tools"), 0700); err != nil {
		t.Fatal(err)
	}
	typeKey(m, "c")
	typeKey(m, "e")
	typeKey(m, "to")
	cmd := m.placementKey(tea.KeyMsg{Type: tea.KeyTab})
	m.Update(cmd())
	d := m.dialog.placement
	if d.input.Value() != "tools/" {
		t.Fatal(d.input.Value())
	}
	pressKey(m, tea.KeyEnter)
	reviewPlacement(t, m)
	if d.ready != 2 || d.review.Items[1].Change.To != filepath.Join(m.snapshot.Workspaces[0].Path, "tools/api-002") {
		t.Fatal(d.review)
	}
	typeKey(m, "e")
	typeKey(m, "other")
	pressKey(m, tea.KeyEsc)
	if d.options.Path != "tools/" {
		t.Fatal(d.options.Path)
	}
	pressKey(m, tea.KeyEsc)
	typeKey(m, "c")
	reviewPlacement(t, m)
	if m.dialog.placement.options.Path != "tools/" || m.dialog.placement.ready != 2 || m.dialog.placement.focus == focusSubmit {
		t.Fatal("draft not restored safely")
	}
	pressKey(m, tea.KeyEsc)
	delete(m.selected, m.snapshot.Rows[1].Key)
	typeKey(m, "c")
	if m.dialog.placement.options.Path != "" {
		t.Fatal("draft reused with a different selection")
	}
	typeKey(m, "e")
	typeKey(m, "tools/new")
	pressKey(m, tea.KeyEnter)
	reviewPlacement(t, m)
	if m.dialog.placement.review.Items[0].Change.To != filepath.Join(m.snapshot.Workspaces[0].Path, "tools/new") {
		t.Fatal(m.dialog.placement.review)
	}
}

func TestPlacementConflictsAndResize(t *testing.T) {
	m := assignmentCatalog(t, 120)
	a := &m.snapshot.Rows[0]
	a.NamespacePath = "DEV/team/platform/api-002"
	third := &m.snapshot.Rows[2]
	third.Assignment = &domain.Assignment{Key: third.Key, Workspace: "home", WorkspacePath: m.snapshot.Workspaces[0].Path, RelativePath: "dev/team/platform/api-004"}
	third.LocalPath = filepath.Join(m.snapshot.Workspaces[0].Path, "dev/team/platform/api-004")
	delete(m.selected, third.Key)
	typeKey(m, "m")
	reviewPlacement(t, m)
	d := m.dialog.placement
	if len(d.conflicts) != 3 || d.ready != 116 || len(d.prefixes) != 0 {
		t.Fatal(len(d.conflicts), d.ready, d.prefixes)
	}
	if !strings.Contains(ansi.Strip(m.View()), "Move ready only") {
		t.Fatal(m.View())
	}
	typeKey(m, "]")
	if d.tab != 1 {
		t.Fatal("conflicts not visible")
	}
	typeKey(m, "[")
	m.settings.ui.Language = "ru"
	for _, size := range [][2]int{{24, 9}, {46, 15}, {75, 28}, {100, 30}, {150, 42}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		pressKey(m, tea.KeyHome)
		pressKey(m, tea.KeyPgDown)
		if d.index == 0 {
			t.Fatal("did not scroll")
		}
		pressKey(m, tea.KeyEnd)
		lines := strings.Split(ansi.Strip(m.View()), "\n")
		if len(lines) != size[1] {
			t.Fatal(size, len(lines))
		}
		for _, l := range lines {
			if ansi.StringWidth(l) != size[0] {
				t.Fatal(size, l)
			}
		}
		if size[1] >= 15 && !strings.Contains(strings.Join(lines, ""), "api-120") {
			t.Fatal(size, lines)
		}
	}
	pressKey(m, tea.KeyEsc)
}

func TestSpaceKeepsCurrentRow(t *testing.T) {
	for _, tree := range []bool{false, true} {
		m := demoCatalog(4)
		m.setTree(tree)
		for i, e := range m.entries {
			if e.row == nil && !e.tree {
				continue
			}
			m.cursor = i
			for range 2 {
				pressKey(m, tea.KeySpace)
				if m.cursor != i || m.current().id != e.id {
					t.Fatal("cursor jumped", tree, i)
				}
			}
		}
	}
}

func TestPlacementCreatesWorkspaceInline(t *testing.T) {
	m := assignmentCatalog(t, 1)
	t.Setenv("XDG_CONFIG_HOME", m.workspace+"/cfg")
	t.Setenv("HOME", m.workspace)
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	core, err := app.Open(t.Context(), paths)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	m.core = core
	m.snapshot.Workspaces = core.Workspaces()
	typeKey(m, "m")
	typeKey(m, "n")
	typeKey(m, "work")
	pressKey(m, tea.KeyEnter)
	typeKey(m, m.workspace+"/new")
	cmd := m.placementKey(tea.KeyMsg{Type: tea.KeyEnter})
	m.Update(cmd())
	d := m.dialog.placement
	if d.options.Space != "work" || len(d.roots) != 2 || d.edit != "" {
		t.Fatal(d.note, d.options)
	}
	pressKey(m, tea.KeyEsc)
}

func TestPlacementOneConfirmationAndPartialSelection(t *testing.T) {
	m := assignmentCatalog(t, 3)
	r := &m.snapshot.Rows[0]
	r.Repo = domain.Repository{}
	if err := os.MkdirAll(filepath.Join(m.snapshot.Workspaces[0].Path, r.NamespacePath), 0700); err != nil {
		t.Fatal(err)
	}
	typeKey(m, "c")
	reviewPlacement(t, m)
	d := m.dialog.placement
	if d.ready != 1 || len(d.skipped) != 1 || len(d.conflicts) != 1 {
		t.Fatal(d.review)
	}
	pressKey(m, tea.KeyEnter)
	if d.focus != focusSubmit || d.locked {
		t.Fatal("should only focus the action")
	}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || !d.locked {
		t.Fatal("missing submission")
	}
	d.stop()
	m.Update(placementMsg{owner: d, generation: d.generation, submit: true, submitted: true, review: d.review})
	if m.dialog != nil || len(m.selected) != 2 || !m.selected[r.Key] || m.selected[m.snapshot.Rows[1].Key] {
		t.Fatal("only submitted rows should be deselected")
	}
}
