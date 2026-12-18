package tui

import (
	"slices"
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"gitmate/internal/domain"
)

type searchState struct {
	nav       navigation
	query     string
	filter    []expression
	collapsed map[string]bool
}

func (m *model) preview() error {
	query := strings.TrimSpace(m.input.Value())
	filter, err := m.parseFilter(query)
	if err != nil {
		m.notice = err.Error()
		return err
	}
	m.notice = ""
	if query == m.query {
		return nil
	}
	m.query, m.filter = query, filter
	m.filteredCollapsed = nil
	if query != "" {
		m.filteredCollapsed = make(map[string]bool)
	}
	m.entries = nil
	m.cursor, m.offset = 0, 0
	m.rebuild()
	if m.tree {
		m.firstProject()
	}
	return nil
}

func (m *model) firstProject() {
	if i := slices.IndexFunc(m.entries, func(e entry) bool { return e.row != nil }); i >= 0 {
		m.cursor = i
		m.ensureVisible()
	}
}

func (m *model) remember(query string) {
	if query == "" {
		return
	}
	m.history = slices.DeleteFunc(m.history, func(old string) bool { return old == query })
	m.history = append(m.history, query)
	if len(m.history) > 50 {
		m.history = m.history[len(m.history)-50:]
	}
}

func (m *model) recall(key string) {
	if m.historyAt == len(m.history) {
		m.draft = m.input.Value()
	}
	if key == "ctrl+p" {
		m.historyAt = max(0, m.historyAt-1)
	} else {
		m.historyAt = min(len(m.history), m.historyAt+1)
	}
	value := m.draft
	if m.historyAt < len(m.history) {
		value = m.history[m.historyAt]
	}
	m.input.SetValue(value)
	m.input.CursorEnd()
	m.suggestionCursor, m.suggestionMoved = 0, false
	if m.settings.ui.LiveSearch {
		m.preview()
	}
}

// Return rune offsets so matching and highlighting agree on multi-byte names.
func fuzzySpan(text, query string) ([]int, bool) {
	needle := []rune(query)
	if len(needle) == 0 {
		return nil, false
	}
	var positions []int
	index := 0
	for _, r := range text {
		if unicode.ToLower(r) == needle[len(positions)] {
			positions = append(positions, index)
			if len(positions) == len(needle) {
				return positions, true
			}
		}
		index++
	}
	return nil, false
}

func matchRank(row domain.Row, filter []expression) int {
	score := 0
	for _, term := range filter {
		if term.fuzzy && !term.exclude {
			if strings.Contains(strings.ToLower(row.NamespacePath), term.value) {
				continue
			}
			if pos, ok := fuzzySpan(row.NamespacePath, term.value); ok {
				span := pos[len(pos)-1] - pos[0] + 1
				score += 1 + span - len(pos)
			}
		}
	}
	return score
}

func (m model) highlightMatch(text string, style lipgloss.Style, focused bool) string {
	if len(m.filter) == 0 {
		return style.Render(text)
	}
	runes := []rune(text)
	marks := make([]bool, len(runes))
	lower := strings.ToLower(text)
	for _, term := range m.filter {
		if term.exclude || term.field != "" {
			continue
		}
		if term.fuzzy && !strings.Contains(lower, term.value) {
			positions, _ := fuzzySpan(text, term.value)
			for _, pos := range positions {
				marks[pos] = true
			}
			continue
		}
		needle := []rune(term.value)
		haystack := []rune(lower)
		for i := 0; i+len(needle) <= len(haystack); i++ {
			if slices.Equal(haystack[i:i+len(needle)], needle) {
				for j := range needle {
					marks[i+j] = true
				}
			}
		}
	}
	var out strings.Builder
	for start := 0; start < len(runes); {
		end := start + 1
		for end < len(runes) && marks[end] == marks[start] {
			end++
		}
		part := style
		if marks[start] {
			if !focused {
				part = part.Foreground(m.settings.palette.match.GetForeground())
			}
			part = part.Bold(true).Underline(true)
		}
		out.WriteString(part.Render(string(runes[start:end])))
		start = end
	}
	return out.String()
}
