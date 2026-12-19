package tui

import (
	"fmt"
	"strings"

	"gitmate/internal/config"
	"gitmate/internal/domain"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var projectColumns = []column{
	{"PROJECT", "PROJECT", 0, 42}, {"INSTANCE", "SOURCE", 1, 10}, {"WORKSPACE", "WORKSPACE", 2, 13},
	{"STATUS", "State", 3, 16}, {"BRANCH", "BRANCH", 4, 15}, {"GIT", "GIT", 5, 11},
	{"FETCH", "LAST FETCH", 6, 12}, {"ACTIVITY", "ACTIVITY", 7, 12}, {"VISIBILITY", "VISIBILITY", 8, 10}, {"PATH", "LOCAL PATH", 9, 25},
}

func (m model) columnLabel(label string) string {
	if name := m.tr(label); name != label || label == "URL" {
		return name
	}
	return titleCase(label)
}

func titleCase(s string) string {
	if s == "" || s[0] < 'A' || s[0] > 'Z' {
		return s
	}
	return s[:1] + strings.ToLower(s[1:])
}

func projectState(row domain.Row) string {
	var states []string
	for _, f := range row.Flags() {
		switch f {
		case "ERROR", "CLONING", "DELETING", "QUEUED", "FETCHING", "PULLING":
			states = append([]string{titleCase(f)}, states...)
		case "OFFLINE", "LOCAL ONLY", "UNLINKED", "REMOTE", "ARCHIVED", "UNAVAILABLE", "MISSING", "CHECKING", "NO UPSTREAM", "DETACHED":
			states = append(states, titleCase(f))
		}
	}
	if len(states) == 0 {
		git := row.Repo.Git
		switch {
		case git.Dirty:
			return "Dirty"
		case git.Ahead > 0 && git.Behind > 0:
			return "Diverged"
		case git.Ahead > 0:
			return "Ahead"
		case git.Behind > 0:
			return "Behind"
		case git.Upstream != "":
			return "Synced"
		}
		return "Local"
	}
	return strings.Join(states, " · ")
}

func gitIndicators(r domain.Row) string {
	if r.Operation != nil && activeJob(*r.Operation) {
		return "⠋"
	}
	if r.Repo.StatusError != "" || r.Repo.FetchError != "" || r.Operation != nil && jobFailed(*r.Operation) {
		return "!"
	}
	if !r.Repo.Present {
		return "—"
	}
	g := r.Repo.Git
	var parts []string
	if g.Ahead > 0 {
		parts = append(parts, fmt.Sprintf("↑%d", g.Ahead))
	}
	if g.Behind > 0 {
		parts = append(parts, fmt.Sprintf("↓%d", g.Behind))
	}
	if g.Changed > 0 {
		parts = append(parts, fmt.Sprintf("●%d", g.Changed))
	}
	if g.Untracked > 0 {
		parts = append(parts, fmt.Sprintf("?%d", g.Untracked))
	}
	if g.Dirty && g.Untracked == 0 && g.Changed == 0 {
		parts = append(parts, "*")
	}
	if len(parts) == 0 && g.Upstream != "" && !g.Detached {
		return "✓"
	}
	return strings.Join(parts, " ")
}

func (p palette) gitCell(s string) string {
	parts := strings.Split(s, " ")
	for i, part := range parts {
		style := p.body
		if strings.HasPrefix(part, "↑") || part == "✓" {
			style = p.highlight
		}
		if strings.HasPrefix(part, "↓") {
			style = p.behind
		}
		if part == "!" {
			style = p.failure
		}
		if strings.HasPrefix(part, "?") {
			style = p.body.Foreground(lipgloss.Color("#b79be7"))
		}
		if strings.ContainsAny(part, spinnerFrames) {
			style = p.running
		}
		if (strings.HasPrefix(part, "↓") || strings.HasPrefix(part, "↑")) && strings.Contains(s, "↑") && strings.Contains(s, "↓") {
			style = p.dirty
		}
		if part == "*" || strings.HasPrefix(part, "●") {
			style = p.dirty
		}
		parts[i] = style.Render(part)
	}
	return strings.Join(parts, p.body.Render(" "))
}

func (m model) guides(indent string, last bool) (string, string) {
	if !m.settings.ui.TreeGuides {
		return indent, indent + "  "
	}
	if last {
		return indent + "└─", indent + "  "
	}
	return indent + "├─", indent + "│ "
}

func (m model) icon(e entry) string {
	if m.settings.ui.Icons == "off" || m.settings.ui.Icons == "" {
		return ""
	}
	nerd := m.settings.ui.Icons == "nerd"
	if e.tree {
		if !nerd {
			return ""
		}
		if m.isCollapsed(e.id) {
			return " "
		}
		return " "
	}
	if e.row == nil {
		return ""
	}
	if e.row.Archived {
		if nerd {
			return " "
		}
		return "◇ "
	}
	if e.row.Visibility == "private" {
		if nerd {
			return " "
		}
		return "◆ "
	}
	if nerd {
		return "󰊢 "
	}
	return "· "
}

func (m model) projectLabel(e entry, word string, width int) (label string, skipped int) {
	prefix := m.icon(e)
	if e.tree && prefix != "" {
		_, word, _ = strings.Cut(word, " ")
	}
	word = clean(word)
	full := e.guide + prefix + word
	if ansi.StringWidth(full) <= width {
		return full, 0
	}
	if m.horizontal > 0 {
		start := min(m.horizontal, max(0, ansi.StringWidth(full)-width+1))
		return "‹" + ansi.Cut(full, start, start+max(0, width-1)), start
	}
	if !m.tree {
		return prefix + compactProjectPath(word, width-ansi.StringWidth(prefix)), 0
	}
	if n := width - ansi.StringWidth(prefix) - min(12, ansi.StringWidth(word)); n > 1 && n < ansi.StringWidth(e.guide) {
		skipped = ansi.StringWidth(e.guide) - n + 1
		return "…" + ansi.Cut(e.guide, skipped, ansi.StringWidth(e.guide)) + prefix + word, skipped
	}
	return full, 0
}

func (m model) sourceIcon(e entry) string {
	if e.row == nil || m.settings.ui.Icons != "nerd" {
		return ""
	}
	if e.row.Provider == config.GitHubProvider {
		return " "
	}
	return " "
}
