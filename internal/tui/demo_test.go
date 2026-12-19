package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"gitmate/internal/domain"
)

func TestDemoReadOnly(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := Demo("dev", "en").(*model)
	if m.core != nil || m.settings.dir != "" || !m.demo || m.current().row == nil {
		t.Fatal("demo isolation")
	}
	pressKey(m, tea.KeySpace)
	for _, key := range []string{"d", "H", "F", "p", "m", "l", "r", "t", "o", "e", "b", "y", "c"} {
		cmd := m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
		if cmd != nil || m.dialog != nil || m.toast == nil {
			t.Fatalf("%s escaped demo", key)
		}
		m.dismissToast()
	}
	m.command("settings")
	if m.popup != nil {
		t.Fatal("opened real settings")
	}
	m.command("github")
	if m.projectCount != 4 {
		t.Fatalf("GitHub filter: %d", m.projectCount)
	}
	if err := m.SaveState(); err != nil {
		t.Fatal(err)
	}
}

func TestDemoPanelSizes(t *testing.T) {
	for _, lang := range []string{"en", "ru"} {
		for _, size := range [][2]int{{24, 9}, {44, 15}, {67, 20}, {80, 24}, {96, 26}, {160, 40}} {
			m := Demo("dev", lang).(*model)
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			check := func(stage string) {
				t.Helper()
				lines := strings.Split(ansi.Strip(m.View()), "\n")
				if len(lines) != m.height {
					t.Fatalf("%v %s height %d", size, stage, len(lines))
				}
				for i, line := range lines {
					if n := ansi.StringWidth(line); n > m.width {
						t.Fatalf("%v %s line %d width %d: %s", size, stage, i, n, line)
					}
				}
			}
			check("tree")
			typeKey(m, "a")
			check("actions")
			typeKey(m, "/")
			typeKey(m, "zzz")
			check("empty results")
			pressKey(m, tea.KeyEsc)
			pressKey(m, tea.KeyEsc)
			typeKey(m, "v")
			typeKey(m, "5")
			typeKey(m, "]")
			check("preview")
			typeKey(m, "4")
			check("progress")
		}
	}
}

func TestProgressRefreshKeepsTreeAndFocus(t *testing.T) {
	m := Demo("dev", "en").(*model)
	root, first, selection := m.treeCache.root, &m.entries[0], m.current().id
	m.focus = 4
	next := m.snapshot
	next.Operations = []domain.Operation{{ID: 20, Key: domain.Key{Instance: "acme"}, Status: domain.Running, Kind: "discovery", Progress: "Page 8"}, next.Operations[0]}
	m.Update(snapshotMsg{state: next})
	out := ansi.Strip(strings.Join(m.progressLines(70, 6), " "))
	if !strings.Contains(out, "Page 8") || !strings.Contains(out, "68%") || root != m.treeCache.root || first != &m.entries[0] || m.current().id != selection {
		t.Fatal(out)
	}
	m.setCollapsed("projects/acme/platform", true)
	m.rebuild()
	if root != m.treeCache.root {
		t.Fatal("fold rebuilt tree")
	}
	next.RowsVersion++
	m.Update(snapshotMsg{state: next})
	if root == m.treeCache.root {
		t.Fatal("kept obsolete tree")
	}
}

func TestActionFilterAndMouse(t *testing.T) {
	m := Demo("dev", "en").(*model)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m.openActions()
	typeKey(m, "/")
	for _, r := range "editor" {
		typeKey(m, string(r))
	}
	if len(m.dialog.actions) != 2 || m.dialog.actions[m.dialog.cursor].key != "e" {
		t.Fatal(m.dialog.actions)
	}
	pressKey(m, tea.KeyEsc)
	_, h, _ := m.actionLayout(m.height - footerHeight)
	y := (m.height-footerHeight-h)/2 + 1
	m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 60, Y: y + 2})
	if m.dialog == nil || m.dialog.cursor != 2 {
		t.Fatal("mouse must move the cursor without launching a tool")
	}
}

func BenchmarkIdleCatalog(b *testing.B) {
	for _, n := range []int{1000, 10000, 50000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			m := demoCatalog(n)
			m.snapshot.RowsVersion = 1
			m.setTree(true)
			msg := snapshotMsg{state: m.snapshot}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				m.Update(msg)
			}
		})
	}
}

func TestBatchProgressIgnoresUnrelatedFetch(t *testing.T) {
	m := demoCatalog(3)
	a, b := m.snapshot.Rows[0].Key, m.snapshot.Rows[2].Key
	m.submitGit("fetch", []domain.Key{a, b})
	m.request.submitted = true
	m.snapshot.Operations = []domain.Operation{
		{Key: a, ID: 3, Kind: "fetch", Status: domain.Running},
		{Key: b, ID: 2, Kind: "fetch", Status: domain.Success},
		{Key: domain.Key{Instance: "demo", ProjectID: 99}, ID: 1, Kind: "fetch", Status: domain.Success},
	}
	m.row(a).Operation = &m.snapshot.Operations[0]
	m.row(b).Operation = &m.snapshot.Operations[1]
	m.updateBatchProgress()
	if !strings.Contains(ansi.Strip(m.progressLines(40, 5)[0]), "1/2") {
		t.Fatal("expected one of two submitted projects")
	}
	m.row(a).Operation.Status = domain.Failed
	m.updateBatchProgress()
	if m.request.running || m.request.done != 2 {
		t.Fatal("finished batch remained active")
	}
}

func TestCheckingAndStaleScopes(t *testing.T) {
	m := demoCatalog(1)
	r := m.current().row
	r.Assignment = &domain.Assignment{Managed: true}
	r.Repo = domain.Repository{}
	r.Checking, r.Stale = true, true
	if r.Status("missing") || projectIssue(r) || projectState(*r) != "Checking" || batchReason("clone", r) == "" {
		t.Fatal("unverified path was treated as absent")
	}
	r.Checking = false
	if !projectIssue(r) || projectState(*r) != "Missing" || !r.Status("stale") {
		t.Fatal("verified missing path or stale filter lost")
	}
}

func TestFuzzyRankAndUnicode(t *testing.T) {
	m := demoCatalog(2)
	m.snapshot.Rows[0].NamespacePath = "platform/d-e-m-o"
	m.snapshot.Rows[1].NamespacePath = "platform/demo"
	m.command("projects ~demo")
	if m.projectCount != 2 || m.current().row == nil || m.current().row.ProjectID != 2 {
		t.Fatal("tree ranking")
	}
	m.setTree(false)
	if len(m.entries) != 2 || m.entries[0].row.ProjectID != 2 {
		t.Fatal("path ranking")
	}
	if p, ok := fuzzySpan("Команда/Пример", "кпр"); !ok || len(p) != 3 {
		t.Fatalf("unicode offsets: %v", p)
	}
}
