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
	"github.com/charmbracelet/lipgloss"
)

func TestLoadK9sSkinAndOverrides(t *testing.T) {
	k9s, gitmate := t.TempDir(), t.TempDir()
	t.Setenv("K9S_CONFIG_DIR", k9s)
	t.Setenv("K9S_SKIN", "")
	write := func(root, name, content string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(k9s, "config.yaml", "k9s:\n  ui:\n    skin: example\n")
	write(k9s, "skins/example.yaml", `color: &focus "#7a7ab8"
k9s:
  body:
    bgColor: "#2b2b2b"
  prompt:
    border:
      default: "#123456"
      command: "#abcdef"
  frame:
    title:
      highlightColor: green
  views:
    table:
      cursorBgColor: *focus
      cursorFgColor: black
`)
	write(gitmate, "aliases.yaml", "aliases:\n  work: workspace\n")
	write(gitmate, "views.yaml", "views:\n  projects:\n    columns: [STATUS, PROJECT]\n")
	write(gitmate, "hotkeys.yaml", "hotKeys:\n  queue:\n    shortCut: Shift-1\n    command: queue\n")
	cfg := config.Defaults().UI
	settings := LoadSettings(gitmate, cfg)
	if settings.theme != "example" || settings.warning != "" ||
		settings.palette.cursor.GetBackground() != lipgloss.Color("#7a7ab8") ||
		settings.palette.body.GetBackground() != lipgloss.Color("#2b2b2b") ||
		settings.palette.promptBorder.GetForeground() != lipgloss.Color("#123456") ||
		settings.palette.promptCommandBorder.GetForeground() != lipgloss.Color("#abcdef") {
		t.Fatalf("invalid K9s skin import: %q, %q", settings.theme, settings.warning)
	}
	m := NewWithSettings(nil, app.Snapshot{}, settings).(*model)
	m.ensureSortColumn()
	if cols := m.columns(); len(cols) != 2 || cols[0].key != "STATUS" || cols[1].key != "PROJECT" {
		t.Fatalf("custom columns were ignored: %+v", cols)
	}
	m.command("work")
	if m.view != "workspace" || !m.tree {
		t.Fatal("alias did not open the workspace tree")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}})
	if m.view != "queue" {
		t.Fatal("custom Shift-1 did not open queue")
	}
	write(gitmate, "skins/example.yaml", "k9s:\n  body:\n    bgColor: '#010203'\n")
	if p := LoadSettings(gitmate, cfg).palette.body.GetBackground(); p != lipgloss.Color("#010203") {
		t.Fatalf("local override ignored: %v", p)
	}
}

func TestDashboardSkinSeparatesLabelsValuesAndStates(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "skins"), 0700); err != nil {
		t.Fatal(err)
	}
	const skin = `k9s:
  body:
    fgColor: "#cbe3e7"
    bgColor: "#2b2b2b"
  frame:
    menu:
      fgColor: "#cbe5e7"
    title:
      highlightColor: "#7ab87a"
  dialog:
    labelFgColor: "#ffb86c"
`
	if err := os.WriteFile(filepath.Join(dir, "skins", "contrast.yaml"), []byte(skin), 0600); err != nil {
		t.Fatal(err)
	}
	m := demoCatalog(1)
	cfg := config.Defaults().UI
	cfg.Skin = "contrast"
	m.settings = LoadSettings(dir, cfg)
	p := &m.settings.palette
	if p.dashboardLabel.GetForeground() != lipgloss.Color("#ffb86c") || p.body.GetForeground() != lipgloss.Color("#cbe3e7") || p.menu.GetForeground() != lipgloss.Color("#cbe5e7") {
		t.Fatal("dashboard labels must use the skin's label color without changing menus")
	}
	// Transform text to inspect style boundaries even when the terminal has no color.
	mark := func(style lipgloss.Style, tag string) lipgloss.Style {
		return style.Transform(func(s string) string { return "[" + tag + "=" + strings.TrimSpace(s) + "]" })
	}
	p.body = mark(p.body, "text")
	p.highlight = mark(p.highlight, "ok")
	p.dashboardLabel = mark(p.dashboardLabel, "label")
	p.failure = mark(p.failure, "error")
	m.snapshot.Instances = []domain.InstanceState{{Name: "alpha", Status: "ONLINE"}}
	m.snapshot.Operations = []domain.Operation{{ID: 1, Kind: "pull", Status: domain.Failed, Key: m.snapshot.Rows[0].Key}}
	status := strings.Join(m.statusLines(72, 7), "\n")
	for _, token := range []string{"[label=GitLab:]", "[text=alpha]", "[ok=online]", "[text=—]"} {
		if !strings.Contains(status, token) {
			t.Fatalf("missing %s: %s", token, status)
		}
	}
	project := m.dashboardBody([]string{"State: Dirty   Category: work"}, 60)[0]
	for _, token := range []string{"[label=State:]", "[label=Category:]", "[text=work]"} {
		if !strings.Contains(project, token) {
			t.Fatal(project)
		}
	}
	progress := m.progressLines(88, 5)[1]
	for _, token := range []string{"[error=Failed]", "[text=Pull]", "[text=dev/team/platform/api-001]"} {
		if !strings.Contains(progress, token) {
			t.Fatal(progress)
		}
	}
}
