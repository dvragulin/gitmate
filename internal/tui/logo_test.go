package tui

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"io"
	"strings"
	"testing"

	"gitmate/internal/app"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func logoTerminal(t *testing.T, program string) {
	t.Helper()
	for _, name := range []string{"TMUX", "STY", "LC_TERMINAL"} {
		t.Setenv(name, "")
	}
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", program)
}

func TestFooterLogoFollowsTheme(t *testing.T) {
	if bytes.Equal(lightLogo, darkLogo) {
		t.Fatal("expected different logo variants")
	}
	for _, data := range [][]byte{lightLogo, darkLogo} {
		if _, err := png.Decode(bytes.NewReader(data)); err != nil {
			t.Fatal(err)
		}
		if base64.StdEncoding.EncodedLen(len(data)) > 4096 {
			t.Fatal("logo exceeds a single Kitty graphics payload")
		}
	}
	for _, program := range []string{"iTerm.app", "kitty", "ghostty", "WezTerm"} {
		t.Run(program, func(t *testing.T) {
			logoTerminal(t, program)
			m := demoCatalog(1)
			m.width, m.version = 100, "v1.2.3"
			for _, tc := range []struct {
				bg  lipgloss.Color
				png []byte
			}{{"#2f2f2f", darkLogo}, {"#ffffff", lightLogo}} {
				m.settings.palette.menu = m.settings.palette.menu.Background(tc.bg)
				line := m.footer()[footerHeight-1]
				data := base64.StdEncoding.EncodeToString(tc.png)
				if !strings.Contains(line, data) || !strings.Contains(line, ansi.CursorHorizontalAbsolute(97)) {
					t.Fatal("missing or misplaced logo", tc.bg)
				}
				if program == "WezTerm" {
					if !strings.Contains(line, "width=3;height=1;inline=1;doNotMoveCursor=1") {
						t.Fatal("invalid inline image")
					}
				} else if !strings.Contains(line, "c=3,r=1,C=1,q=2") {
					t.Fatal("invalid Kitty placement")
				}
				text := ansi.Strip(line)
				if ansi.StringWidth(line) != m.width || !strings.HasSuffix(text, "v1.2.3     ") ||
					!strings.Contains(text, "? help") || ansi.Truncate(line, m.width, "") != line {
					t.Fatalf("invalid footer: %.110q", text)
				}
			}
		})
	}
}

func TestFooterLogoFallback(t *testing.T) {
	logoTerminal(t, "iTerm.app")
	m := demoCatalog(1)
	m.width, m.version = 24, "7addfad-dirty"
	line := m.renderShortcuts(nil)
	if !strings.Contains(line, "a=d") || strings.Contains(line, "a=T") || !strings.Contains(ansi.Strip(line), m.version) ||
		!strings.Contains(ansi.Strip(line), "? help") || ansi.StringWidth(line) != m.width {
		t.Fatalf("narrow footer: %.100q", line)
	}
	for _, env := range []struct{ key, value string }{
		{"TERM_PROGRAM", "Apple_Terminal"}, {"TERM", "dumb"}, {"TERM", "screen-256color"}, {"TMUX", "session"},
	} {
		logoTerminal(t, "iTerm.app")
		t.Setenv(env.key, env.value)
		if terminalLogo() != (footerLogo{}) {
			t.Errorf("unexpected graphics for %s=%s", env.key, env.value)
		}
	}
}

func TestFooterLogoLinkAndHover(t *testing.T) {
	logoTerminal(t, "iTerm.app")
	m := demoCatalog(2)
	m.width, m.height = 120, 30
	m.core = &app.App{} // Inspect the launch command without running a browser.
	p := &m.settings.palette
	r := lipgloss.NewRenderer(io.Discard)
	r.SetColorProfile(termenv.TrueColor)
	r.SetHasDarkBackground(true)
	p.menu = p.menu.Renderer(r).Background(lipgloss.Color("#202020"))
	p.catalogCursor = p.catalogCursor.Background(lipgloss.Color("#123456"))
	m.selected[m.current().row.Key] = true
	cursor := m.cursor
	line := func() string { return m.footer()[footerHeight-1] }
	plain := line()
	before, rest, ok := strings.Cut(plain, ansi.SetHyperlink("https://github.com/dvragulin/gitmate"))
	linked, after, end := strings.Cut(rest, ansi.ResetHyperlink())
	if !ok || !end || !strings.HasSuffix(ansi.Strip(before), m.version+" ") ||
		ansi.StringWidth(linked) != logoColumns || ansi.StringWidth(after) != 1 {
		t.Fatal("only the three logo cells should be linked")
	}

	move := tea.MouseMsg{Action: tea.MouseActionMotion, X: 116, Y: 29}
	for _, x := range []int{116, 117, 118} {
		move.X = x
		m.update(move)
		hover := line()
		if !m.logoHovered || !strings.Contains(hover, "48;2;18;52;86") || ansi.Strip(hover) != ansi.Strip(plain) {
			t.Fatalf("hover missing or changed layout at x=%d", x)
		}
	}
	click := tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 117, Y: 29}
	if _, cmd := m.update(click); cmd == nil {
		t.Fatal("logo click did not schedule browser launch")
	}
	click.Action = tea.MouseActionRelease
	if _, cmd := m.update(click); cmd != nil {
		t.Fatal("release launched the browser again")
	}
	click.Action = tea.MouseActionPress
	for _, x := range []int{115, 119} {
		click.X = x
		if _, cmd := m.update(click); cmd != nil || m.logoHovered || line() != plain {
			t.Fatal("link or hover outside logo")
		}
	}
	if m.cursor != cursor || !m.selected[m.current().row.Key] {
		t.Fatal("logo interaction changed project selection")
	}
	m.settings.ui.EnableMouse = false
	click.X = 117
	if _, cmd := m.update(click); cmd != nil || m.logoHovered {
		t.Fatal("disabled mouse handled a click")
	}
	m.settings.ui.EnableMouse = true
	m.version = "7addfad-dirty"
	m.update(tea.WindowSizeMsg{Width: 24, Height: 30})
	click.X = 21
	if _, cmd := m.update(click); cmd != nil || m.logoHovered || strings.Contains(line(), app.GitMateURL) {
		t.Fatal("hidden logo remained clickable")
	}
}
