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

func TestDeleteConfirmation(t *testing.T) {
	m := demoCatalog(3)
	m.Update(tea.WindowSizeMsg{Width: 142, Height: 34})
	typeKey(m, "d")
	if m.busy || m.dialog != nil || m.toast == nil || !strings.Contains(m.toast.text, "Space") {
		t.Fatal("unmarked cursor was accepted")
	}
	first := m.row(m.snapshot.Rows[0].Key)
	first.LocalPath = "/workspace/home/demo/first"
	plan := app.CheckoutDeletion{DeleteTarget: workspace.DeleteTarget{Assignment: domain.Assignment{Key: first.Key}, Path: first.LocalPath}, Status: domain.GitStatus{Branch: "main", Dirty: true, Changed: 2, Untracked: 1, Upstream: "origin/main", Ahead: 3}}
	plan.ID.Inode = 1
	plan.Submodules = []git.DeletionSubmodule{{Path: first.LocalPath + "/deps/lib"}, {Path: first.LocalPath + "/client"}}
	pressKey(m, tea.KeySpace)
	m.move(1)
	pressKey(m, tea.KeySpace)
	start := func() deleteReviewMsg {
		t.Helper()
		typeKey(m, "d")
		if !m.busy || m.checkDelete == nil || m.dialog != nil {
			t.Fatal("missing preflight")
		}
		return deleteReviewMsg{review: m.checkDelete, plans: []app.CheckoutDeletion{plan}}
	}
	stale := start()
	pressKey(m, tea.KeyEsc)
	m.Update(stale)
	if m.dialog != nil || m.busy {
		t.Fatal("late preflight reopened cancelled review")
	}
	open := func() {
		t.Helper()
		msg := start()
		defer msg.review.cancel()
		m.Update(msg)
		if m.dialog == nil || m.dialog.kind != "delete" || m.dialog.cursor != 1 {
			t.Fatal("expected confirmation with Cancel selected")
		}
	}
	open()
	screen := ansi.Strip(m.View())
	for _, label := range []string{"Delete local folders · 1", "Submodules to delete: 2", "↳ deps/lib", "↳ client", "Permanently", first.LocalPath, "Skipped without a local copy: 1", "↑3 ahead", "2 tracked · 1 untracked", "Cancel"} {
		if !strings.Contains(screen, label) {
			t.Fatalf("missing %s in %s", label, screen)
		}
	}
	pressKey(m, tea.KeyEnter)
	if m.dialog != nil || m.request.kind != "" || len(m.selected) != 2 {
		t.Fatal("default Enter deleted files or lost marks")
	}
	m.settings.ui.Language = "ru"
	open()
	if view := ansi.Strip(m.View()); !strings.Contains(view, "Безвозвратно") || !strings.Contains(view, "Подмодулей к удалению: 2") {
		t.Fatal("warning not translated")
	}
	first.LocalPath += "-changed"
	typeKey(m, "y")
	if m.request.kind != "" {
		t.Fatal("submitted changed path")
	}
	first.LocalPath = plan.Path
	open()
	// Offline assignments may arrive in a different order on every refresh.
	m.snapshot.Rows[0], m.snapshot.Rows[1] = m.snapshot.Rows[1], m.snapshot.Rows[0]
	m.indexRows()
	pressKey(m, tea.KeyLeft)
	pressKey(m, tea.KeyEnter)
	if m.request.kind != "delete" || m.request.count != 1 || m.request.key != plan.Assignment.Key || m.dialog != nil {
		t.Fatal("wrong targets")
	}
	m.Update(submittedMsg{generation: m.request.generation, clearKeys: m.keys()})
	if len(m.selected) != 0 {
		t.Fatal("selection was not cleared")
	}
}

func TestDeleteRemoteOnly(t *testing.T) {
	m := demoCatalog(2)
	m.selected[m.snapshot.Rows[1].Key] = true
	m.selectionChanged()
	typeKey(m, "d")
	if m.busy || m.dialog != nil || m.toast == nil || m.toast.text != "No local checkouts selected" {
		t.Fatal("accepted remote-only selection")
	}
}

func TestDeletingLastScannedCheckoutRestoresServerRow(t *testing.T) {
	for _, tree := range []bool{false, true} {
		m := demoCatalog(1)
		project := m.snapshot.Rows[0].Project
		row := &m.snapshot.Rows[0]
		row.RemoteKey = project.Key
		row.Key = domain.Key{Instance: "local", ProjectID: -1}
		row.LocalPath = "/workspace/work/api"
		row.Assignment = &domain.Assignment{Key: row.Key, Workspace: "work", RelativePath: "api"}
		m.indexRows()
		m.snapshot.RowsVersion = 1
		m.switchView("local", "", tree, "")
		if m.projectCount != 1 {
			t.Fatal("expected a local checkout")
		}

		// Deletion changes the row key but does not refresh the source.
		after := m.snapshot
		after.RowsVersion++
		after.Rows = []domain.Row{{Project: project}}
		m.Update(snapshotMsg{state: after, refreshVersion: m.refreshVersion})
		if m.projectCount != 0 || m.tabCounts["projects"] != 1 || m.tabCounts["remote"] != 1 {
			t.Fatalf("tree=%t, unexpected counts: %v", tree, m.tabCounts)
		}
		m.selectTab("projects")
		m.firstProject()
		r := m.current().row
		if m.projectCount != 1 || r == nil || r.Key != project.Key || !r.Status("remote") {
			t.Fatalf("tree=%t, missing server row: %+v", tree, r)
		}
	}
}
