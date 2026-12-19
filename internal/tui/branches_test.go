package tui

import (
	"strings"
	"testing"

	"gitmate/internal/app"
	"gitmate/internal/domain"
	"gitmate/internal/git"
	"gitmate/internal/workspace"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestGroupedActionsAndBranchReview(t *testing.T) {
	m := demoCatalog(3)
	m.Update(tea.WindowSizeMsg{Width: 152, Height: 40})
	var projects []app.BranchReview
	for i := range m.snapshot.Rows {
		r := &m.snapshot.Rows[i]
		r.Web = "https://example.test/team"
		if !r.Repo.Present {
			continue
		}
		r.LocalPath = "/tmp/" + r.NamespacePath
		r.Repo.Git = domain.GitStatus{Branch: "feature"}
		refs := git.Branches{Default: "main", Current: r.Repo.Git, Local: map[string]git.Branch{"feature": {Name: "feature", OID: "a"}}, Remote: map[string]git.Branch{"main": {Name: "main", OID: "b"}, "feature": {Name: "feature", OID: "a"}}}
		projects = append(projects, app.BranchReview{Key: r.Key, Path: r.LocalPath, Refs: refs})
	}
	pressKey(m, tea.KeyCtrlA)
	open := func(key string, ps []app.BranchReview) {
		t.Helper()
		typeKey(m, "a")
		if m.dialog == nil {
			t.Fatal("no menu")
		}
		screen := ansi.Strip(m.View())
		for _, s := range []string{"Repository", "Branches", "Organization", "Current project", "Browser", "Lazygit", "Editor", "Copy paths", "Set upstream", "Clean merged branches", "Switch branch", "Sync", "Prune origin"} {
			if !strings.Contains(screen, s) {
				t.Fatalf("missing %s: %s", s, screen)
			}
		}
		if strings.Contains(screen, "Stash") {
			t.Fatal("unexpected stash")
		}
		typeKey(m, key)
		if m.checkBranches == nil {
			t.Fatalf("no review %s", key)
		}
		defer m.checkBranches.cancel()
		m.Update(branchesMsg{m.checkBranches, ps})
	}
	open("m", projects)
	if len(m.dialog.batch.ready) != 2 || len(m.dialog.batch.conflicts) != 1 || !m.dialog.branches.options.Fetch {
		t.Fatal(m.dialog)
	}
	typeKey(m, "F")
	typeKey(m, "p")
	if m.dialog.branches.options.Fetch || !m.dialog.branches.options.Pull {
		t.Fatal("options ignored")
	}
	typeKey(m, "]")
	if !strings.Contains(ansi.Strip(m.View()), "feature → main") {
		t.Fatal(m.View())
	}
	pressKey(m, tea.KeyEsc)
	delete(projects[1].Refs.Remote, "feature")
	open("u", projects)
	if len(m.dialog.branches.jobs) != 1 || !strings.Contains(m.dialog.batch.preview[0], "origin/feature") || len(m.dialog.batch.conflicts) != 2 {
		t.Fatal(m.dialog.batch)
	}
	pressKey(m, tea.KeyEsc)
	open("b", projects)
	typeKey(m, "]")
	if !strings.Contains(ansi.Strip(m.View()), "1/2") {
		t.Fatal("missing aggregate counts")
	}
	typeKey(m, "/")
	typeKey(m, "m")
	pressKey(m, tea.KeyEnter)
	pressKey(m, tea.KeyEnter)
	if len(m.dialog.batch.ready) != 2 || m.dialog.branches.options.Name != "main" {
		t.Fatal(m.dialog)
	}
	pressKey(m, tea.KeyEsc)
	clear(m.selected)
	m.selected[projects[0].Key] = true
	m.selectionChanged()
	open("u", projects[:1])
	if !strings.Contains(ansi.Strip(m.View()), "Recommended") {
		t.Fatal(m.View())
	}
	pressKey(m, tea.KeyEnter)
	pressKey(m, tea.KeyEnter)
	if m.request.kind != "upstream" || m.request.key != projects[0].Key {
		t.Fatal(m.request)
	}
}

func TestForgetMissingConfirmation(t *testing.T) {
	m := demoCatalog(1)
	m.Update(tea.WindowSizeMsg{Width: 132, Height: 34})
	r := m.row(m.snapshot.Rows[0].Key)
	r.Repo = domain.Repository{}
	r.Assignment = &domain.Assignment{Key: r.Key, Managed: true, Workspace: "home", RelativePath: "temp"}
	r.LocalPath = "/workspace/home/temp"
	pressKey(m, tea.KeySpace)
	typeKey(m, "a")
	typeKey(m, "d")
	if m.checkDelete == nil {
		t.Fatal("missing cannot be cleared")
	}
	defer m.checkDelete.cancel()
	m.Update(deleteReviewMsg{review: m.checkDelete, plans: []app.CheckoutDeletion{{DeleteTarget: workspace.DeleteTarget{Assignment: *r.Assignment, Path: r.LocalPath}}}})
	screen := ansi.Strip(m.View())
	if !strings.Contains(screen, "Forget only") || strings.Contains(screen, "Permanently") || !strings.Contains(screen, r.LocalPath) {
		t.Fatal(screen)
	}
	pressKey(m, tea.KeyEnter)
	if m.request.kind != "" || len(m.selected) != 1 {
		t.Fatal("cancel failed")
	}
}
