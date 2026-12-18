package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"gitmate/internal/config"
	"gitmate/internal/domain"
	"gitmate/internal/scheduler"
)

func (m model) dashboard(width, height int) []string {
	panels := m.bottomPanels()
	lines := m.dashboardPanel(panels[0])
	for _, number := range panels[1:] {
		right := m.dashboardPanel(number)
		for i := range lines {
			lines[i] += m.settings.palette.body.Render(" ") + right[i]
		}
	}
	return lines
}

func (m model) dashboardPanel(number int) []string {
	width, height := m.panelSize(number)
	title, lines := m.panelContent(number, width, height)
	if number == 4 {
		m.panelOffset = 0
	} else if number == 3 {
		lines = m.dashboardBody(lines, width)
	}
	return m.panel(number, m.tr(title), lines, width, height)
}

func (m model) panelContent(number, width, height int) (string, []string) {
	if number == 4 {
		return m.progressTitle(width), m.progressLines(width, height-2)
	}
	if number == 2 {
		budget := height - 2
		if m.focus == 2 {
			budget = len(m.snapshot.Operations) + len(m.snapshot.Instances) + 12
		}
		title := "GItmate / Status"
		if width < 28 {
			title = "Status"
		}
		return title, m.statusLines(width, budget)
	}
	title, context := m.contextSummary()
	if title == "Project" && len(context) >= 4 {
		combined := context[1] + "   " + context[2]
		if ansi.StringWidth(clean(combined)) <= width-4 {
			context = append([]string{context[0], combined}, context[3:]...)
		}
	}
	if title == "Project" && len(context) > 1 {
		last := len(context) - 1
		if strings.HasPrefix(context[last], m.tr("Source")+": ") {
			combined := context[0] + "   " + context[last]
			if ansi.StringWidth(clean(combined)) <= width-4 {
				context[0] = combined
				context = context[:last]
			}
		}
	}
	var lines []string
	for _, field := range context {
		field = clean(field)
		available := width - 4
		if label, value, ok := strings.Cut(field, ": "); ok && strings.HasPrefix(value, "/") && ansi.StringWidth(field) > available {
			lines = append(lines, label+":")
			field = value
		}
		lines = append(lines, strings.Split(ansi.Wrap(field, available, "/"), "\n")...)
	}
	return title, lines
}

func (m model) dashboardBody(lines []string, width int) []string {
	p := m.settings.palette
	result := make([]string, 0, len(lines))
	for _, line := range lines {
		style := p.body
		switch {
		case strings.HasPrefix(line, "✓ "):
			style = p.highlight
		case strings.HasPrefix(line, "! "):
			style = p.failure
		case strings.HasPrefix(line, "Running: "), strings.HasPrefix(line, m.spinner()+" "):
			style = p.running.Bold(true)
		}
		// A wide panel may pack two labeled fields on the same line.
		line = clipped(clean(line), width-4)
		var rendered strings.Builder
		rendered.WriteString(p.body.Render(" "))
		for i, field := range strings.Split(line, "   ") {
			if i > 0 {
				rendered.WriteString(p.body.Render("   "))
			}
			label, value, ok := strings.Cut(field, ": ")
			if !ok && strings.HasSuffix(field, ":") {
				rendered.WriteString(p.dashboardLabel.Render(field))
				continue
			}
			if !ok || strings.HasPrefix(field, "! ") {
				rendered.WriteString(style.Render(field))
				continue
			}
			valueStyle := style
			if label == m.tr("State") {
				if r := m.current().row; r != nil {
					valueStyle = p.statusStyle(projectStatus(*r), style)
				}
			}
			rendered.WriteString(p.dashboardLabel.Render(label + ": "))
			rendered.WriteString(valueStyle.Render(value))
		}
		result = append(result, rendered.String()+p.body.Render(strings.Repeat(" ", max(1, width-3-ansi.StringWidth(line)))))
	}
	return result
}

func (m model) discovering() bool { return m.snapshot.Metrics[scheduler.API].Busy() }

func (m model) scanning() bool { return m.snapshot.LocalScan.Total > 0 || m.discovering() }

// Draw the completed part in half-cell steps. The counter keeps its width
// as the number of checked paths gains digits.
func (m model) localScanBar(cells int) string {
	p, scan := m.settings.palette, m.snapshot.LocalScan
	steps := 2 * cells * scan.Completed / scan.Total
	fill := strings.Repeat("━", steps/2)
	if steps%2 != 0 {
		fill += "╾"
	}
	return p.highlight.Render(fill) + p.dashboardLabel.Faint(true).Render(strings.Repeat("─", cells-(steps+1)/2))
}

// Move the marker one cell per tick when there is no reliable total.
func (m model) movingBar(cells int) string {
	p := m.settings.palette
	marker := "╼" + strings.Repeat("━", min(3, cells-3)) + "╾"
	travel := cells - ansi.StringWidth(marker)
	phase := m.frame % (2 * travel)
	left := min(phase, 2*travel-phase)
	track := p.dashboardLabel.Faint(true)
	return track.Render(strings.Repeat("─", left)) + p.running.Render(marker) + track.Render(strings.Repeat("─", travel-left))
}

func (m model) scanLines(width int) []string {
	p, scan := m.settings.palette, m.snapshot.LocalScan
	type indicator struct {
		label, counter string
	}
	var bars []indicator
	if scan.Startup && scan.Total > 0 {
		total := fmt.Sprint(scan.Total)
		counter := p.highlight.Render(fmt.Sprintf("%*d", len(total), scan.Completed)) +
			p.dashboardLabel.Render("/") + p.body.Render(total)
		bars = append(bars, indicator{m.tr("Local scan"), counter})
	}
	if m.discovering() {
		bars = append(bars, indicator{label: m.tr("Discovery")})
	}
	if len(bars) == 0 {
		return nil
	}

	// Group indicators on wide panels and align the labels on stacked rows.
	const gap = "   "
	available := width - 4 // borders and gutters
	labelWidth := 0
	for _, bar := range bars {
		labelWidth = max(labelWidth, ansi.StringWidth(bar.label))
	}
	var lines []string
	for len(bars) > 0 {
		counterWidth := 0
		if bars[0].counter != "" {
			counterWidth = ansi.StringWidth(bars[0].counter) + 2
		}
		n := len(bars)
		cellsFor := func(count int) int {
			return (available-counterWidth-(count-1)*len(gap))/count - labelWidth - 2
		}
		for n > 1 && cellsFor(n) < 12 {
			n--
		}
		cells := min(32, cellsFor(n))
		var parts []string
		for _, bar := range bars[:n] {
			label := p.dashboardLabel.Render(pad(bar.label, labelWidth) + "  ")
			switch {
			case bar.counter != "" && cells < 3:
				short := clipped(bar.label, available-ansi.StringWidth(bar.counter)-1)
				parts = append(parts, p.dashboardLabel.Render(short+" ")+bar.counter)
			case bar.counter != "":
				parts = append(parts, label+m.localScanBar(cells)+"  "+bar.counter)
			default:
				parts = append(parts, label+m.movingBar(max(3, cells)))
			}
		}
		lines = append(lines, " "+strings.Join(parts, gap))
		bars = bars[n:]
	}
	return lines
}

func (m model) statusLines(width, budget int) []string {
	if budget <= 0 {
		return nil
	}
	instances, active := m.discoverySources()
	scans := m.scanLines(width)
	// Reserve the scan bars and as many source rows as fit. The workspace
	// path is the final summary line, immediately above the scan bars.
	room := budget - len(scans)
	if len(instances) > 0 {
		room = max(min(1, room-1), room-len(instances))
	}
	var lines []string
	if room > 0 {
		base := m.statusSummary(width, room)
		if len(base) > room && len(scans) > 0 && m.workspace != "" {
			base[room-1] = base[len(base)-1]
		}
		lines = m.dashboardBody(base[:min(room, len(base))], width)
	}
	lines = append(lines, scans[:min(len(scans), budget)]...)
	if len(lines) < budget && len(instances) > 0 {
		lines = append(lines, m.sourceTable(instances, active, width, budget-len(lines))...)
	}
	return lines
}

// Merge each active Discovery into its source, including the first sync before
// the store has a corresponding instance record.
func (m model) discoverySources() ([]domain.InstanceState, map[string]domain.Operation) {
	instances := m.snapshot.Instances
	active := make(map[string]domain.Operation)
	for _, op := range m.activeOperations() {
		if op.Kind != "discovery" {
			continue
		}
		if _, ok := active[op.Instance]; ok {
			continue
		}
		active[op.Instance] = op
		if !slices.ContainsFunc(instances, func(i domain.InstanceState) bool { return i.Name == op.Instance }) {
			instances = append(slices.Clip(instances), domain.InstanceState{Name: op.Instance})
		}
	}
	return instances, active
}

func (m model) sourceTable(instances []domain.InstanceState, active map[string]domain.Operation, width, budget int) []string {
	if budget < len(instances) && len(active) > 0 {
		// Keep active sources visible when some rows would fall below the panel.
		instances = slices.Clone(instances)
		priority := func(inst domain.InstanceState) int {
			switch active[inst.Name].Status {
			case domain.Running:
				return 0
			case domain.Pending:
				return 1
			default:
				return 2
			}
		}
		slices.SortStableFunc(instances, func(a, b domain.InstanceState) int { return priority(a) - priority(b) })
	}
	type sourceRow struct {
		name, state, details string
		style                lipgloss.Style
		running              *domain.Operation
	}
	p := m.settings.palette
	rows := make([]sourceRow, 0, min(budget, len(instances)))
	var nameWidth, stateWidth int
	for _, inst := range instances {
		if len(rows) >= budget {
			break
		}
		row := sourceRow{clean(inst.Name), m.tr(instanceLabel(inst.Status)), m.age(inst.LastSuccess), p.body, nil}
		switch inst.Status {
		case "ONLINE":
			row.style = p.highlight.Bold(false)
		case "OFFLINE", "NO TOKEN":
			row.style = p.failure
		case "SYNCING":
			row.style = p.running
		}
		if op, ok := active[inst.Name]; ok {
			row.state, row.style = m.tr("Discovery"), p.running
			row.details = m.tr("queued")
			if op.Status == domain.Running {
				row.state = m.spinner() + " " + row.state
				row.running = &op
			}
		}
		nameWidth = max(nameWidth, ansi.StringWidth(row.name))
		stateWidth = max(stateWidth, ansi.StringWidth(row.state))
		rows = append(rows, row)
	}
	// Reserve room for the timestamp even with a long source name or error.
	space := width - 6
	nameWidth = min(nameWidth, max(4, space/3))
	stateWidth = min(stateWidth, max(5, space-nameWidth-min(12, space/3)))
	detailWidth := max(1, space-nameWidth-stateWidth)
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		if op := r.running; op != nil {
			if ansi.StringWidth(r.state) > stateWidth {
				r.state = m.spinner() + " " + m.tr("Sync")
			}
			switch op.Progress {
			case "", "Waiting for an API worker":
				r.details = m.tr("Running")
				if !op.Started.IsZero() {
					r.details = max(0, time.Since(op.Started).Truncate(time.Second)).String()
				}
			default:
				r.details = m.progressTextWidth(op.Progress, detailWidth)
			}
		}
		lines = append(lines, p.body.Bold(true).Render(" "+pad(r.name, nameWidth)+" ")+
			r.style.Render(pad(r.state, stateWidth))+p.body.Render(" "+pad(r.details, detailWidth)))
	}
	return lines
}

func (m model) statusSummary(width, budget int) []string {
	type stateCounts struct{ online, syncing, total int }
	providers := map[string]stateCounts{}
	for _, inst := range m.snapshot.Instances {
		provider := inst.Provider
		if provider == "" {
			provider = config.GitLabProvider
		}
		counts := providers[provider]
		counts.total++
		switch inst.Status {
		case "ONLINE":
			counts.online++
		case "SYNCING":
			counts.syncing++
		}
		providers[provider] = counts
	}
	api := m.snapshot.Metrics[scheduler.API]
	var sources, compact []string
	for _, provider := range []string{config.GitLabProvider, config.GitHubProvider} {
		c := providers[provider]
		if c.total == 0 {
			continue
		}
		line := m.trf("%s: %d of %d online", provider, c.online, c.total)
		if c.syncing > 0 {
			line += m.trf(" · syncing %d", c.syncing)
		}
		sources = append(sources, line)
		compact = append(compact, fmt.Sprintf("%s %d/%d", provider, c.online, c.total))
	}
	if len(sources) == 0 {
		sources = append(sources, m.tr("No repository sources configured"))
	}
	apiLine := m.trf("API: %d of %d workers busy", api.Active, api.Limit)
	if api.Limit == 0 {
		apiLine = m.tr("API: idle")
	}
	if width < 44 {
		apiLine = m.trf("API: %d/%d busy", api.Active, api.Limit)
		if api.Limit == 0 {
			apiLine = m.tr("API: idle")
		}
	}
	if len(sources) > 1 && len(sources)+1 >= budget {
		summary := strings.Join(compact, " · ")
		if line := m.tr("Online sources") + ": " + summary; ansi.StringWidth(line) <= width-4 {
			summary = line
		}
		sources = []string{summary}
	}
	if budget <= 2 && len(sources) == 1 && api.Limit > 0 && ansi.StringWidth(sources[0]+apiLine)+3 > width-4 {
		apiLine = m.trf("API: %d/%d busy", api.Active, api.Limit)
	}
	lines := append(sources, apiLine)
	if combined := lines[0] + "   " + lines[1]; ansi.StringWidth(combined) <= width-4 {
		lines = append([]string{combined}, lines[2:]...)
	}
	if m.workspace != "" {
		lines = append(lines, m.tr("Workspace root")+": "+m.workspace)
	}
	return lines
}

func (m model) activeOperations() []domain.Operation {
	var running, pending []domain.Operation
	for _, op := range m.snapshot.Operations {
		switch op.Status {
		case domain.Running:
			running = append(running, op)
		case domain.Pending:
			pending = append(pending, op)
		}
	}
	return append(running, pending...)
}

func (m model) operationLine(op domain.Operation) string {
	name := m.tr(operationName(op.Kind))
	target := op.Instance
	if op.ProjectID > 0 {
		if row := m.row(op.Key); row != nil {
			path := row.NamespacePath
			target = path[strings.LastIndex(path, "/")+1:]
		} else {
			target = op.Key.String()
		}
	}
	var status string
	if op.Status == domain.Pending {
		status = m.tr("queued")
	}
	if op.Status == domain.Running {
		name = m.spinner() + " " + name
		if !op.Started.IsZero() {
			status = max(0, time.Since(op.Started).Truncate(time.Second)).String()
		}
	}
	if op.Status == domain.Running && op.Progress != "" {
		status += " · " + m.progressText(progressBar(op.Progress))
	}
	return strings.TrimSpace(name+" "+target) + " " + status
}

func (m model) age(at time.Time) string {
	if at.IsZero() || at.UnixMilli() < 0 {
		return "—"
	}
	elapsed := max(time.Duration(0), time.Since(at))
	switch {
	case elapsed < time.Minute:
		return m.tr("just now")
	case elapsed < time.Hour:
		return m.trf("%dm ago", int(elapsed.Minutes()))
	case elapsed < 24*time.Hour:
		return m.trf("%dh ago", int(elapsed.Hours()))
	default:
		return stamp(at)
	}
}

func instanceLabel(status string) string {
	switch status {
	case "ONLINE":
		return "online"
	case "SYNCING":
		return "syncing"
	case "CACHED":
		return "cached"
	case "OFFLINE":
		return "connection error"
	case "NO TOKEN":
		return "no token"
	default:
		return status
	}
}

func (m model) contextSummary() (string, []string) {
	if hasProjects(m.view) && len(m.selected) > 1 {
		return "Selection", m.selectionLines()
	}
	active := m.current()
	switch {
	case active.row != nil:
		r := active.row
		category := r.Category()
		if category == "" {
			category = m.tr("Uncategorized")
		}
		name := r.NamespacePath
		if name == "" {
			name = r.Path
		}
		if name == "" {
			name = r.Key.String()
		}
		localPath := r.LocalPath
		if localPath == "" {
			localPath = "—"
		}
		lines := []string{m.tr("Project") + ": " + name, m.tr("State") + ": " + m.stateLabel(projectStatus(*r)), m.tr("Category") + ": " + category, m.tr("Local path") + ": " + localPath}
		if r.Repo.Git.Branch != "" {
			line := m.tr("Branch") + ": " + r.Repo.Git.Branch
			if r.Repo.Git.Upstream != "" {
				line += " → " + r.Repo.Git.Upstream
			}
			lines = append(lines, line)
		}
		if r.Repo.Present {
			git := r.Repo.Git
			lines = append(lines, m.trf("Changes: %d tracked · %d untracked", git.Changed, git.Untracked), m.tr("Last fetch")+": "+m.age(r.Repo.LastFetch))
		}
		lines = append(lines, m.tr("Source")+": "+r.Instance)
		return "Project", lines
	case active.tree:
		return "Group", m.groupLines(active)
	case active.category != "":
		return "Category", []string{active.category, m.tr("Projects") + ": " + active.cells[1] + " · " + m.tr("Local") + ": " + active.cells[2]}
	case active.operation > 0:
		for _, op := range m.snapshot.Operations {
			if op.ID == active.operation {
				return "Operation", []string{m.operationLine(op), m.stateLabel(titleCase(string(op.Status))), op.Error}
			}
		}
	case m.view == "instances" && len(active.cells) > 0:
		return "Instance", []string{active.cells[0] + " · " + m.tr(instanceLabel(active.cells[1])), active.cells[3], active.cells[4]}
	case active.command != "":
		return "Command", active.cells
	}
	return "Context", []string{m.tr("Select a row in the catalog")}
}
