package tui

import (
	"context"
	"slices"
	"strings"
	"time"

	"gitmate/internal/domain"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/junegunn/fzf/src/algo"
	"github.com/junegunn/fzf/src/util"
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
		_ = m.preview()
	}
}

func init() { algo.Init("path") }

func fuzzy(text, query string, positions bool) (algo.Result, *[]int) {
	chars := util.ToChars([]byte(text))
	return algo.FuzzyMatchV2(false, false, true, &chars, []rune(query), positions, nil)
}

// Return rune offsets so matching and highlighting agree on multi-byte names.
func fuzzySpan(text, query string) ([]int, bool) {
	result, positions := fuzzy(text, query, true)
	if positions == nil || result.Start < 0 {
		return nil, false
	}
	return *positions, true
}

// Command filters and small catalogs bypass the asynchronous input worker.
// Use the same scoring pass in both paths and on catalog invalidation.
func (m *model) ensureRanks() {
	if result := m.lookup.result; result != nil && result.query == m.query && result.version == m.snapshot.RowsVersion {
		return
	}
	if !slices.ContainsFunc(m.filter, func(e expression) bool { return e.fuzzy && !e.exclude }) {
		return
	}
	m.lookup.result = evaluateSearch(context.Background(), m.snapshot.Rows, m.filter, searchMatches{version: m.snapshot.RowsVersion, query: m.query}, nil, false)
}

func evaluateSearch(ctx context.Context, rows []domain.Row, filter []expression, result searchMatches, prev *searchMatches, narrow bool) *searchMatches {
	result.rank = make(map[domain.Key]int)
	for i := range rows {
		if i%64 == 0 && ctx.Err() != nil {
			return nil
		}
		r := &rows[i]
		if narrow {
			if _, ok := prev.rank[r.Key]; !ok {
				continue
			}
		}
		if ok, rank := matchScore(*r, filter); ok {
			result.rank[r.Key] = rank
		}
	}
	return &result
}

type searchMatches struct {
	seq, version uint64
	input, query string
	rank         map[domain.Key]int
}
type searchLookup struct {
	seq    uint64
	cancel context.CancelFunc
	result *searchMatches
}

func (s *searchLookup) stop() {
	s.seq++
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}
func (m *model) searchMatch(row domain.Row) bool {
	if result := m.lookup.result; result != nil && result.query == m.query && result.version == m.snapshot.RowsVersion {
		_, ok := result.rank[row.Key]
		return ok
	}
	return matches(row, m.filter)
}
func (m *model) liveSearch(cmd tea.Cmd) tea.Cmd {
	m.lookup.stop()
	input := m.input.Value()
	query := strings.TrimSpace(input)
	filter, err := m.parseFilter(query)
	if err != nil || len(m.snapshot.Rows) < 1000 || query == "" || m.core == nil {
		_ = m.preview()
		return cmd
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.lookup.cancel = cancel
	rows := m.snapshot.Rows
	result := searchMatches{seq: m.lookup.seq, version: m.snapshot.RowsVersion, input: input, query: query}
	prev := m.lookup.result
	narrow := prev != nil && prev.version == result.version && strings.HasPrefix(query, prev.query) && !strings.ContainsAny(query, " !:\"")
	return tea.Batch(cmd, func() tea.Msg {
		defer cancel()
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(90 * time.Millisecond):
		}
		if found := evaluateSearch(ctx, rows, filter, result, prev, narrow); found != nil {
			return *found
		}
		return nil
	})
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
