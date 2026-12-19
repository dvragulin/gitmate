package tui

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"gitmate/internal/domain"

	tea "github.com/charmbracelet/bubbletea"
)

type groupStats struct{ dirty, behind, ahead, issues, archived int }

func (g *groupStats) add(r *domain.Row) {
	if r.Repo.Git.Dirty {
		g.dirty++
	}
	if r.Repo.Git.Behind > 0 {
		g.behind++
	}
	if r.Repo.Git.Ahead > 0 {
		g.ahead++
	}
	if projectIssue(r) {
		g.issues++
	}
	if r.Archived {
		g.archived++
	}
}

type groupUsage struct {
	target   string
	revision int
	keys     []domain.Key
	cancel   context.CancelFunc
	version  int
	result   usageResult
}
type usageResult struct {
	version int
	bytes   int64
	partial bool
	until   time.Time
}

// Recheck group membership only on a catalog rebuild or a cursor change.
// In particular, spinner ticks never walk the catalog or start parallel scans.
func (m *model) scheduleGroup() tea.Cmd {
	e := m.current()
	u := &m.usage
	visible := m.focus == 3 || (!m.zoom && m.geometry().dashboardHeight > 0 && slices.Contains(m.bottomPanels(), 3))
	if !m.settings.ui.GroupDiskUsage || m.core == nil || !visible || (!e.tree && e.space == "") || len(m.selected) > 1 || e.localCount == 0 {
		if u.cancel != nil {
			u.cancel()
			*u = groupUsage{version: u.version + 1}
		}
		return nil
	}
	fresh := u.result.until.IsZero() || time.Now().Before(u.result.until)
	if fresh && u.target == e.id && u.revision == m.catalogRevision {
		return nil
	}
	keys := make([]domain.Key, 0, e.localCount)
	if e.space != "" {
		for _, r := range m.snapshot.Rows {
			if r.Repo.Present && r.Workspace() == e.space {
				keys = append(keys, r.Key)
			}
		}
	} else {
		for _, r := range m.treeProjects[e.groupStart:e.groupEnd] {
			if r.Repo.Present {
				keys = append(keys, r.Key)
			}
		}
	}
	slices.SortFunc(keys, func(a, b domain.Key) int {
		if a.Instance != b.Instance {
			return strings.Compare(a.Instance, b.Instance)
		}
		return cmp.Compare(a.ProjectID, b.ProjectID)
	})
	if fresh && u.target == e.id && slices.Equal(u.keys, keys) {
		u.revision = m.catalogRevision
		return nil
	}
	if u.cancel != nil {
		u.cancel()
	}
	if prior, ok := m.groupCache[e.id]; ok && slices.Equal(prior.keys, keys) && time.Now().Before(prior.result.until) {
		prior.version = u.version + 1
		prior.result.version = prior.version
		prior.revision = m.catalogRevision
		*u = prior
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	version := u.version + 1
	*u = groupUsage{target: e.id, keys: keys, cancel: cancel, version: version, revision: m.catalogRevision}
	core := m.core
	return func() tea.Msg {
		defer cancel()
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(250 * time.Millisecond):
		}
		bytes, partial := core.GroupUsage(ctx, keys)
		return usageResult{version, bytes, partial, time.Now().Add(time.Minute)}
	}
}

func diskSize(bytes int64) string {
	size := float64(bytes)
	for _, unit := range []string{"B", "KiB", "MiB", "GiB", "TiB"} {
		if size < 1024 || unit == "TiB" {
			if unit == "B" {
				return fmt.Sprintf("%d B", bytes)
			}
			return fmt.Sprintf("%.1f %s", size, unit)
		}
		size /= 1024
	}
	return ""
}

func (m model) diskUsage(e entry) string {
	size := "0 B"
	if e.localCount > 0 {
		size = m.tr("Calculating…")
		if u := m.usage; u.target == e.id && u.result.version == u.version {
			size = diskSize(u.result.bytes)
			if u.result.partial {
				size += " " + m.tr("(partial)")
			}
		}
	}
	disk := ""
	if m.settings.ui.GroupDiskUsage && !m.demo {
		disk = "   " + m.tr("Disk") + ": " + size
	}
	return disk
}
func (m model) groupLines(e entry) []string {
	total := e.groupEnd - e.groupStart
	disk := m.diskUsage(e)
	g := e.group
	return []string{
		strings.TrimPrefix(e.id, m.view+"/"),
		m.trf("Projects in view: %d", total) + disk,
		m.trf("Local: %d", e.localCount) + "   " + m.trf("Remote: %d", total-e.localCount),
		m.trf("Dirty: %d", g.dirty) + "   " + m.trf("Issues: %d", g.issues),
		m.trf("Ahead: %d", g.ahead) + "   " + m.trf("Behind: %d", g.behind),
		m.trf("Archived: %d", g.archived),
	}
}
