package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"gitmate/internal/app"
	"gitmate/internal/domain"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestManualFetchAndPullFeedback(t *testing.T) {
	m := demoCatalog(1)
	m.Update(tea.WindowSizeMsg{Width: 142, Height: 30})
	row := m.snapshot.Rows[0]
	row.Repo.Git = domain.GitStatus{Branch: "main", Upstream: "origin/main", Behind: 34}
	m.Update(snapshotMsg{state: app.Snapshot{Rows: []domain.Row{row}}})
	check := func(parts ...string) {
		t.Helper()
		screen := ansi.Strip(m.View())
		for _, text := range parts {
			if !strings.Contains(screen, text) {
				t.Fatalf("missing %q in\n%s", text, screen)
			}
		}
	}
	pressKey(m, tea.KeySpace)
	typeKey(m, "F")
	check("[4] Progress", "Submitting", "Fetch")
	m.Update(submittedMsg{generation: m.request.generation, clearKeys: m.keys()})
	// Ignore a snapshot that started before the job was submitted.
	m.Update(snapshotMsg{state: app.Snapshot{}})
	check("Submitting", "Fetch")
	fetch := domain.Operation{ID: 1, Kind: "fetch", Key: row.Key, Status: domain.Success, Finished: time.Now()}
	other := domain.Operation{ID: 2, Kind: "discovery", Key: domain.Key{Instance: "demo"}, Status: domain.Running}
	update := func(op domain.Operation) {
		row.Operation = &op
		m.Update(snapshotMsg{refreshVersion: m.refreshVersion, state: app.Snapshot{Rows: []domain.Row{row}, Operations: []domain.Operation{other, op}}})
	}
	update(fetch)
	check("↓34 behind", "Space then p to pull")
	m.dismissToast()
	check("Fetch", "Success", "Discovery")
	if len(m.selected) != 0 {
		t.Fatal("fetch kept old marks")
	}
	pressKey(m, tea.KeySpace)
	typeKey(m, "p")
	check("Pull · 1", "git pull --ff-only", "main → origin/main", "Cancel", "[1] Projects")
	pressKey(m, tea.KeyRight)
	pressKey(m, tea.KeyEnter)
	if m.dialog != nil || m.request.kind != "fetch" {
		t.Fatal("cancel submitted a pull")
	}
	typeKey(m, "p")
	pressKey(m, tea.KeyEnter)
	check("Submitting", "Pull")
	m.Update(submittedMsg{generation: m.request.generation, clearKeys: m.keys()})
	pull := domain.Operation{ID: 3, Kind: "pull", Key: row.Key, Status: domain.Running, Progress: "Receiving objects: 60%"}
	update(pull)
	check("Pulling", "Pull", "60%")
	pull.Status, pull.Error = domain.Failed, "branches have diverged"
	update(pull)
	check("branches have diverged")
	m.dismissToast()
	check("Pull", "Failed")
	typeKey(m, "4")
	pressKey(m, tea.KeyEnter)
	if m.dialog == nil || m.dialog.operation != 3 {
		t.Fatal("progress lost selected operation")
	}
}

func TestAllCommandsAndKeyboardHelp(t *testing.T) {
	m := demoCatalog(2)
	m.settings.aliases = map[string]string{"mine": "local"}
	m.settings.hotkeys = map[string]hotkey{"ctrl+r": {Shortcut: "Ctrl+R", Description: "My queue", Command: "queue"}}
	for _, width := range []int{80, 100, 150} {
		m.Update(tea.WindowSizeMsg{Width: width, Height: 24})
		typeKey(m, ":")
		display := ansi.Strip(m.View())
		for _, row := range m.commandEntries("") {
			if !row.section && !strings.Contains(display, row.cells[0]) {
				t.Fatalf("%dx24 missing %s\n%s", width, row.cells[0], display)
			}
		}
		pressKey(m, tea.KeyEsc)
	}
	pressKey(m, tea.KeyCtrlK)
	for _, cmd := range []string{"projects", "workspaces", "gitlab", "workspace", "logs", "mine", "quit"} {
		typeKey(m, ":"+cmd)
		if !strings.Contains(ansi.Strip(m.View()), "› :"+cmd) {
			t.Fatalf("action palette is missing %q", cmd)
		}
		pressKey(m, tea.KeyCtrlU)
	}
	pressKey(m, tea.KeyEsc)
	typeKey(m, "?")
	if screen := ansi.Strip(m.View()); !strings.Contains(screen, "Fetch origin") || strings.Contains(screen, "› :projects") {
		t.Fatal("expected shortcut reference")
	}
	typeKey(m, "My queue")
	if !strings.Contains(ansi.Strip(m.View()), "Ctrl+R") {
		t.Fatal("custom shortcut missing")
	}
	pressKey(m, tea.KeyEsc)
	m.Update(tea.WindowSizeMsg{Width: 46, Height: 12})
	typeKey(m, ":")
	for i := 0; i < 20; i++ {
		pressKey(m, tea.KeyPgDown)
	}
	if !strings.Contains(ansi.Strip(m.View()), "› :mine") {
		t.Fatal("last suggestion unreachable")
	}
	pressKey(m, tea.KeyEnter)
	if m.view != "local" {
		t.Fatal("alias not executed")
	}
}

func TestTreeTabsAndMouseHover(t *testing.T) {
	m := demoCatalog(16)
	pressKey(m, tea.KeyTab)
	m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelUp, Action: tea.MouseActionPress, X: 2, Y: 2})
	if !m.mouseCursor || !m.current().tree {
		t.Fatal("wheel did not reach group")
	}
	typeKey(m, "]")
	if m.mouseCursor || m.view != "local" || !m.tree {
		t.Fatal("bracket did not switch tab in tree mode")
	}
	pressKey(m, tea.KeyRight)
	if m.view != "local" || m.cursor != 1 {
		t.Fatal("tree navigation changed tab")
	}
}

func TestPullOverlayResizesAndScrolls(t *testing.T) {
	for _, size := range [][2]int{{24, 9}, {64, 20}, {96, 20}, {148, 38}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			m := demoCatalog(31)
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			pressKey(m, tea.KeyCtrlA)
			typeKey(m, "p")
			pressKey(m, tea.KeyShiftTab) // Conflicts lists all blocked targets.
			pressKey(m, tea.KeyPgDown)
			if m.dialog == nil || m.dialog.offset == 0 {
				t.Fatal("pull review should scroll")
			}
			screen := strings.Split(m.View(), "\n")
			if len(screen) != size[1] {
				t.Fatal("wrong height")
			}
			for _, line := range screen {
				if ansi.StringWidth(line) != size[0] {
					t.Fatalf("wrong width %q", line)
				}
			}
			pressKey(m, tea.KeyEsc)
			if m.dialog != nil || m.request.kind != "" {
				t.Fatal("Esc should only cancel")
			}
		})
	}
}

func TestProgressPinsActiveAboveRecentManualResult(t *testing.T) {
	m := demoCatalog(2)
	k := m.snapshot.Rows[0].Key
	m.request = gitRequest{kind: "pull", key: k, at: time.Now()}
	m.snapshot.Operations = []domain.Operation{
		{ID: 6, Kind: "pull", Key: k, Status: domain.Success, Finished: time.Now()},
		{ID: 5, Kind: "clone", Status: domain.Pending},
		{ID: 4, Kind: "discovery", Status: domain.Running},
		{ID: 3, Kind: "fetch", Status: domain.Running},
		{ID: 2, Kind: "delete", Status: domain.Running},
		{ID: 1, Kind: "assign", Status: domain.Failed},
	}
	m.focus, m.progressID = 4, 1
	rows, index := m.progressRows()
	if len(rows) != 6 || index != 5 {
		t.Fatalf("wrong cursor or row count: %v %v", rows, index)
	}
	for i, id := range []int64{4, 3, 2, 5, 6, 1} {
		if rows[i].ID != id {
			t.Fatal(rows)
		}
	}
	check := func(budget int, names ...string) {
		t.Helper()
		lines := m.progressLines(64, budget)
		if len(lines) != budget {
			t.Fatal(lines)
		}
		for i, name := range names {
			if !strings.Contains(ansi.Strip(lines[i]), name) {
				t.Fatalf("missing %s: %v", name, lines)
			}
		}
	}
	check(6, "State", "Discovery", "Fetch", "Delete", "Clone", "Assignment")
	check(4, "State", "Discovery", "Fetch", "Assignment")
	m.focus = 1
	m.request.pending = "Submitting"
	check(4, "State", "Discovery", "Fetch", "Delete")
	check(6, "State", "Discovery", "Fetch", "Delete", "Clone", "Submitting")
	m.request.pending = ""
	m.progressTab = activeJobs
	check(5, "State", "Discovery", "Fetch", "Delete", "Clone")
	m.progressTab = failedJobs
	check(2, "State", "Assignment")
}
