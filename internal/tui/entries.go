package tui

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"gitmate/internal/config"
	"gitmate/internal/domain"
)

func projectView(view string) bool {
	return slices.Contains([]string{"projects", "local", "remote", "dirty", "outdated", "issues", "uncategorized", "category", "hidden", "selected"}, view)
}

func hasProjects(view string) bool {
	return projectView(view) || view == "gitlab" || view == "github" || view == "workspace"
}

func (m *model) rebuild() {
	m.catalogRevision++
	current := m.current().id
	m.treeProjects = nil
	if hasProjects(m.view) {
		m.ensureRanks()
		for key := range m.selected {
			if r := m.row(key); r == nil || !m.visibilityMatches(*r) {
				delete(m.selected, key)
			}
		}
	}
	switch m.view {
	case "categories":
		m.entries = m.categoryEntries()
	case "instances":
		m.entries = m.instanceEntries()
	case "queue":
		m.entries = m.operationEntries()
	case "notifications":
		m.entries = nil
		for i, n := range m.events {
			m.entries = append(m.entries, entry{id: fmt.Sprint(len(m.events) - i), cells: []string{n.at.Format("15:04:05"), n.kind(), n.text}})
		}
	case "logs":
		m.entries = nil
		for i, line := range m.logs {
			m.entries = append(m.entries, entry{id: fmt.Sprintf("%d:%s", i, line), cells: []string{line}})
		}
	case "help":
		m.entries = m.keyEntries()
	default:
		if m.tree {
			m.entries = m.treeEntries()
		} else {
			m.entries = m.projectEntries()
		}
	}
	m.gitWidth = 3
	for _, item := range m.entries {
		if item.row != nil {
			m.gitWidth = max(m.gitWidth, len([]rune(item.cells[5])))
		}
	}
	m.projectCount, m.projectTotal = 0, 0
	catalog := hasProjects(m.view)
	if catalog {
		m.projectCount = len(m.entries)
		if m.tree {
			m.projectCount = len(m.treeProjects)
		}
	}

	m.tabCounts = make(map[string]int)
	tabs := m.catalogTabs()
	for _, row := range m.snapshot.Rows {
		if !catalog {
			break
		}
		if m.snapshot.Visibility.HiddenProjects[row.Key] {
			m.tabCounts["hidden"]++
		} else if !m.snapshot.Visibility.HideArchived || !row.Archived {
			for _, tab := range tabs {
				if tab != "hidden" && tab != "selected" && m.scope(tab, row) {
					m.tabCounts[tab]++
				}
			}
		}
		if m.projectScope(row) {
			m.projectTotal++
		}
	}
	m.countOutside()
	if current != "" {
		if index := slices.IndexFunc(m.entries, func(e entry) bool { return e.id == current }); index >= 0 {
			m.cursor = index
		}
	}
	m.move(0)
}

func (m *model) visibilityMatches(row domain.Row) bool {
	visibility := m.snapshot.Visibility
	hidden := visibility.HiddenProjects[row.Key]
	if m.view == "hidden" {
		return hidden
	}
	return !hidden && (!visibility.HideArchived || !row.Archived)
}

func (m *model) includeProject(row domain.Row) bool {
	return m.visibilityMatches(row) && m.projectScope(row) && m.searchMatch(row)
}

func (m *model) projectScope(row domain.Row) bool { return m.scope(m.view, row) }
func (m *model) scope(view string, row domain.Row) bool {
	switch view {
	case "selected":
		return m.selected[row.Key]
	case "hidden":
		return m.snapshot.Visibility.HiddenProjects[row.Key]
	case "gitlab":
		return row.Provider != config.GitHubProvider
	case "github":
		return row.Provider == config.GitHubProvider
	case "local":
		return row.Repo.Present
	case "remote":
		return !row.Repo.Present
	case "issues":
		return projectIssue(&row)
	case "dirty":
		return row.Status("dirty")
	case "outdated":
		return row.Status("outdated")
	case "uncategorized":
		return row.Assignment == nil
	case "category":
		return row.Category() == m.category
	case "workspace":
		return row.Assignment != nil
	default:
		return true
	}
}

func projectIssue(r *domain.Row) bool {
	g := r.Repo.Git
	return r.Repo.StatusError != "" || r.Repo.FetchError != "" || r.Operation != nil && jobFailed(*r.Operation) ||
		!r.Checking && !r.Repo.Present && r.Assignment != nil && r.Assignment.Managed || r.Repo.Present && g.Ahead > 0 && g.Behind > 0
}

func (m *model) projectEntries() []entry {
	var result []entry
	for i := range m.snapshot.Rows {
		row := &m.snapshot.Rows[i]
		if !m.includeProject(*row) {
			continue
		}
		item := projectEntry(row, m.catalogPath(row))
		if m.lookup.result != nil && m.lookup.result.query == m.query {
			item.rank = m.lookup.result.rank[row.Key]
		}
		result = append(result, item)
	}
	slices.SortFunc(result, func(a, b entry) int {
		if a.rank != b.rank {
			return cmp.Compare(a.rank, b.rank)
		}
		return m.compareRows(a.row, b.row)
	})
	return result
}

func (m *model) compareRows(a, b *domain.Row) int {
	var v int
	switch m.sortBy {
	case 5:
		v = cmp.Compare(a.Repo.Git.Behind, b.Repo.Git.Behind)
	case 6:
		v = a.Repo.LastFetch.Compare(b.Repo.LastFetch)
	case 7:
		v = a.LastActivity.Compare(b.LastActivity)
	default:
		field := func(r *domain.Row) string {
			switch m.sortBy {
			case 1:
				return r.Instance
			case 2:
				return r.Category()
			case 3:
				return projectState(*r)
			case 4:
				if r.Repo.Git.Branch != "" {
					return r.Repo.Git.Branch
				}
				return r.DefaultBranch
			case 8:
				return r.Visibility
			case 9:
				return r.LocalPath
			}
			return m.catalogPath(r)
		}
		v = cmp.Compare(strings.ToLower(field(a)), strings.ToLower(field(b)))
	}
	if v == 0 {
		v = cmp.Compare(a.NamespacePath, b.NamespacePath)
	}
	if v == 0 {
		v = cmp.Compare(a.Key.String(), b.Key.String())
	}
	if m.reverse {
		return -v
	}
	return v
}

func projectEntry(row *domain.Row, name string) entry {
	if name == "" {
		name = row.Project.Key.String()
	}
	category := row.Category()
	if category == "" {
		category = "—"
	}
	branch := row.Repo.Git.Branch
	if !row.Repo.Present {
		branch = row.DefaultBranch
	}
	if branch == "" {
		branch = "—"
	}
	return entry{id: "project:" + row.Project.Key.String(), row: row, cells: []string{name, row.Instance, category, projectState(*row), branch, gitIndicators(*row), stamp(row.Repo.LastFetch), activityStamp(row.LastActivity), row.Visibility, row.LocalPath}}
}

func projectStatus(row domain.Row) string {
	if flags := row.Flags(); len(flags) > 0 {
		for i, f := range flags {
			flags[i] = titleCase(f)
		}
		return strings.Join(flags, " · ")
	}
	return "Local"
}

func (m *model) categoryEntries() []entry {
	total, local := map[string]int{}, map[string]int{}
	for _, r := range m.snapshot.Rows {
		total[r.Category()]++
		if r.Repo.Present {
			local[r.Category()]++
		}
	}
	var entries []entry
	for _, category := range m.snapshot.Categories {
		entries = append(entries, entry{id: "category:" + category, category: category, cells: []string{category, strconv.Itoa(total[category]), strconv.Itoa(local[category])}})
	}
	return entries
}

func (m *model) instanceEntries() []entry {
	var entries []entry
	for _, i := range m.snapshot.Instances {
		entries = append(entries, entry{id: i.Name, cells: []string{i.Name, i.Status, stamp(i.LastSuccess), i.URL, i.Error}})
	}
	return entries
}

func (m *model) operationEntries() []entry {
	var entries []entry
	for _, op := range m.snapshot.Operations {
		ref := op.Instance
		if op.ProjectID > 0 {
			ref = m.operationTarget(op)
		}
		if ref == "" {
			ref = "—"
		}
		line := op.Error
		if line == "" {
			line = op.Progress
		}
		id := strconv.FormatInt(op.ID, 10)
		entries = append(entries, entry{id: id, operation: op.ID, activeOp: op.Status == domain.Pending || op.Status == domain.Running, cells: []string{id, op.Kind, ref, string(op.Status), stamp(op.Created), line}})
	}
	slices.SortStableFunc(entries, func(a, b entry) int {
		active := func(e entry) bool { return e.activeOp }
		if active(a) == active(b) {
			return 0
		}
		if active(a) {
			return -1
		}
		return 1
	})
	return entries
}

type folderCache struct {
	root                  *folder
	sortBy                int
	reverse               bool
	view, category, query string
	visibility            uint64
}
type folder struct {
	stats                         groupStats
	id, label, instance, category string
	names                         []string
	items                         []entry
	children                      map[string]*folder
	projects                      []*domain.Row
	localCount                    int
}

func (f *folder) add(path []string, row *domain.Row) *folder {
	for _, name := range path {
		if f.children == nil {
			f.children = make(map[string]*folder)
		}
		if f.children[name] == nil {
			f.children[name] = &folder{id: f.id + "/" + name, label: name, instance: row.Instance, category: row.Category()}
		}
		f = f.children[name]
		f.stats.add(row)
		if f.instance != row.Instance {
			f.instance = ""
		}
		if f.category != row.Category() {
			f.category = ""
		}
		if row.Repo.Present {
			f.localCount++
		}
	}
	return f
}

// Local shows the path under workspace.root. Projects and provider views
// retain the server namespace even when the checkout has moved.
func (m *model) catalogPath(row *domain.Row) string {
	if m.view != "local" {
		return row.NamespacePath
	}
	if m.workspace != "" {
		if rel, ok := strings.CutPrefix(row.LocalPath, m.workspace+string(filepath.Separator)); ok {
			return filepath.Base(m.workspace) + "/" + filepath.ToSlash(rel)
		}
	}
	if a := row.Assignment; a != nil && a.RelativePath != "" {
		return filepath.ToSlash(filepath.Join(filepath.Base(m.workspace), a.Category, a.RelativePath))
	}
	return row.NamespacePath
}

// Rendering, revealing a project and folding its ancestors must agree.
func (m *model) projectFolders(row *domain.Row) []string {
	if m.view == "local" {
		parts := strings.Split(m.catalogPath(row), "/")
		return parts[:len(parts)-1]
	}
	owner, path := row.Instance, row.NamespacePath
	if m.view == "workspace" && row.Assignment != nil {
		owner, path = row.Category(), row.Assignment.RelativePath
	}
	parts := strings.Split(path, "/")
	return append([]string{owner}, parts[:len(parts)-1]...)
}

func (m *model) reveal(row *domain.Row) {
	id := m.view
	for _, part := range m.projectFolders(row) {
		id += "/" + part
		m.setCollapsed(id, false)
	}
}

func (m *model) treeEntries() []entry {
	key := folderCache{sortBy: m.sortBy, reverse: m.reverse, view: m.view, category: m.category, query: m.query, visibility: m.snapshot.Visibility.Revision}
	tree := m.treeCache.root
	old := m.treeCache
	old.root = nil
	if m.snapshot.RowsVersion == 0 || tree == nil || key != old || m.view == "selected" {
		tree = &folder{id: m.view}
		// Derive the tree from matching projects so filtered or hidden branches disappear.
		for i := range m.snapshot.Rows {
			row := &m.snapshot.Rows[i]
			if !m.includeProject(*row) {
				continue
			}
			node := tree.add(m.projectFolders(row), row)
			node.projects = append(node.projects, row)
		}
		key.root = tree
		m.treeCache = key
	}
	results := make([]entry, 0, len(m.entries))
	projects := make([]*domain.Row, 0, m.projectCount)
	// Each group indexes a contiguous range in the same project list.
	// Collapsed branches contribute their projects without rendering their rows.
	var collect func(*folder)
	collect = func(f *folder) {
		projects = append(projects, f.projects...)
		for _, child := range f.children {
			collect(child)
		}
	}
	var show func(*folder, string, int)
	show = func(f *folder, indent string, parentIndex int) {
		if f.names == nil {
			f.names = sortedKeys(f.children)
		}
		names := f.names
		for i, name := range names {
			child := f.children[name]
			// Keep the workspace root and category navigable even when
			// the category contains only one chain of subfolders.
			category := m.view == "local" && parentIndex >= 0 && results[parentIndex].parentIndex < 0
			if m.settings.ui.CompactFolders && f != tree && !category {
				for len(child.projects) == 0 && len(child.children) == 1 {
					for _, next := range child.children {
						name += "/" + next.label
						child = next
					}
				}
			}
			guide, nextIndent := m.guides(indent, i == len(names)-1 && len(f.projects) == 0)
			symbol := "▾ "
			if m.isCollapsed(child.id) {
				symbol = "▸ "
			}
			index, start := len(results), len(projects)
			results = append(results, entry{group: child.stats, parentIndex: parentIndex, id: child.id, parent: f.id, localCount: child.localCount, tree: true, guide: guide, cells: []string{symbol + name, child.instance, child.category, ""}})
			if m.isCollapsed(child.id) {
				collect(child)
			} else {
				show(child, nextIndent, index)
			}
			results[index].groupStart, results[index].groupEnd = start, len(projects)
		}
		if f.items == nil && len(f.projects) > 0 {
			slices.SortFunc(f.projects, func(a, b *domain.Row) int {
				if m.lookup.result != nil && m.lookup.result.query == m.query {
					if d := cmp.Compare(m.lookup.result.rank[a.Key], m.lookup.result.rank[b.Key]); d != 0 {
						return d
					}
				}
				return m.compareRows(a, b)
			})
			f.items = make([]entry, len(f.projects))
			for i, r := range f.projects {
				name := r.Path
				switch {
				case m.view == "local":
					name = filepath.Base(m.catalogPath(r))
				case m.view == "workspace" && r.Assignment != nil:
					name = filepath.Base(r.Assignment.RelativePath)
				case name == "":
					name = filepath.Base(r.NamespacePath)
				}
				f.items[i] = projectEntry(r, name)
			}
		}
		for i, item := range f.items {
			r := item.row
			item.guide, _ = m.guides(indent, i == len(f.projects)-1)
			item.parentIndex = parentIndex
			item.parent = f.id
			results = append(results, item)
			projects = append(projects, r)
		}
	}
	show(tree, "", -1)
	m.treeProjects = projects
	return results
}

func stamp(t time.Time) string { return formatStamp(t, "02.01 15:04") }

func activityStamp(t time.Time) string { return formatStamp(t, "02.01.2006 15:04") }

func formatStamp(t time.Time, layout string) string {
	if t.IsZero() || t.UnixMilli() < 0 {
		return "—"
	}
	return t.Local().Format(layout)
}

func (m model) projectDetail(row domain.Row) []string {
	project := row.NamespacePath
	if project == "" {
		project = row.Key.String()
	}
	category := row.Category()
	if category == "" {
		category = m.tr("Uncategorized")
	}
	path := row.LocalPath
	if path == "" {
		path = "—"
	}
	lines := []string{
		m.tr("Project") + ": " + project,
		m.tr("State") + ": " + m.stateLabel(projectStatus(row)),
		m.tr("Category") + ": " + category,
		m.tr("Local path") + ": " + path,
		m.tr("Repository") + ": " + strings.TrimSpace(row.Project.Key.String()+" "+row.Visibility),
		m.tr("Web URL") + ": " + row.Web,
		m.tr("Branch") + ": " + row.Repo.Git.Branch,
		m.tr("Upstream") + ": " + row.Repo.Git.Upstream,
		m.trf("Changes: %d tracked · %d untracked", row.Repo.Git.Changed, row.Repo.Git.Untracked),
		m.tr("Fetch") + ": " + m.stateLabel(titleCase(row.Repo.FetchStatus)) + " · " + m.tr("last success") + " " + stamp(row.Repo.LastFetch),
		m.tr("Last attempt") + ": " + stamp(row.Repo.LastFetchAttempt) + " · " + m.tr("next") + " " + stamp(row.Repo.NextFetch),
		m.tr("Last activity") + ": " + activityStamp(row.LastActivity),
	}
	if row.DefaultBranch != "" {
		lines = append(lines, m.tr("Default branch")+": "+row.DefaultBranch)
	}
	if row.Repo.StatusError != "" {
		lines = append(lines, m.tr("Git error")+": "+row.Repo.StatusError)
	}
	if row.Repo.FetchError != "" {
		lines = append(lines, m.tr("Fetch error")+": "+row.Repo.FetchError)
	}
	if row.Operation != nil && row.Operation.Error != "" {
		lines = append(lines, m.tr("Operation error")+": "+row.Operation.Error)
	}
	if len(row.Topics) > 0 {
		lines = append(lines, m.tr("Topics")+": "+strings.Join(row.Topics, ", "))
	}
	if row.Description != "" {
		lines = append(lines, "", row.Description)
	}
	return lines
}

func (m model) operationTarget(op domain.Operation) string {
	if op.ProjectID == 0 {
		return op.Instance
	}
	if row := m.row(op.Key); row != nil && row.NamespacePath != "" {
		return op.Instance + "/" + row.NamespacePath
	}
	return op.Key.String()
}

func (m model) operationDetail(op domain.Operation) []string {
	return []string{
		m.tr(operationName(op.Kind)) + "  " + m.stateLabel(titleCase(string(op.Status))),
		m.tr("Target") + ": " + m.operationTarget(op),
		m.tr("Created") + ": " + stamp(op.Created),
		m.tr("Started") + ": " + stamp(op.Started),
		m.tr("Finished") + ": " + stamp(op.Finished),
		m.trf("Attempts: %d", op.Attempts),
		m.progressText(op.Progress), op.Error,
	}
}
