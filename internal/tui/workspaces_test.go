package tui

import (
	"strings"
	"testing"
	"time"

	"gitmate/internal/config"
	"gitmate/internal/domain"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestWorkspaceColumnsAndMovePreview(t *testing.T) {
	m := assignmentCatalog(1)
	m.Update(tea.WindowSizeMsg{Width: 152, Height: 30})
	if indexColumn(m.columns(), "WORKSPACE") >= 0 {
		t.Fatal("single workspace took a column")
	}
	m.snapshot.Workspaces = append(m.snapshot.Workspaces, config.Workspace{Name: "target", Path: "/example/elsewhere/code"})
	if indexColumn(m.columns(), "WORKSPACE") < 0 {
		t.Fatal("missing workspace column")
	}
	r := &m.snapshot.Rows[0]
	r.Assignment = &domain.Assignment{Key: r.Key, Workspace: "home", RelativePath: "deploy"}
	r.LocalPath = "/work/home/deploy"
	typeKey(m, "m")
	pressKey(m, tea.KeyDown)
	pressKey(m, tea.KeyEnter)
	if !m.dialog.keepPath() {
		t.Fatal("moving a checkout changed its relative path")
	}
	if dst, err := m.destination(r); err != nil || dst != "/example/elsewhere/code/deploy" {
		t.Fatal(dst, err)
	}
	pressKey(m, tea.KeyDown)
	if dst, err := m.destination(r); err != nil || dst != "/example/elsewhere/code/"+r.NamespacePath {
		t.Fatal(dst, err)
	}
	pressKey(m, tea.KeyEsc)
	m.command("workspaces")
	if len(m.entries) != 2 || !strings.Contains(ansi.Strip(m.View()), "/example/elsewhere/code") {
		t.Fatal("workspace list lost a path")
	}
	m.command("workspace home")
	if m.view != "workspace" || m.space != "home" {
		t.Fatal(m.view, m.space)
	}
}

func TestSlowDeleteProgressSurvivesRemovedRows(t *testing.T) {
	m := demoCatalog(1)
	now := time.Now()
	m.busy = true
	m.busySince = now
	m.checkDelete = &deleteReview{total: 367}
	m.checkDelete.completed.Store(126)
	if bar := m.waitingBar(now.Add(5*time.Second-time.Millisecond), 65); bar != "" {
		t.Fatal(bar)
	}
	bar := ansi.Strip(m.waitingBar(now.Add(5*time.Second), 65))
	if !strings.Contains(bar, "Checking folders before deletion") || !strings.Contains(bar, "126/367") || !strings.Contains(bar, m.spinner()) {
		t.Fatal(bar)
	}
	m.busy, m.checkDelete = false, nil
	m.snapshot.Rows = nil
	m.snapshot.ProjectOps = map[domain.Key]domain.Operation{}
	keys := make([]domain.Key, 367)
	for i := range keys {
		keys[i] = domain.Key{Instance: "local", ProjectID: -int64(i + 1)}
	}
	m.submitOperation("delete", keys, func() error { return nil })
	m.request.at = now
	m.request.submitted = true
	for i, k := range keys {
		op := domain.Operation{ID: int64(i + 1), Kind: "delete", Key: k, Status: domain.Success}
		if i == 3 {
			op.Kind = "forget"
		}
		if i == 366 {
			op.Status = domain.Running
		}
		m.snapshot.ProjectOps[k] = op
	}
	m.updateBatchProgress()
	if bar := ansi.Strip(m.waitingBar(now.Add(6*time.Second), 58)); !strings.Contains(bar, "366/367") || !strings.Contains(bar, "Deleting folders") {
		t.Fatal(bar)
	}
	last := m.snapshot.ProjectOps[keys[366]]
	last.Status = domain.Success
	m.snapshot.ProjectOps[last.Key] = last
	m.updateBatchProgress()
	if bar := m.waitingBar(now.Add(7*time.Second), 58); bar != "" || m.request.done != 367 {
		t.Fatal(bar, m.request.done)
	}
}

func TestEditWorkspacePathRequiresConfirmation(t *testing.T) {
	m := assignmentCatalog(1)
	m.command("workspaces")
	typeKey(m, "e")
	if m.mode != "edit-workspace" {
		t.Fatal(m.mode)
	}
	pressKey(m, tea.KeyEnter)
	if m.mode != "workspace-path" || m.input.Value() != "/work/home" {
		t.Fatal(m.mode, m.input.Value())
	}
	m.input.SetValue("/example/alternate")
	pressKey(m, tea.KeyEnter)
	if m.dialog == nil || m.dialog.kind != "confirm" || !strings.Contains(strings.Join(m.dialog.lines, " "), "Files will stay in place") {
		t.Fatal("missing confirmation")
	}
	pressKey(m, tea.KeyEsc)
	if m.dialog != nil || m.workspacePath("home") != "/work/home" {
		t.Fatal("cancel changed workspace")
	}
}
