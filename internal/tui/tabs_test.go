package tui

import (
	"fmt"
	"strings"
	"testing"

	"gitmate/internal/app"
	"gitmate/internal/domain"
	"gitmate/internal/scheduler"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func scanningCatalog() *model {
	m := demoCatalog(100)
	m.width = 190
	m.workspace = "/demo/GIT"
	m.snapshot.LocalScan = app.ScanProgress{Startup: true, Completed: 30, Total: 60}
	m.snapshot.Metrics = map[scheduler.Pool]scheduler.Metrics{
		scheduler.API: {Active: 1, Pending: 1},
	}
	return m
}

func catalogHeader(m *model) string {
	return ansi.Strip(m.catalogPane(m.geometry())[0])
}

func TestScanBarsBelowWorkspaceOnly(t *testing.T) {
	m := scanningCatalog()
	header := catalogHeader(m)
	if strings.ContainsAny(header, "━╼╾") || strings.Contains(header, "30/60") || !strings.Contains(header, "Local 50   Remote 50") {
		t.Fatal(header)
	}
	status := func() string { return ansi.Strip(strings.Join(m.statusLines(72, 7), "\n")) }
	lines := status()
	_, below, found := strings.Cut(lines, "Workspace root: /demo/GIT")
	if !found || !strings.HasPrefix(strings.TrimSpace(below), "Local scan  ━━━━━━━━╾────────  30/60") || !strings.Contains(lines, "Discovery   ╼━━━╾") || strings.Contains(lines, "1/3") {
		t.Fatal(lines)
	}
	m.frame = 5
	if next := status(); !strings.Contains(next, "─────╼━━━╾") {
		t.Fatal(next)
	}
	delete(m.snapshot.Metrics, scheduler.API)
	if s := status(); strings.Contains(s, "Discovery") || !strings.Contains(s, "30/60") {
		t.Fatal(s)
	}
	m.snapshot.LocalScan = app.ScanProgress{}
	m.snapshot.Metrics[scheduler.Fetch] = scheduler.Metrics{Active: 1}
	if s := status(); strings.ContainsAny(s, "━╼╾") || strings.Contains(s, "30/60") || m.scanning() || catalogHeader(m) != header {
		t.Fatal(s)
	}
}

func TestBackgroundScanDoesNotChangeStatusPanel(t *testing.T) {
	m := scanningCatalog()
	m.snapshot.LocalScan.Startup = false
	status := func() string { return ansi.Strip(strings.Join(m.statusLines(72, 7), "\n")) }
	if s := status(); strings.Contains(s, "Local scan") || strings.Contains(s, "30/60") || !strings.Contains(s, "Discovery") {
		t.Fatal(s)
	}
	delete(m.snapshot.Metrics, scheduler.API)
	background := status()
	m.snapshot.LocalScan = app.ScanProgress{}
	if s := status(); s != background {
		t.Fatalf("background scan changed panel layout: %q vs %q", background, s)
	}
}

func TestFetchOnlyAppearsInProgressPanel(t *testing.T) {
	for _, discovery := range []bool{false, true} {
		m := scanningCatalog()
		m.snapshot.LocalScan.Startup = false
		if !discovery {
			delete(m.snapshot.Metrics, scheduler.API)
		}
		status := func() string { return strings.Join(m.statusLines(72, 7), "\n") }
		before := status()
		m.snapshot.Metrics[scheduler.Fetch] = scheduler.Metrics{Active: 1}
		m.snapshot.Operations = []domain.Operation{{Kind: "fetch", Status: domain.Running, Key: m.snapshot.Rows[0].Key}}
		m.snapshot.Rows[0].Repo.FetchStatus = "FETCHING"
		if after := status(); after != before {
			t.Fatalf("Fetch changed panel 2: %q vs %q", ansi.Strip(before), ansi.Strip(after))
		}
		progress := ansi.Strip(strings.Join(m.progressLines(72, 7), "\n"))
		if !strings.Contains(progress, "Fetch") || !strings.Contains(progress, "Running") {
			t.Fatalf("missing Fetch in panel 4: %s", progress)
		}
	}
}

func TestScanCounterTracksOnePass(t *testing.T) {
	m := scanningCatalog()
	for _, lang := range []string{"en", "ru"} {
		m.settings.ui.Language = lang
		for _, width := range []int{24, 32, 48, 64, 76, 108} {
			var end int
			for i, done := range []int{0, 7, 48, 591, 696} {
				m.snapshot.LocalScan = app.ScanProgress{Startup: true, Completed: done, Total: 697}
				lines := m.scanLines(width)
				line := ansi.Strip(lines[0])
				if !strings.Contains(line, fmt.Sprintf("%d/697", done)) || ansi.StringWidth(line) > width-2 {
					t.Fatalf("width=%d: %s", width, line)
				}
				prefix, _, _ := strings.Cut(line, "/697")
				if i > 0 && ansi.StringWidth(prefix) != end {
					t.Fatalf("counter shifted: %q", line)
				}
				end = ansi.StringWidth(prefix)
			}
		}
	}
	m.snapshot.LocalScan = app.ScanProgress{}
	for i := 0; i < 80; i++ {
		m.frame = i
		line := ansi.Strip(m.scanLines(45)[0])
		if strings.Contains(line, "/") || !strings.Contains(line, "╼━━━╾") || ansi.StringWidth(line) > 43 {
			t.Fatal(line)
		}
	}
}

func TestScanBarsFitSmallStatusPanel(t *testing.T) {
	m := scanningCatalog()
	m.snapshot.Operations = []domain.Operation{{Kind: "fetch", Status: domain.Running}}
	for _, lang := range []string{"en", "ru"} {
		m.settings.ui.Language = lang
		for _, width := range []int{24, 32, 42, 60, 74} {
			for budget := 1; budget <= 7; budget++ {
				lines := m.statusLines(width, budget)
				if len(lines) > budget {
					t.Fatal(lines)
				}
				for _, line := range lines {
					if ansi.StringWidth(line) > width-2 {
						t.Fatal(width, ansi.Strip(line))
					}
				}
				if budget >= 3 {
					block := ansi.Strip(strings.Join(lines, "\n"))
					if !strings.Contains(block, m.tr("Workspace root")) || !strings.Contains(block, m.tr("Local scan")) || !strings.Contains(block, m.tr("Discovery")) || strings.Contains(block, "Fetch") {
						t.Fatal(block)
					}
				}
			}
		}
	}
}

func TestCatalogHeaderMouse(t *testing.T) {
	m := scanningCatalog()
	click := func(label string, offset int) {
		t.Helper()
		line := catalogHeader(m)
		before, _, ok := strings.Cut(line, label)
		if !ok {
			t.Fatalf("missing %q in %s", label, line)
		}
		clickAt(m, ansi.StringWidth(before)+offset, 0, false)
	}
	m.focus = 2
	click("Local 50", 6)
	if m.view != "local" || m.focus != 1 || m.tree {
		t.Fatal(m.view, m.focus, m.tree)
	}
	click("Remote 50", 8)
	if m.view != "remote" {
		t.Fatal(m.view)
	}
	click("   ", 1)
	if m.view != "remote" {
		t.Fatal("divider switched tab")
	}
	click("Tree", 0)
	if !m.tree {
		t.Fatal("tree not activated")
	}
	click("List", 3)
	if m.tree {
		t.Fatal("list not activated")
	}
	m.settings.ui.Language = "ru"
	m.settings.ui.Tabs = []string{"projects", "remote", "hidden", "local", "issues", "outdated"}
	click("Скрытые", 6)
	if m.view != "hidden" {
		t.Fatal(m.view)
	}
	click("Удалённые", 2)
	if m.view != "remote" {
		t.Fatal(m.view)
	}
	m.width = 80
	click("Проекты", 2)
	if m.view != "projects" {
		t.Fatal(m.view)
	}
	click("Отстают", 1)
	if m.view != "outdated" {
		t.Fatal(m.view)
	}
	m.settings.ui.EnableMouse = false
	click("Проекты", 1)
	if m.view != "outdated" {
		t.Fatal("disabled mouse switched tabs")
	}
}

func TestScanHeaderFitsWithPreviewAndSelection(t *testing.T) {
	m := scanningCatalog()
	m.side.open = true
	m.selected[m.snapshot.Rows[0].Key] = true
	m.rebuild()
	for _, width := range []int{40, 64, 80, 98, 120, 155, 192, 300} {
		m.Update(tea.WindowSizeMsg{Width: width, Height: 30})
		line := catalogHeader(m)
		if ansi.StringWidth(line) != m.geometry().catalogWidth {
			t.Fatalf("width %d: %s", width, line)
		}
		if width >= 155 && (!strings.Contains(line, "Local") || !strings.Contains(line, "Remote")) {
			t.Fatal(line)
		}
	}
}
