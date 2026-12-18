package tui

import (
	"testing"

	"gitmate/internal/app"
	"gitmate/internal/domain"

	tea "github.com/charmbracelet/bubbletea"
)

func TestLocalTreeFollowsAssignmentAndProjectsKeepsNamespace(t *testing.T) {
	key := domain.Key{Instance: "lab", ProjectID: 1}
	const root = "/Users/demo/GIT"
	snapshot := func(category, prefix, rel string) app.Snapshot {
		return app.Snapshot{Rows: []domain.Row{
			{
				Project:    domain.Project{Key: key, NamespacePath: "org/platform/team/api", Path: "api", Available: true},
				Assignment: &domain.Assignment{Key: key, Category: category, NamespaceRoot: prefix, RelativePath: rel},
				LocalPath:  root + "/" + category + "/" + rel,
				Repo:       domain.Repository{Key: key, Present: true},
			},
			{Project: domain.Project{Key: domain.Key{Instance: "lab", ProjectID: 2}, NamespacePath: "org/remote", Path: "remote", Available: true}},
		}}
	}
	before := snapshot("old", "", "org/platform/team/api")
	after := snapshot("work", "org/platform", "team/api")
	m := New(nil, before).(*model)
	m.workspace = root
	m.settings.ui.CompactFolders = true
	m.setView("local", "")
	id := "project:" + key.String()
	m.focusEntry(id)
	assertParent := func(want string) {
		t.Helper()
		if got := m.current(); got.id != id || got.parent != want {
			t.Fatalf("focus %s under %s, want %s under %s", got.id, got.parent, id, want)
		}
	}
	assertParent("local/GIT/old/org/platform/team")
	m.setCollapsed("local/GIT/work", true)
	m.setCollapsed("local/GIT/work/team", true)
	stale := snapshotMsg{refreshVersion: m.refreshVersion, state: before}
	m.Update(assignmentChangedMsg{})
	fresh := snapshotMsg{refreshVersion: m.refreshVersion, state: after}
	m.Update(fresh)
	m.Update(stale)
	assertParent("local/GIT/work/team")
	if len(m.treeProjects) != 1 || len(m.entries) != 4 || m.entries[0].id != "local/GIT" || m.entries[1].id != "local/GIT/work" {
		t.Fatalf("unexpected local tree: %+v", m.entries)
	}
	pressKey(m, tea.KeyTab)
	if got := m.current().cells[0]; got != "GIT/work/team/api" {
		t.Fatalf("local list path %q", got)
	}
	pressKey(m, tea.KeyTab)
	assertParent("local/GIT/work/team")
	m.treeKey("z")
	m.Update(fresh)
	if len(m.entries) != 1 || m.current().id != "local/GIT" {
		t.Fatal("unchanged snapshot reopened manually folded local folders")
	}
	m.setView("projects", "")
	m.focusEntry(id)
	assertParent("projects/lab/org/platform/team")
	pressKey(m, tea.KeyTab)
	if got := m.current().cells[0]; got != "org/platform/team/api" {
		t.Fatalf("server path %q", got)
	}
}

func TestLocalTreeUsesConfiguredRootName(t *testing.T) {
	m := New(nil, app.Snapshot{}).(*model)
	m.workspace = "/Volumes/code/sources"
	m.view = "local"
	row := domain.Row{LocalPath: "/Volumes/code/sources/personal/example"}
	if got := m.catalogPath(&row); got != "sources/personal/example" {
		t.Fatalf("local path %q", got)
	}
}
