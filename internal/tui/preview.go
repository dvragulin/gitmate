package tui

import (
	"fmt"
	"strings"
	"time"

	"gitmate/internal/domain"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

var previewTabs = []string{"Overview", "README", "Changes", "Commits", "Branches"}

type previewID struct {
	key     domain.Key
	tab     int
	path    string
	fetched time.Time
	git     domain.GitStatus
}

type previewDue struct {
	id      previewID
	version int
}

type previewResult struct {
	previewDue
	lines []string
	until time.Time
}

type previewPane struct {
	open        bool
	tab, offset int
	target      string
	request     previewDue
	cache       map[previewID]previewResult
}

func (m *model) schedulePreview() tea.Cmd {
	e := m.current()
	pane := &m.side
	if e.id != pane.target {
		pane.offset = 0
		pane.target = e.id
	}
	var id previewID
	if pane.open && pane.tab > 0 && hasProjects(m.view) && e.row != nil && e.row.Repo.Present {
		r := e.row
		id = previewID{r.Key, pane.tab, r.LocalPath, r.Repo.LastFetch, r.Repo.Git}
	}
	if pane.request.id == id {
		result, ok := pane.cache[id]
		if !ok || time.Now().Before(result.until) {
			return nil
		}
	}
	pane.request = previewDue{id, pane.request.version + 1}
	if id.tab == 0 || time.Now().Before(pane.cache[id].until) {
		return nil
	}
	delete(pane.cache, id)
	due := pane.request
	return tea.Tick(150*time.Millisecond, func(time.Time) tea.Msg { return due })
}

func (m *model) loadPreview(due previewDue) tea.Cmd {
	if m.side.request != due || m.core == nil {
		return nil
	}
	core := m.core
	return func() tea.Msg {
		text, err := core.Preview(due.id.key, previewTabs[due.id.tab])
		ttl := 15 * time.Second
		if err != nil {
			text = err.Error()
			ttl = 3 * time.Second
		}
		if text == "" {
			text = "No entries"
		}
		lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		if len(lines) > 500 {
			lines = append(lines[:500], "…")
		}
		return previewResult{due, lines, time.Now().Add(ttl)}
	}
}

func (m *model) receivePreview(result previewResult) {
	if m.side.request != result.previewDue {
		return
	}
	if len(m.side.cache) >= 16 || m.side.cache == nil {
		m.side.cache = map[previewID]previewResult{}
	}
	m.side.cache[result.id] = result
}

func (m model) previewBody(width int) []string {
	e := m.current()
	var lines []string
	switch {
	case e.row == nil:
		_, lines = m.contextSummary()
	case m.side.tab == 0:
		lines = m.projectDetail(*e.row)
	case !e.row.Repo.Present:
		lines = []string{m.trf("A local checkout is required for %s.", m.tr(previewTabs[m.side.tab])), m.tr("Press 1 to return to the catalog.")}
	default:
		if result, ok := m.side.cache[m.side.request.id]; ok {
			lines = result.lines
		} else {
			lines = []string{m.tr("Loading…")}
		}
	}
	var out []string
	for _, line := range lines {
		out = append(out, strings.Split(ansi.Hardwrap(clean(line), max(1, width-4), true), "\n")...)
	}
	return out
}

func (m model) previewLines(w, h int) []string {
	p := m.settings.palette
	body := m.previewBody(w)
	offset := min(m.side.offset, max(0, len(body)-h+2))
	var rows []string
	for _, line := range body[offset:min(len(body), offset+h-2)] {
		style := p.body
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, "*") {
			style = p.highlight
		}
		rows = append(rows, style.Render(" "+line))
	}
	title := " [5] " + m.tr("Preview") + " · " + m.tr(previewTabs[m.side.tab]) + " "
	if w < 36 {
		title = " [5] " + m.tr(previewTabs[m.side.tab]) + " "
	}
	suffix := fmt.Sprintf(" ‹ %d/%d › ", m.side.tab+1, len(previewTabs))
	frame := m.panelFrame(5)
	return renderPanel(frame.Bold(true).Render(title), p.menu.Render(suffix), rows, w, h, frame, p.body)
}

func (m *model) previewKey(key string) tea.Cmd {
	g := m.geometry()
	switch key {
	case "1", "esc":
		m.focus = 1
		if m.width < 86 {
			m.side.open = false
		}
	case "[", "]":
		m.side.tab = adjacentTab(m.side.tab, len(previewTabs), key)
		m.side.offset = 0
	default:
		w := m.width - g.catalogWidth
		if w == 0 {
			w = m.width
		}
		m.side.offset = moveOffset(key, m.side.offset, len(m.previewBody(w)), g.catalogHeight-2)
	}
	return nil
}
