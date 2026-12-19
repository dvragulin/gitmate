package tui

import (
	_ "embed"
	"encoding/base64"
	"os"
	"strconv"
	"strings"

	"gitmate/internal/app"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/iterm2"
	"github.com/muesli/termenv"
)

// Render the SVGs once for terminals that accept PNG. Only regeneration
// requires librsvg. Normal builds use the embedded images.
//go:generate rsvg-convert -w 56 -s logo/terminal.css -o logo/dark.png ../../.media/GitMate-terminal-dark.svg
//go:generate rsvg-convert -w 56 -s logo/terminal.css -o logo/light.png ../../.media/GitMate-terminal-light.svg

//go:embed logo/dark.png
var darkLogo []byte

//go:embed logo/light.png
var lightLogo []byte

const logoColumns = 3

type footerLogo struct {
	dark, light, clear string
}

func terminalLogo() footerLogo {
	term := os.Getenv("TERM")
	if term == "dumb" || strings.HasPrefix(term, "screen") || strings.HasPrefix(term, "tmux") ||
		os.Getenv("TMUX") != "" || os.Getenv("STY") != "" {
		return footerLogo{}
	}
	// Detect the terminal hosting GitMate, independently of the launcher
	// configured for opening repositories.
	switch os.Getenv("TERM_PROGRAM") {
	case "WezTerm":
		encode := func(png []byte) string {
			return ansi.ITerm2(iterm2.File{Width: iterm2.Cells(logoColumns), Height: "1",
				Inline: true, DoNotMoveCursor: true, Content: []byte(base64.StdEncoding.EncodeToString(png))})
		}
		return footerLogo{dark: encode(darkLogo), light: encode(lightLogo)}
	case "iTerm.app", "kitty", "ghostty":
		// These terminals support Kitty graphics on the alternate screen.
	default:
		if term != "xterm-kitty" && term != "xterm-ghostty" && os.Getenv("LC_TERMINAL") != "iTerm2" {
			return footerLogo{}
		}
	}
	// Reuse a single placement across redraws. C=1 prevents scrolling the
	// bottom row and q=2 keeps graphics replies out of keyboard input.
	const id = "i=18253"
	encode := func(png []byte) string {
		data := base64.StdEncoding.EncodeToString(png)
		return ansi.KittyGraphics([]byte(data), "a=T", "f=100", id, "p=1", "c="+strconv.Itoa(logoColumns), "r=1", "C=1", "q=2")
	}
	return footerLogo{
		dark: encode(darkLogo), light: encode(lightLogo),
		clear: ansi.KittyGraphics(nil, "a=d", "d=I", id, "q=2"),
	}
}

func (l footerLogo) image(bg lipgloss.TerminalColor) string {
	if c, ok := bg.(lipgloss.Color); ok {
		// Use the configured color even if terminal color output is quantized.
		_, _, lightness := termenv.ConvertToRGB(termenv.TrueColor.Color(string(c))).Hsl()
		if lightness >= 0.5 {
			return l.light
		}
		return l.dark
	}
	if lipgloss.HasDarkBackground() {
		return l.dark
	}
	return l.light
}

// The logo occupies the three cells before the right margin. Mouse
// coordinates are zero-based, while the terminal cursor is one-based.
func (m model) overLogo(msg tea.MouseMsg) bool {
	if !m.settings.ui.EnableMouse || m.logo.dark == "" || m.width < 24 || m.height < 9 ||
		msg.Y != m.height-1 || msg.X < m.width-logoColumns-1 || msg.X >= m.width-1 ||
		m.columnDrag != nil || m.drag != (panelDrag{}) {
		return false
	}
	_, _, visible := m.shortcutLayout(m.footerActions())
	return visible
}

func (m model) logoLink() string {
	p := m.settings.palette
	style := p.menu
	if m.logoHovered {
		style = style.Background(p.catalogCursor.GetBackground()).Foreground(p.highlight.GetForeground()).
			Underline(true).UnderlineSpaces(true)
	}
	// Link only the cells beneath the transparent image. Leave the version
	// and right margin outside the terminal hyperlink.
	link := ansi.SetHyperlink(app.GitMateURL) + style.Render(strings.Repeat(" ", logoColumns)) + ansi.ResetHyperlink()
	return link + p.menu.Render(" ") + ansi.CursorHorizontalAbsolute(m.width-logoColumns) + m.logo.image(style.GetBackground())
}
