package tui

import (
	"fmt"
	"strings"
)

type selectionStats struct {
	dirty, behind, archived, hidden, offline int
	sources, workspaces                      map[string]int
	ready                                    map[string]int
}

func (m *model) updateSelectionStats() {
	m.selectedOutside, m.localSelected = 0, 0
	s := selectionStats{sources: map[string]int{}, workspaces: map[string]int{}, ready: map[string]int{}}
	for k := range m.selected {
		r := m.row(k)
		if r == nil {
			continue
		}
		if r.Status("missing") {
			s.ready["missing"]++
		}
		if r.Repo.Present {
			m.localSelected++
			if r.SourceOffline {
				s.offline++
			}
			if r.Repo.Git.Upstream == "" && !r.Repo.Git.Detached {
				s.ready["upstream"]++
			}
		}
		if !m.includeProject(*r) {
			m.selectedOutside++
		}
		if r.Repo.Git.Dirty {
			s.dirty++
		}
		if r.Repo.Git.Behind > 0 {
			s.behind++
		}
		if r.Archived {
			s.archived++
		}
		if m.snapshot.Visibility.HiddenProjects[k] {
			s.hidden++
		}
		s.sources[r.SourceName()]++
		s.workspaces[r.Workspace()]++
		for _, kind := range []string{"fetch", "sync", "pull", "clone"} {
			if batchReason(kind, r) == "" {
				s.ready[kind]++
			}
		}
	}
	m.stats = s
	m.groupCounts = nil
	if len(m.treeProjects) > 0 && len(m.selected) > 0 {
		m.groupCounts = make([]int, len(m.treeProjects)+1)
		for i, r := range m.treeProjects {
			m.groupCounts[i+1] = m.groupCounts[i]
			if m.selected[r.Key] {
				m.groupCounts[i+1]++
			}
		}
	}
}

func (m model) groupSelected(e entry) int {
	if e.groupEnd >= len(m.groupCounts) {
		return 0
	}
	return m.groupCounts[e.groupEnd] - m.groupCounts[e.groupStart]
}

func (m model) selectionLines() []string {
	s := m.stats
	summary := func(values map[string]int) string {
		names := []string{}
		for _, k := range sortedKeys(values) {
			name := k
			if name == "" {
				name = m.tr("Unassigned")
			}
			names = append(names, fmt.Sprintf("%s (%d)", name, values[k]))
		}
		return strings.Join(names, ", ")
	}
	total := len(m.selected)
	lines := []string{
		m.trf("Selected: %d", total),
		m.trf("Local: %d", m.localSelected) + "   " + m.trf("Remote: %d", total-m.localSelected),
		m.trf("Dirty: %d", s.dirty) + "   " + m.trf("Behind: %d", s.behind),
		m.trf("Archived: %d", s.archived) + "   " + m.trf("Hidden: %d", s.hidden),
	}
	if m.selectedOutside != 0 {
		lines = append(lines, m.trf("%d selected outside this view", m.selectedOutside))
	}
	return append(lines, m.tr("Sources")+": "+summary(s.sources), m.tr("Workspaces")+": "+summary(s.workspaces))
}

func (m model) selectionHints() []shortcut {
	n := len(m.selected)
	var hints []shortcut
	add := func(key, desc string, count int) {
		if count > 0 {
			if n > 1 {
				desc = fmt.Sprintf("%s (%d)", m.tr(desc), count)
			}
			hints = append(hints, shortcut{key, desc})
		}
	}
	if m.view == "hidden" {
		add("h", "restore", n)
	} else {
		add("F", "fetch", m.stats.ready["fetch"])
		add("c", "clone", m.stats.ready["clone"])
		if n == 1 && m.localSelected == 1 {
			add("p", "pull", 1)
		} else {
			add("p", "pull", m.stats.ready["pull"])
		}
		add("h", "hide", n)
	}
	add("d", "delete local", m.localSelected+m.stats.ready["missing"])
	return append(hints, shortcut{"a", "actions"})
}
