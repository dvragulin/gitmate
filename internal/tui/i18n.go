package tui

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// English labels are also the fallback keys. Never translate rendered terminal
// output or values supplied by the user, a git repository or an API.
//
//go:embed ru.json
var russianJSON []byte

var russian = func() map[string]string {
	var labels map[string]string
	if err := json.Unmarshal(russianJSON, &labels); err != nil {
		panic(err)
	}
	return labels
}()

func (m *model) tr(label string) string {
	if m.settings.ui.Language == "ru" {
		if ru, ok := russian[label]; ok {
			return ru
		}
	}
	return label
}

func (m *model) trf(pattern string, values ...any) string {
	return fmt.Sprintf(m.tr(pattern), values...)
}

func (m *model) stateLabel(state string) string {
	if m.settings.ui.Language != "ru" {
		return state
	}
	parts := strings.Split(state, " · ")
	for i, part := range parts {
		switch part {
		case "Remote", "Local", "Dirty":
			parts[i] = m.tr("status." + strings.ToLower(part))
		default:
			parts[i] = m.tr(part)
		}
	}
	return strings.Join(parts, " · ")
}

func (m *model) progressText(text string) string {
	return m.progressTextWidth(text, 0)
}

func (m *model) progressTextWidth(text string, width int) string {
	if m.settings.ui.Language != "ru" && width == 0 {
		return text
	}
	var n, count int
	var what string
	if _, err := fmt.Sscanf(text, "Page %d · %s · %d loaded", &n, &what, &count); err == nil {
		full := m.trf("Page %d · %s · %d loaded", n, m.tr(what), count)
		if width == 0 || ansi.StringWidth(full) <= width {
			return full
		}
		page := m.trf("Page %d", n)
		if ansi.StringWidth(page) > width {
			return fmt.Sprintf("#%d", n)
		}
		if compact := fmt.Sprintf("%s · %d", page, count); ansi.StringWidth(compact) <= width {
			return compact
		}
		return page
	}
	if _, err := fmt.Sscanf(text, "Saving %d projects and %d groups", &n, &count); err == nil {
		return m.trf("Saving %d projects and %d groups", n, count)
	}
	return m.tr(text)
}
