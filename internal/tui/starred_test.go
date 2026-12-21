package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"gitmate/internal/config"
)

func TestStarredCatalog(t *testing.T) {
	m := demoCatalog(4)
	m.width = 180
	for i := range m.snapshot.Rows {
		r := &m.snapshot.Rows[i]
		r.Starred = i < 3
		r.StarOnly = i == 1
		r.Provider = config.GitLabProvider
		if i == 1 {
			r.Provider = config.GitHubProvider
		}
	}
	m.rebuild()
	if m.projectCount != 3 || m.projectTotal != 3 || m.tabCounts["projects"] != 3 || m.tabCounts["starred"] != 3 {
		t.Fatalf("unexpected catalog counts: %v", m.tabCounts)
	}
	for _, entry := range m.entries {
		if entry.row.StarOnly {
			t.Fatal("external star leaked into Projects")
		}
	}
	if !strings.Contains(ansi.Strip(m.View()), "› ★") {
		t.Fatal("missing star on a regular project")
	}
	head := catalogHeader(m)
	before, _, ok := strings.Cut(head, "★ Starred 3")
	if !ok || !strings.Contains(before, "Remote") {
		t.Fatal(head)
	}
	clickAt(m, ansi.StringWidth(before), 0, false)
	if m.view != "starred" || m.projectCount != 3 {
		t.Fatal(m.view, m.projectCount)
	}
	pressKey(m, tea.KeyTab)
	if !m.tree || len(m.treeProjects) != 3 {
		t.Fatal("tree mismatch")
	}
	for _, test := range []struct {
		arg string
		n   int
	}{
		{"github", 1}, {"gitlab", 2}, {"remote", 1}, {"local", 2}, {"github local:true", 0}, {"", 3},
	} {
		m.command(":starred " + test.arg)
		if m.view != "starred" || m.projectCount != test.n {
			t.Fatalf("starred %q: %d", test.arg, m.projectCount)
		}
	}
	m.command("local")
	m.setTree(false)
	if m.projectCount != 2 || !strings.Contains(ansi.Strip(m.View()), "› ★") {
		t.Fatal("missing local star")
	}
	m.command("projects")
	if m.projectCount != 3 || m.tabCounts["projects"] != 3 {
		t.Fatal("incorrect project counts")
	}
	m.prompt("command", "starred gith")
	if choices := m.suggestions(); len(choices) != 1 || choices[0].value != "starred github" {
		t.Fatal(choices)
	}
	pressKey(m, tea.KeyTab)
	pressKey(m, tea.KeyEnter)
	if m.view != "starred" || m.projectCount != 1 || m.query != "provider:github" {
		t.Fatal("wrong completion", m.view, m.query)
	}
}

func TestStarredTabDefaults(t *testing.T) {
	m := demoCatalog(1)
	m.settings.ui.Tabs = []string{"projects", "local", "remote", "hidden", "outdated", "issues"}
	if m.catalogTabs()[3] != "starred" {
		t.Fatal("previous generated tab layout")
	}
	m.settings.ui.Tabs = []string{"projects", "local"}
	if len(m.catalogTabs()) != 2 {
		t.Fatal("overrode custom tabs")
	}
	m.command("starred")
	if m.view != "starred" || m.projectCount != 0 {
		t.Fatal(m.view)
	}
}

func TestStarsDoNotChangeProjectMembership(t *testing.T) {
	m := demoCatalog(50)
	for i := range m.snapshot.Rows {
		r := &m.snapshot.Rows[i]
		r.Provider = config.GitHubProvider
		r.Starred = true
		r.StarOnly = i >= 20
	}
	for _, tree := range []bool{false, true} {
		m.switchView("projects", "", tree, "")
		if m.projectCount != 20 || m.projectTotal != 20 || m.tabCounts["starred"] != 50 {
			t.Fatalf("tree=%t: projects=%d, tabs=%v", tree, m.projectCount, m.tabCounts)
		}
		for _, e := range m.entries {
			if e.row != nil && e.row.StarOnly {
				t.Fatal("external star in Projects", e.row.Key)
			}
		}
		m.selectTab("starred")
		if m.projectCount != 50 || m.tabCounts["projects"] != 20 {
			t.Fatalf("tree=%t: starred=%d, tabs=%v", tree, m.projectCount, m.tabCounts)
		}
	}
}
