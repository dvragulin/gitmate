package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"gitmate/internal/app"
	"gitmate/internal/config"
	"gitmate/internal/domain"
	"gitmate/internal/scheduler"
	"gitmate/internal/workspace"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestFilter(t *testing.T) {
	r := domain.Row{
		Project: domain.Project{Key: domain.Key{Instance: "Example", ProjectID: 1}, Name: "Gateway",
			NamespacePath: "acme/mesh/gateway", Description: "Edge ingress", Topics: []string{"Networks"}, Archived: true},
		Assignment: &domain.Assignment{Workspace: "Platform"},
		Repo:       domain.Repository{Present: true, Git: domain.GitStatus{Dirty: true, Behind: 3}},
	}
	for _, input := range []string{"MESH instance:example workspace:platform local:true archived:true status:dirty",
		"networks ingress status:outdated", "status:archived"} {
		f, err := parseFilter(input)
		if err != nil || !matches(r, f) {
			t.Errorf("%q did not match (%v)", input, err)
		}
	}
	for _, input := range []string{"networks local:false", "instance:other status:dirty", "egress archived:true"} {
		f, err := parseFilter(input)
		if err != nil || matches(r, f) {
			t.Errorf("%q unexpectedly matched (%v)", input, err)
		}
	}
	for _, input := range []string{"local:yes", "archive:true", "instance:", "status:bad", "space:x archived:0"} {
		if _, err := parseFilter(input); err == nil {
			t.Errorf("%q was accepted", input)
		}
	}
}

func TestRefreshKeepsCursorFilterAndSelection(t *testing.T) {
	makeRow := func(id int64) domain.Row {
		return domain.Row{Project: domain.Project{Key: domain.Key{Instance: "a", ProjectID: id},
			Name: fmt.Sprintf("Repo %d", id), NamespacePath: fmt.Sprintf("foo/bar-%02d", id), Available: true}}
	}
	m := New(nil, app.Snapshot{Rows: []domain.Row{makeRow(3), makeRow(4), makeRow(5)}}).(*model)
	m.settings.ui.DefaultTree = false
	m.setTree(false)
	m.query = "foo"
	m.filter, _ = parseFilter(m.query)
	m.cursor = 1
	project := makeRow(4).Project.Key
	m.selected[project] = true
	m.Update(snapshotMsg{state: app.Snapshot{Rows: []domain.Row{makeRow(1), makeRow(3), makeRow(4), makeRow(5)}}})
	if got := m.current().row.Project.Key; got != project || !m.selected[project] || m.query != "foo" {
		t.Fatalf("refresh reset navigation state: selected=%v current=%v query=%s", m.selected, got, m.query)
	}
	for _, width := range []int{24, 50, 100, 140} {
		m.Update(tea.WindowSizeMsg{Width: width, Height: 16})
		display := strings.Split(m.View(), "\n")
		if len(display) != 16 {
			t.Errorf("screen has %d lines", len(display))
		}
		for _, line := range display {
			if ansi.StringWidth(line) > width {
				t.Errorf("screen exceeds width %d: %q", width, line)
			}
		}
	}
}

func TestDashboardTabsAndContext(t *testing.T) {
	remote := domain.Row{Project: domain.Project{Key: domain.Key{Instance: "a", ProjectID: 1}, Path: "api",
		NamespacePath: "team/api", Available: true}}
	local := domain.Row{Project: domain.Project{Key: domain.Key{Instance: "a", ProjectID: 2}, Path: "web",
		NamespacePath: "team/web", Available: true},
		Assignment: &domain.Assignment{Workspace: "work", RelativePath: "web"},
		Repo:       domain.Repository{Present: true, Git: domain.GitStatus{Branch: "main", Upstream: "origin/main"}}}
	state := app.Snapshot{
		Rows:      []domain.Row{remote, local},
		Instances: []domain.InstanceState{{Name: "a", Status: "SYNCING"}, {Name: "b", Status: "ONLINE"}},
		Metrics:   map[scheduler.Pool]scheduler.Metrics{scheduler.API: {Active: 2, Limit: 8}},
		Operations: []domain.Operation{
			{ID: 1, Kind: "discovery", Key: domain.Key{Instance: "a"}, Status: domain.Running},
			{ID: 2, Kind: "clone", Key: remote.Key, Status: domain.Pending},
		},
	}
	m := New(nil, state).(*model)
	m.settings.ui.DefaultTree = false
	m.setTree(false)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 30})
	lines := strings.Split(ansi.Strip(m.View()), "\n")
	for _, part := range []string{"online", "API: 2/8 busy", "Discovery", "Clone", "Queued", "[4] Progress", "Project", "team/api", "List", "Tree"} {
		if !strings.Contains(strings.Join(lines, "\n"), part) {
			t.Errorf("screen is missing %q", part)
		}
	}
	footer := lines[len(lines)-footerHeight:]
	if !strings.Contains(footer[3], "? help") || strings.Contains(footer[3], "c clone") ||
		!strings.Contains(footer[3], "Space select | Enter details") || !strings.HasPrefix(footer[2], "╰") {
		t.Fatalf("navigation and contextual keys must share the line below the command panel: %q", footer)
	}
	m.Update(tea.MouseMsg{X: 3, Y: 3, Action: tea.MouseActionMotion})
	if m.current().row.Key != local.Key || !strings.Contains(m.View(), "v preview") || !strings.Contains(m.View(), "origin/main") {
		t.Fatal("hover did not update target, summary and available actions")
	}
	pressKey(m, tea.KeyTab)
	if !m.tree || m.current().row == nil || m.current().row.Key != local.Key {
		t.Fatal("tree dropped focused project")
	}
	pressKey(m, tea.KeyTab)
	if m.tree || m.current().row.Key != local.Key {
		t.Fatal("list dropped focused project")
	}
	m.command("local")
	pressKey(m, tea.KeyTab)
	for _, row := range m.entries {
		if row.row != nil && row.row.Key != local.Key {
			t.Fatalf("tree ignored scope: %+v", row.row)
		}
	}
	m.command("workspace")
	pressKey(m, tea.KeyTab)
	if len(m.entries) != 1 || m.entries[0].row.Key != local.Key {
		t.Fatal("workspace list included an unassigned project")
	}
}

func TestCommandGroupsAndQueueContext(t *testing.T) {
	m := New(nil, app.Snapshot{Operations: []domain.Operation{{ID: 1, Kind: "fetch", Status: domain.Running}}}).(*model)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 36})
	m.command("help")
	display := ansi.Strip(m.View())
	for _, label := range []string{"Repository actions", "Navigation", "Fetch origin", "Confirm Pull", "←/→"} {
		if !strings.Contains(display, label) {
			t.Errorf("help is missing %s", label)
		}
	}
	m.prompt("command", "que")
	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.input.Value() != "queue" || m.view != "help" {
		t.Fatal("Tab should complete without leaving the command prompt")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.view != "queue" || !strings.Contains(m.View(), "x cancel") {
		t.Fatalf("command suggestion did not select queue: %s", m.view)
	}
	m.Update(snapshotMsg{state: app.Snapshot{Operations: []domain.Operation{{ID: 1, Kind: "fetch", Status: domain.Success}}}})
	if strings.Contains(m.View(), "x cancel") {
		t.Fatal("cancel is advertised for a completed job")
	}
}

func TestTabCompletesFilterAtCaret(t *testing.T) {
	m := New(nil, app.Snapshot{
		Instances:  []domain.InstanceState{{Name: "corp-one"}, {Name: "corp-two"}},
		Workspaces: []config.Workspace{{Name: `Backend "infra"`}, {Name: "Backend Tools"}},
	}).(*model)
	press := func(key tea.KeyType) { m.Update(tea.KeyMsg{Type: key}) }

	m.prompt("filter", "team ins")
	press(tea.KeyTab)
	if m.input.Value() != "team instance:" {
		t.Fatalf("field completion: %q", m.input.Value())
	}
	press(tea.KeyDown)
	press(tea.KeyTab)
	if m.input.Value() != "team instance:corp-two" {
		t.Fatalf("value completion: %q", m.input.Value())
	}

	m.prompt("filter", "café workspace:Back local:true")
	m.input.SetCursor(len([]rune("café workspace:Back")))
	press(tea.KeyTab)
	if got := m.input.Value(); got != `café workspace:"Backend \"infra\"" local:true` {
		t.Fatalf("completion replaced text after the caret: %q", got)
	}
	press(tea.KeyEnter)
	if len(m.filter) != 3 || m.filter[1].value != `backend "infra"` || !m.filter[2].boolean {
		t.Fatalf("completed filter did not parse: %+v", m.filter)
	}

	m.prompt("command", "projects status:di")
	press(tea.KeyTab)
	if m.input.Value() != "projects status:dirty" {
		t.Fatalf("command arguments did not complete: %q", m.input.Value())
	}
	press(tea.KeyEnter)
	if m.view != "projects" || m.query != "status:dirty" {
		t.Fatal("completed command was not applied")
	}

	m.prompt("command", "workspace Back")
	press(tea.KeyDown)
	press(tea.KeyTab)
	press(tea.KeyEnter)
	if m.space != "Backend Tools" {
		t.Fatalf("space completion: %q", m.space)
	}
}

func TestCatalogWidthAndLabeledDetails(t *testing.T) {
	const project = "example-service"
	const root = "/workspace/GIT"
	const path = root + "/platform/acme/services/" + project
	row := domain.Row{
		Project: domain.Project{Key: domain.Key{Instance: "work", ProjectID: 1}, Path: project,
			NamespacePath: "deeply/nested/namespace/with-a-long-name/acme/services/" + project, Available: true},
		Assignment: &domain.Assignment{Workspace: "platform"},
		LocalPath:  path,
		Repo:       domain.Repository{Present: true, Git: domain.GitStatus{Upstream: "origin/main"}},
	}

	m := New(nil, app.Snapshot{Rows: []domain.Row{row}}).(*model)
	m.settings.ui.DefaultTree = false
	m.setTree(false)
	m.workspace = root
	m.Update(tea.WindowSizeMsg{Width: 124, Height: 30})
	lines := strings.Split(ansi.Strip(m.View()), "\n")
	g := m.geometry()
	if !strings.Contains(lines[0], "List") || ansi.StringWidth(lines[0]) != 124 ||
		!strings.Contains(lines[g.catalogHeight], "GitMate / Status") ||
		!strings.Contains(lines[g.catalogHeight], "Project") {
		t.Fatalf("expected a full-width catalog above both detail panels: %q, %q", lines[0], lines[g.catalogHeight])
	}
	for _, label := range []string{"Workspace root:", root, "Project: deeply/nested/", project, "Workspace: platform", "State: Synced", "Local path:"} {
		if !strings.Contains(strings.Join(lines, "\n"), label) {
			t.Errorf("missing sidebar label or value %q", label)
		}
	}
	cols := m.columns()
	base := projectColumnWidths(cols, 90)
	wide := projectColumnWidths(cols, 130)
	if wide[0]-base[0] != 40 || !slices.Equal(base[1:], wide[1:]) {
		t.Errorf("project width should take the extra workspace: %v vs %v", base, wide)
	}
	if got := compactProjectPath(row.NamespacePath, 32); !strings.HasSuffix(got, "/"+project) {
		t.Errorf("clipped project path lost the repository name: %q", got)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	body := ansi.Strip(m.View())
	if !strings.Contains(body, "Local path: "+path) || !strings.Contains(body, "State: Synced") {
		t.Fatalf("project details lack a labeled full path or status: %s", body)
	}
}

func TestProjectColumnsKeepStatusFlagsAndAlignment(t *testing.T) {
	makeRow := func(id int64, name, instance string) domain.Row {
		return domain.Row{
			Project: domain.Project{Key: domain.Key{Instance: instance, ProjectID: id}, Path: name,
				NamespacePath: "team/services/" + name, Available: true, Archived: true},
			Assignment: &domain.Assignment{Workspace: "platform"},
		}
	}
	m := New(nil, app.Snapshot{Rows: []domain.Row{makeRow(1, "api", "first"), makeRow(2, "選択", "second")}}).(*model)
	m.Update(tea.WindowSizeMsg{Width: 154, Height: 30})
	m.setTree(true)
	m.cursor = slices.IndexFunc(m.entries, func(e entry) bool { return e.row != nil && e.row.Instance == "second" })
	m.ensureVisible()
	var rows []string
	for _, line := range strings.Split(ansi.Strip(m.View()), "\n")[:m.geometry().catalogHeight] {
		if strings.Contains(line, "platform") && strings.Contains(line, "Remote · Archived") {
			rows = append(rows, line)
		}
	}
	if len(rows) != 2 {
		t.Fatalf("tree did not show both complete statuses: %v", rows)
	}
	if !strings.Contains(rows[1], "›") {
		t.Fatalf("expected the second row to be focused: %q", rows[1])
	}
	for _, field := range []string{"platform", "Remote · Archived"} {
		x0 := ansi.StringWidth(rows[0][:strings.Index(rows[0], field)])
		x1 := ansi.StringWidth(rows[1][:strings.Index(rows[1], field)])
		if x0 != x1 {
			t.Errorf("%s shifted between normal and selected rows: %d != %d", field, x0, x1)
		}
	}
	if got := compactProjectStatus("REMOTE · STALE · ARCHIVED", 18); got != "REMOTE · STALE +1" {
		t.Fatalf("expected complete flags and an overflow count: %q", got)
	}
}

func TestDashboardAtNarrowAndShortSizes(t *testing.T) {
	m := New(nil, app.Snapshot{}).(*model)
	for _, width := range []int{24, 50, 67, 68, 124, 154} {
		for _, height := range []int{9, 12, 16, 24, 30, 44} {
			m.Update(tea.WindowSizeMsg{Width: width, Height: height})
			g := m.geometry()
			lines := strings.Split(ansi.Strip(m.View()), "\n")
			if len(lines) != height {
				t.Fatalf("%dx%d rendered %d rows", width, height, len(lines))
			}
			for _, line := range lines {
				if size := ansi.StringWidth(line); size > width {
					t.Fatalf("%dx%d rendered a %d-column row", width, height, size)
				}
			}
			if g.dashboardHeight > 0 && !strings.Contains(lines[g.catalogHeight], "Status") {
				t.Fatalf("%dx%d: dashboard did not start below the catalog", width, height)
			}
		}
	}
}

func TestVisibilityFiltersCatalogAndKeepsHiddenProjectsReversible(t *testing.T) {
	manual := domain.Key{Instance: "gitlab", ProjectID: 1}
	archive := domain.Key{Instance: "gitlab", ProjectID: 2}
	state := app.Snapshot{Rows: []domain.Row{
		{Project: domain.Project{Key: manual, NamespacePath: "team/api", Available: true}},
		{Project: domain.Project{Key: archive, NamespacePath: "team/old-api", Available: true, Archived: true}},
	}}
	m := New(nil, state).(*model)
	m.settings.ui.DefaultTree = false
	m.setTree(false)
	m.selected[manual] = true
	applyVisibility := func(state workspace.Visibility) { m.Update(visibilityMsg{state: state}) }
	applyVisibility(workspace.Visibility{Revision: 1, HiddenProjects: map[domain.Key]bool{manual: true}})
	m.Update(snapshotMsg{state: state}) // This periodic read started before the hide command.
	if len(m.entries) != 1 || m.current().row.Key != archive || m.selected[manual] {
		t.Fatalf("hiding did not remove the project and its selection: %+v", m.entries)
	}

	applyVisibility(workspace.Visibility{
		Revision: 2, HiddenProjects: map[domain.Key]bool{manual: true}, HideArchived: true,
	})
	if len(m.entries) != 0 {
		t.Fatal("archived project remained visible")
	}
	m.command("gitlab")
	for _, e := range m.entries {
		if e.row != nil {
			t.Fatal("a hidden project remained visible in the tree")
		}
	}

	m.command("hidden")
	if len(m.entries) != 1 || m.current().row.Key != manual {
		t.Fatalf("hidden project is missing: %+v", m.entries)
	}
	m.selected[manual] = true
	if m.contextActions()[0] != (shortcut{"h", "unhide selected"}) {
		t.Fatal("missing shortcut to unhide the selection")
	}
	applyVisibility(workspace.Visibility{Revision: 3, HideArchived: true})
	m.command("projects")
	if len(m.entries) != 1 || m.current().row.Key != manual {
		t.Fatalf("unhiding the project affected the archive setting: %+v", m.entries)
	}
	applyVisibility(workspace.Visibility{Revision: 4})
	if len(m.entries) != 2 {
		t.Fatal("archived projects were not restored")
	}
}

func TestOnlyVisibleCopiesNeedPathLabels(t *testing.T) {
	remote := domain.Key{Instance: "lab", ProjectID: 10}
	copyRow := func(id int64, path string) domain.Row {
		return domain.Row{
			Project:   domain.Project{Key: domain.Key{Instance: "local", ProjectID: id}, NamespacePath: "team/api", Path: "api"},
			RemoteKey: remote, Multiple: true,
			Assignment: &domain.Assignment{Workspace: "dev", RelativePath: path},
			Repo:       domain.Repository{Present: true},
		}
	}
	a, b := copyRow(-1, "api"), copyRow(-2, "tools/api")
	for _, tree := range []bool{false, true} {
		m := New(nil, app.Snapshot{Rows: []domain.Row{a, b}, RowsVersion: 1}).(*model)
		m.settings.ui.DefaultTree = tree
		m.setTree(tree)
		check := func(count int) {
			t.Helper()
			seen := 0
			for _, e := range m.entries {
				if e.row == nil {
					continue
				}
				seen++
				want := "team/api"
				if tree {
					want = "api"
				}
				if count > 1 {
					want += " · dev/" + e.row.Assignment.RelativePath
				}
				if e.cells[0] != want {
					t.Fatalf("tree=%v: got %q, want %q", tree, e.cells[0], want)
				}
			}
			if seen != count {
				t.Fatalf("tree=%v: got %d projects, want %d", tree, seen, count)
			}
		}
		check(2)
		m.Update(visibilityMsg{state: workspace.Visibility{Revision: 1, HiddenProjects: map[domain.Key]bool{b.Key: true}}})
		check(1)
		if m.tabCounts["hidden"] != 1 || m.tabCounts["local"] != 1 {
			t.Fatal(m.tabCounts)
		}
		m.command("hidden")
		check(1)
		m.Update(visibilityMsg{state: workspace.Visibility{Revision: 2}})
		m.command("projects")
		check(2)
	}
}

func TestSpaceTogglesFilteredProjectsInCollapsedGroups(t *testing.T) {
	makeRow := func(instance string, id int64, remote, space, path string) domain.Row {
		return domain.Row{
			Project: domain.Project{Key: domain.Key{Instance: instance, ProjectID: id}, NamespacePath: remote,
				Available: true, Topics: []string{"selectable"}},
			Assignment: &domain.Assignment{Workspace: space, RelativePath: path},
		}
	}
	root := makeRow("a", 1, "team/api", "ops", "services/api")
	child := makeRow("a", 2, "team/nested/worker", "ops", "services/nested/worker")
	sibling := makeRow("a", 3, "team-backup/tools", "ops", "services-backup/tools")
	otherInstance := makeRow("b", 1, "team/api", "other", "services/api")
	archived := makeRow("a", 4, "team/nested/archived", "ops", "services/nested/archived")
	archived.Archived = true
	unmatched := makeRow("a", 5, "team/nested/unmatched", "ops", "services/nested/unmatched")
	unmatched.Topics = nil
	hidden := makeRow("a", 6, "team/nested/hidden", "ops", "services/nested/hidden")
	snapshot := app.Snapshot{
		Rows:       []domain.Row{root, child, sibling, otherInstance, archived, unmatched, hidden},
		Visibility: workspace.Visibility{HideArchived: true, HiddenProjects: map[domain.Key]bool{hidden.Key: true}},
	}

	for _, tc := range []struct{ view, group string }{
		{"gitlab", "gitlab/a/team"},
		{"workspace", "workspace/ops/services"},
	} {
		t.Run(tc.view, func(t *testing.T) {
			m := New(nil, snapshot).(*model)
			m.query = "selectable"
			m.filter, _ = parseFilter(m.query)
			m.collapsed[tc.group] = true
			m.setView(tc.view, "")
			index := slices.IndexFunc(m.entries, func(e entry) bool { return e.id == tc.group })
			if index < 0 {
				t.Fatal("group missing from the filtered tree")
			}
			m.cursor = index
			m.selected[root.Key] = true
			m.selected[sibling.Key] = true
			m.selectionChanged()
			if any, all := m.groupSelection(m.current()); !any || all {
				t.Fatal("expected a partially selected group")
			}
			m.Update(tea.KeyMsg{Type: tea.KeySpace})
			if len(m.selected) != 3 || !m.selected[root.Key] || !m.selected[child.Key] || !m.selected[sibling.Key] {
				t.Fatalf("group selection did not match exactly: %v", m.selected)
			}
			if m.current().id != tc.group || !m.collapsed[tc.group] {
				t.Fatal("selecting a collapsed group moved focus or expanded it")
			}
			if _, all := m.groupSelection(m.current()); !all {
				t.Fatal("expected the group to be fully selected")
			}

			m.Update(tea.KeyMsg{Type: tea.KeySpace})
			if len(m.selected) != 1 || !m.selected[sibling.Key] {
				t.Fatalf("deselecting the group should preserve the sibling selection: %v", m.selected)
			}
		})
	}
}

func TestPromptsUseSeparateFrameAndKeepInputVisible(t *testing.T) {
	m := New(nil, app.Snapshot{}).(*model)
	for _, tc := range []struct{ mode, title, prefix string }{
		{"command", "Command", ": "}, {"filter", "Filter", "/ "},
		{"new-space", "New workspace", "> "}, {"edit-workspace", "Edit workspace", "> "},
	} {
		m.Update(tea.WindowSizeMsg{Width: 90, Height: 26})
		m.prompt(tc.mode, strings.Repeat("x", 130)+"-end")
		m.Update(tea.WindowSizeMsg{Width: 34, Height: 12})
		g := m.geometry()
		view := strings.Split(ansi.Strip(m.View()), "\n")
		if len(view) != 12 {
			t.Fatalf("%s prompt changed terminal height: %d", tc.mode, len(view))
		}
		top := g.catalogHeight + g.dashboardHeight
		if !strings.HasPrefix(view[top], "╭ "+tc.title+" ") ||
			!strings.HasPrefix(view[top+1], "│ "+tc.prefix) ||
			!strings.Contains(view[top+1], "-end") || !strings.HasSuffix(view[top+1], "│") ||
			!strings.HasPrefix(view[top+2], "╰") {
			t.Fatalf("%s prompt does not enclose the visible input: %q", tc.mode, view[top:top+3])
		}
		for _, line := range view[top:] {
			if width := ansi.StringWidth(line); width != 34 {
				t.Fatalf("%s footer line is %d cells wide", tc.mode, width)
			}
		}
		if shortcuts := view[len(view)-1]; !strings.Contains(shortcuts, "Enter") || !strings.Contains(shortcuts, "? help") {
			t.Fatalf("%s footer lost input controls at narrow width: %q", tc.mode, shortcuts)
		}
		m.Update(tea.KeyMsg{Type: tea.KeyEsc})
		closed := strings.Split(ansi.Strip(m.View()), "\n")
		if m.geometry() != g || !strings.HasPrefix(closed[top], "╭ Command ") {
			t.Fatalf("%s prompt changed the layout or closed the command panel on Esc", tc.mode)
		}
	}
}

func TestCatalogPrunesEmptyGroupsAndCountsProjects(t *testing.T) {
	makeRow := func(instance, provider, path string, id int64) domain.Row {
		return domain.Row{Project: domain.Project{Key: domain.Key{Instance: instance, ProjectID: id},
			Provider: provider, NamespacePath: path, Available: true}}
	}
	api := makeRow("work", "GitLab", "team/api", 1)
	hidden := makeRow("work", "GitLab", "removed/archive", 2)
	other := makeRow("work", "GitLab", "tools/runner", 3)
	github := makeRow("github", "GitHub", "organization/service", 1)
	state := app.Snapshot{
		Rows:       []domain.Row{api, hidden, other, github},
		Groups:     []domain.Group{{Instance: "work", FullPath: "empty"}},
		Visibility: workspace.Visibility{HiddenProjects: map[domain.Key]bool{hidden.Key: true}},
	}
	m := New(nil, state).(*model)
	m.command("gitlab api")
	m.collapsed["gitlab/work/team"] = true
	m.rebuild()
	display := ansi.Strip(m.View())
	if !strings.Contains(display, "1 / 3 projects") || m.projectCount != 1 || m.projectTotal != 3 {
		t.Fatalf("wrong project count after collapsing and filtering: %d/%d", m.projectCount, m.projectTotal)
	}
	for _, e := range m.entries {
		switch e.id {
		case "gitlab/work/empty", "gitlab/work/removed", "gitlab/work/tools", "gitlab/github":
			t.Fatalf("unexpected empty or unrelated group: %s", e.id)
		}
	}
	m.query, m.filter = "", nil
	m.command("github")
	if m.projectCount != 1 || m.projectTotal != 1 || !strings.Contains(m.View(), "organization") {
		t.Fatal("GitHub tree did not show the organization and its project")
	}
	if strings.Contains(ansi.Strip(m.View()), " │ ") &&
		strings.Contains(strings.Split(ansi.Strip(m.View()), "\n")[1], " │ ") {
		t.Fatal("catalog columns still have a vertical separator")
	}
}

func TestLiveFilterSelectionAndHistory(t *testing.T) {
	api := domain.Row{Project: domain.Project{Key: domain.Key{Instance: "a", ProjectID: 1}, NamespacePath: "team/api", Available: true}}
	runner := domain.Row{Project: domain.Project{Key: domain.Key{Instance: "b", ProjectID: 2}, NamespacePath: "tools/runner", Provider: "GitHub", Available: true},
		Repo: domain.Repository{Present: true, Git: domain.GitStatus{Branch: "main"}}, LocalPath: "/workspace/tools/runner"}
	state := app.Snapshot{Rows: []domain.Row{api, runner}}
	m := New(nil, state).(*model)
	m.settings.ui.DefaultTree = false
	m.setTree(false)
	m.settings.dir = t.TempDir()
	typeText := func(text string) { m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)}) }
	press := func(key tea.KeyType) { m.Update(tea.KeyMsg{Type: key}) }
	press(tea.KeySpace)
	m.command("gitlab")
	typeText("z")
	m.Update(foldMsg(m.foldGeneration))
	if len(m.entries) != 1 {
		t.Fatal("expected folded tree")
	}
	typeText("/")
	typeText("api")
	if m.current().row == nil || m.current().row.Key != api.Key {
		t.Fatal("no live tree result")
	}
	press(tea.KeyEsc)
	if len(m.entries) != 1 || m.query != "" {
		t.Fatal("search cancellation lost collapsed groups")
	}
	typeText("Z")
	m.Update(tea.KeyMsg{Type: tea.KeyRight, Alt: true})
	if m.current().id != "gitlab/a/team" {
		t.Fatal("right should select first child")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyLeft, Alt: true})
	m.Update(tea.KeyMsg{Type: tea.KeyLeft, Alt: true})
	if m.current().id != "gitlab/a" {
		t.Fatal("left should select parent")
	}
	m.command("projects")
	typeText("/")
	query := "~rnr provider:github !archived:true branch:main path:workspace"
	typeText(query)
	if m.current().row == nil || m.current().row.Key != runner.Key || m.projectCount != 1 {
		t.Fatal("live search failed")
	}
	lines := strings.Split(ansi.Strip(m.View()), "\n")
	if !strings.Contains(lines[0], "1 selected · 1 outside view") || strings.Contains(lines[len(lines)-1], "hide") {
		t.Fatalf("filter context: %q", lines)
	}
	press(tea.KeyEnter)
	typeText("h")
	if m.dialog == nil || !strings.Contains(strings.Join(m.dialog.lines, " "), "team/api") {
		t.Fatal("offscreen target skipped review")
	}
	press(tea.KeyEsc)
	m.command("selected")
	if m.projectCount != 1 || m.current().row.Key != api.Key {
		t.Fatal("selected view lost a filtered target")
	}
	press(tea.KeyEsc)
	if len(m.entries) != 0 || len(m.selected) != 0 {
		t.Fatal("Esc should clear selection")
	}
	if err := m.SaveState(); err != nil {
		t.Fatal(err)
	}
	restored := NewWithSettings(nil, state, m.settings).(*model)
	if !restored.collapsed["gitlab/a/team"] {
		t.Fatal("lost tree state on restart")
	}
	restored.prompt("filter", "")
	restored.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	if restored.query != query {
		t.Fatal("lost saved history")
	}
	restored.Update(tea.KeyMsg{Type: tea.KeyCtrlN})
	if restored.query != "" {
		t.Fatal("lost original search draft")
	}
}

func TestQueueDialogFollowsOperationID(t *testing.T) {
	op := domain.Operation{ID: 91, Kind: "discovery", Key: domain.Key{Instance: "one"}, Status: domain.Running, Progress: "Page 1"}
	m := New(nil, app.Snapshot{Operations: []domain.Operation{op}}).(*model)
	m.command("queue")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	op.Status, op.Progress = domain.Success, ""
	m.Update(snapshotMsg{state: app.Snapshot{Operations: []domain.Operation{{ID: 92, Kind: "fetch", Status: domain.Running}, op}}})
	details := strings.Join(m.dialogLines(), " ")
	if !strings.Contains(details, "Success") || strings.Contains(details, "Page 1") || strings.Contains(details, "/0") {
		t.Fatal(details)
	}
}

func TestPanelFocusAndZoomSizes(t *testing.T) {
	m := New(nil, app.Snapshot{}).(*model)
	for _, width := range []int{24, 52, 80, 120, 210} {
		for _, height := range []int{9, 14, 24, 40} {
			m.Update(tea.WindowSizeMsg{Width: width, Height: height})
			for _, key := range "2+j+3+k+1--" {
				m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
				lines := strings.Split(ansi.Strip(m.View()), "\n")
				if len(lines) != height {
					t.Fatalf("%dx%d %c: %d rows", width, height, key, len(lines))
				}
				for _, line := range lines {
					if ansi.StringWidth(line) != width {
						t.Fatalf("%dx%d %c: %q", width, height, key, line)
					}
				}
			}
		}
	}
}
