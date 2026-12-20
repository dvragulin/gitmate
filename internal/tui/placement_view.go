package tui

import (
	"fmt"
	"slices"
	"strings"

	"gitmate/internal/app"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type pathLine struct {
	guide, name string
	item        *app.Destination
	leaf        bool
}

type pathNode struct {
	folders map[string]*pathNode
	leaves  []pathLine
	first   *app.Destination
}

func (n *pathNode) add(item *app.Destination) {
	a := item.Change.After
	parts := strings.Split(a.RelativePath, "/")
	for _, part := range append([]string{a.WorkspacePath}, parts[:len(parts)-1]...) {
		if n.folders == nil {
			n.folders = map[string]*pathNode{}
		}
		if n.folders[part] == nil {
			n.folders[part] = &pathNode{first: item}
		}
		n = n.folders[part]
	}
	n.leaves = append(n.leaves, pathLine{name: parts[len(parts)-1], item: item, leaf: true})
}

func (n *pathNode) flatten(out *[]pathLine, indent string, root bool) {
	branch := func(last bool) (string, string) {
		if root {
			return "", ""
		}
		if last {
			return indent + "└─ ", indent + "   "
		}
		return indent + "├─ ", indent + "│  "
	}
	for i, name := range sortedKeys(n.folders) {
		child := n.folders[name]
		guide, next := branch(i == len(n.folders)-1 && len(n.leaves) == 0)
		*out = append(*out, pathLine{guide: guide, name: name, item: child.first})
		child.flatten(out, next, false)
	}
	slices.SortStableFunc(n.leaves, func(x, y pathLine) int { return strings.Compare(x.name, y.name) })
	for i, l := range n.leaves {
		l.guide, _ = branch(i == len(n.leaves)-1)
		*out = append(*out, l)
	}
}

func (d *placementDialog) setReview(review app.PlacementReview) {
	d.review = review
	d.tree, d.conflicts, d.skipped = nil, nil, nil
	d.ready = 0
	var root pathNode
	for i := range review.Items {
		item := &review.Items[i]
		line := pathLine{name: item.Project, item: item, leaf: true}
		if item.Skip != "" {
			d.skipped = append(d.skipped, line)
			continue
		}
		if item.Conflict != "" {
			d.conflicts = append(d.conflicts, line)
		} else {
			d.ready++
		}
		if item.Change.To != "" {
			root.add(item)
		}
	}
	root.flatten(&d.tree, "", true)
	d.index = max(0, min(d.index, len(d.lines())-1))
}

func (d *placementDialog) lines() []pathLine {
	switch d.tab {
	case 1:
		return d.conflicts
	case 2:
		return d.skipped
	}
	return d.tree
}

type placementLayout struct {
	width, height, cols, previewH, content, details int
	wide                                            bool
}

func (m model) placementLayout() placementLayout {
	d := m.dialog.placement
	w := min(128, m.width-6)
	if m.width < 48 {
		w = m.width - 2
	}
	h := m.height - footerHeight
	if w >= 86 && h > 18 {
		target := max(17, min(29, 12+len(d.roots)+len(d.prefixes)+min(len(m.dialog.keys), 10)))
		h = min(target, h-2)
	} else {
		h = min(30, h)
	}
	g := placementLayout{width: w, height: h, wide: w >= 86, cols: w - 2}
	if h >= 12 {
		g.details = 2
	}
	if h >= 19 && g.wide {
		g.details = 3
	}
	g.content = h - 4 - g.details
	g.previewH = g.content
	if g.content < 3 {
		g.wide = false
	}
	if g.wide {
		g.cols = min(43, (w-3)*2/5)
	} else {
		g.previewH = max(1, g.content/2)
	}
	return g
}

type placementHit struct{ x, y, w, focus, index int }

const (
	hitTab  = 4
	hitKeep = 5
)

type placementHitFunc func(x, y, width, focus, index int)

func (m model) placementBorder(focus int) lipgloss.Style {
	if m.dialog.placement.focus == focus {
		return m.settings.palette.highlight
	}
	return m.settings.palette.border
}

func (m model) placementControls(g placementLayout, hit placementHitFunc) []string {
	d, p := m.dialog.placement, m.settings.palette
	radio := func(label string, on bool, f, width int) string {
		icon, style := "○ ", p.body
		if on {
			icon, style = "● ", p.accent
			if d.focus == f {
				style = p.cursor.Bold(true)
			}
		}
		return style.Render(pad(" "+icon+label, width))
	}
	leftH := g.content
	if !g.wide {
		leftH -= g.previewH
	}
	w := g.cols
	workspaceH := min(7, len(d.roots)+2, max(1, leftH-6))
	if len(d.roots) == 1 || workspaceH < 3 {
		workspaceH = 1
	}
	if leftH == 0 {
		return nil
	}
	var controls []string
	ri := d.rootIndex()
	rootLabel := func(i int) string {
		r := d.roots[i]
		name := r.Name
		if r.Default {
			name += " ★"
		}
		if i == ri && d.review.Free >= 0 && len(d.review.Items) > 0 {
			name += "  " + m.trf("%s free", diskSize(d.review.Free))
		}
		return name
	}
	if leftH == 1 && d.focus != focusWorkspace {
		workspaceH = 0
	}
	if workspaceH == 1 {
		controls = append(controls, m.placementBorder(focusWorkspace).Render(pad(" "+m.tr("Workspace")+": "+rootLabel(ri), w)))
		hit(0, 0, w, focusWorkspace, ri)
	} else if workspaceH > 1 {
		var lines []string
		start := max(0, ri-workspaceH+3)
		for i := start; i < min(start+workspaceH-2, len(d.roots)); i++ {
			hit(0, len(lines)+1, w, focusWorkspace, i)
			lines = append(lines, radio(rootLabel(i), i == ri, focusWorkspace, w-2))
		}
		controls = renderPanel(" "+m.tr("Workspace")+" ", " n + ", lines, w, workspaceH, m.placementBorder(focusWorkspace), p.body)
	}
	if d.assigned && leftH-len(controls) > 3 {
		label := "[ ] "
		if d.options.KeepAssigned {
			label = "[✓] "
		}
		hit(0, len(controls), w, hitKeep, 0)
		controls = append(controls, p.warning.Render(pad(" "+label+m.tr("Keep assigned paths")+"  K", w)))
	}
	pathH := leftH - len(controls)
	labels := []string{m.tr("Full repository path"), m.tr("Custom path")}
	if d.canKeep {
		labels = append([]string{m.tr("Keep relative path")}, labels...)
	}
	if d.options.Path != "" {
		labels[d.customIndex()] += " · " + d.options.Path
	}
	labels = append(labels, d.prefixes...)
	if pathH >= 3 {
		room := pathH - 2
		start := max(0, d.choice-room+1)
		var lines []string
		for i := start; i < len(labels) && len(lines) < room; i++ {
			label := labels[i]
			if i > d.customIndex() {
				if i == d.customIndex()+1 && len(labels)-start < room {
					lines = append(lines, p.header.Render(" "+m.tr("Remove path prefix")))
				}
				label = "− " + label
			}
			hit(0, len(controls)+1+len(lines), w, focusPath, i)
			lines = append(lines, radio(label, i == d.choice, focusPath, w-2))
		}
		controls = append(controls, renderPanel(" "+m.tr("Local path")+" ", " e ", lines, w, pathH, m.placementBorder(focusPath), p.body)...)
	} else if pathH > 0 {
		hit(0, len(controls), w, focusPath, d.choice)
		controls = append(controls, radio(labels[d.choice], true, focusPath, w))
	}
	for len(controls) < leftH {
		controls = append(controls, strings.Repeat(" ", w))
	}
	return controls
}

func (m model) placementPreview(g placementLayout, hit placementHitFunc) []string {
	d, p := m.dialog.placement, m.settings.palette
	inner, w, leftH := g.width-2, g.cols, g.content-g.previewH
	px, py, pw := 0, leftH, inner
	if g.wide {
		px, py, pw = w+1, 0, inner-w-1
	}
	lines := d.lines()
	var preview []string
	tabs := ""
	counts := []int{d.ready + len(d.conflicts), len(d.conflicts), len(d.skipped)}
	names := []string{m.tr("Preview"), m.tr("Conflicts"), m.tr("Skipped")}
	for i, label := range names {
		if pw < 48 && i != d.tab {
			continue
		}
		style := p.menu
		if i == d.tab {
			style = p.highlight
			label = "● " + label
		}
		segment := fmt.Sprintf(" %s %d ", label, counts[i])
		hit(px+1+ansi.StringWidth(tabs), py, ansi.StringWidth(segment), hitTab, i)
		tabs += style.Render(segment)
	}
	room := max(1, g.previewH-2)
	start := max(0, min(len(lines)-room, d.index-room/2))
	// In a short preview, keep the first destination visible even for deep paths.
	if d.tab == 0 && d.index == 0 && d.focus != focusPreview && len(lines) > room {
		if i := slices.IndexFunc(lines, func(l pathLine) bool { return l.leaf }); i >= room {
			start = i - room + 1
		}
	}
	for i := start; i < min(len(lines), start+room); i++ {
		line := lines[i]
		style := p.body
		name := line.name
		if line.leaf {
			style = p.accent
			switch {
			case line.item.Skip != "":
				style = p.menu
				name = "– " + name
			case line.item.Conflict != "":
				style = p.failure
				name = "× " + name
			case line.item.Kept:
				style = p.warning
				name = "= " + name
			default:
				name = "✓ " + name
			}
			if d.tab != 0 {
				why := line.item.Skip + line.item.Conflict
				name = compactProjectPath(name, max(8, pw/2-3)) + "  ·  " + m.tr(why)
			}
		}
		guide := line.guide
		if ansi.StringWidth(guide+name) > pw-3 {
			guide = clipped(guide, max(0, pw-3-ansi.StringWidth(name)))
			name = compactProjectPath(name, pw-3-ansi.StringWidth(guide))
		}
		shown := guide + name
		if i == d.index && d.focus == focusPreview {
			style = style.Background(p.cursor.GetBackground()).Bold(true)
		}
		hit(px, py+1+len(preview), pw, focusPreview, i)
		preview = append(preview, style.Render(pad(" "+shown, pw-2)))
	}
	if len(preview) == 0 {
		label := m.tr("No entries")
		if d.checking {
			label = m.tr("Checking paths")
		} else if d.tab == 0 && len(d.conflicts) > 0 {
			label = m.tr(d.conflicts[0].item.Conflict)
		} else if d.tab == 0 && len(d.skipped) > 0 {
			label = m.tr(d.skipped[0].item.Skip)
		}
		preview = []string{p.menu.Render(" " + clean(label))}
	}
	if g.previewH >= 3 {
		preview = renderPanel(tabs, "", preview, pw, g.previewH, m.placementBorder(focusPreview), p.body)
		m.scrollbar(preview, 1, room, len(lines), start)
	} else {
		if g.previewH == 2 {
			preview = append([]string{clipped(tabs, pw)}, preview...)
		}
	}
	return preview
}

func (m model) placementDetails(g placementLayout, body []string) []string {
	d, p := m.dialog.placement, m.settings.palette
	inner, lines := g.width-2, d.lines()
	var details []string
	if len(lines) > 0 {
		item := lines[d.index].item
		from := item.Project
		if item.Change.From != "" && !d.options.Clone {
			from = item.Change.From
		}
		details = append(details, p.menu.Render("   "+clean(compactProjectPath(from, inner-4))))
		if item.Change.To != "" {
			details = append(details, p.body.Render(" → "+clean(compactProjectPath(item.Change.To, inner-4))))
		}
		if why := item.Conflict + item.Skip; why != "" {
			details = append(details, p.warning.Render("   "+clean(m.tr(why))))
		}
	}
	if d.edit != "" {
		label := m.tr("Relative path")
		if d.edit == "name" {
			label = m.tr("New workspace")
		} else if d.edit == "root" {
			label = m.tr("Workspace path")
		} else if len(m.dialog.keys) > 1 {
			label = m.tr("Parent directory")
		}
		field := d.input
		field.Width = max(5, inner-ansi.StringWidth(label)-7)
		editLine := p.highlight.Render(" "+label+" › ") + field.View()
		if g.details == 0 {
			body[len(body)-1] = editLine
		} else {
			if len(details) >= g.details {
				details = details[len(details)-g.details+1:]
			}
			details = append([]string{editLine}, details...)
		}
	}
	if len(details) > g.details && d.edit == "" {
		details = details[len(details)-g.details:]
	}
	for i := 0; i < g.details; i++ {
		if i < len(details) {
			body = append(body, details[i])
		} else {
			body = append(body, "")
		}
	}
	return body
}

func (m model) placementBox() ([]string, []placementHit) {
	d, p, g := m.dialog.placement, m.settings.palette, m.placementLayout()
	inner := g.width - 2
	var hits []placementHit
	hit := func(x, y, w, focus, i int) { hits = append(hits, placementHit{x, y, w, focus, i}) }
	controls, preview := m.placementControls(g, hit), m.placementPreview(g, hit)
	body := controls
	if g.wide {
		for i := range body {
			if i < len(preview) {
				body[i] += " " + preview[i]
			}
		}
	} else {
		body = append(body, preview...)
	}
	for len(body) < g.content {
		body = append(body, "")
	}
	body = body[:g.content]
	body = m.placementDetails(g, body)
	title := m.tr("Move")
	if d.options.Clone {
		title = m.tr("Clone")
	}
	conflictStyle := p.menu
	if len(d.conflicts) > 0 {
		conflictStyle = p.failure
	}
	status := p.accent.Render(m.trf("Ready: %d", d.ready)) + "  " + conflictStyle.Render(m.trf("Conflicts: %d", len(d.conflicts))) + "  " + p.menu.Render(m.trf("Skipped: %d", len(d.skipped)))
	if ansi.StringWidth(status) >= inner {
		status = p.accent.Render(fmt.Sprintf("✓ %d", d.ready)) + conflictStyle.Render(fmt.Sprintf("  × %d", len(d.conflicts))) + p.menu.Render(fmt.Sprintf("  – %d", len(d.skipped)))
	}
	if d.assigned && d.options.KeepAssigned {
		status += "  " + p.warning.Render("= "+m.tr("Keep assigned paths"))
	}
	if d.checking || d.locked {
		status = p.running.Render(m.tr("Checking paths") + "…")
	}
	if d.note != "" {
		status = p.warning.Render(clean(d.note))
	}
	body = append(body, " "+status)
	label := fmt.Sprintf("%s %d", title, d.ready)
	if len(d.conflicts) > 0 {
		if d.options.Clone {
			label = m.trf("Clone ready only (%d)", d.ready)
		} else {
			label = m.trf("Move ready only (%d)", d.ready)
		}
	}
	cancel := "[ " + m.tr("Cancel") + " ]"
	room := inner - ansi.StringWidth(cancel) - 6
	if ansi.StringWidth(label) > room {
		label = fmt.Sprintf("✓ %d", d.ready)
	}
	action := "[ " + clipped(label, room) + " ]"
	gap := max(0, (inner-ansi.StringWidth(action+cancel)-2)/2)
	a, b := p.highlight, p.menu
	if d.focus == focusSubmit {
		if d.cancelButton {
			b = p.cursor.Bold(true)
		} else {
			a = p.cursor.Bold(true)
		}
	}
	if d.ready == 0 || d.checking || d.locked {
		a = p.menu
	}
	hit(gap, len(body), ansi.StringWidth(action), focusSubmit, 0)
	hit(gap+ansi.StringWidth(action)+2, len(body), ansi.StringWidth(cancel), focusSubmit, 1)
	body = append(body, strings.Repeat(" ", gap)+a.Render(action)+"  "+b.Render(cancel))
	right := m.trf("%d selected", len(m.dialog.keys))
	if m.selectedOutside > 0 {
		right += m.trf(" · %d outside view", m.selectedOutside)
	}
	return renderPanel(p.highlight.Render(" "+title+" "), p.title.Render(" "+right+" "), body, g.width, g.height, p.highlight, p.body), hits
}

func (m *model) placementMouse(msg tea.MouseMsg) tea.Cmd {
	d := m.dialog.placement
	if d.locked || d.edit != "" {
		return nil
	}
	g := m.placementLayout()
	x, y := msg.X-(m.width-g.width)/2-1, msg.Y-(m.height-footerHeight-g.height)/2-1
	if x < 0 || y < 0 || x >= g.width-2 || y >= g.height-2 {
		return nil
	}
	_, hits := m.placementBox()
	for _, hit := range hits {
		if y != hit.y || x < hit.x || x >= hit.x+hit.w {
			continue
		}
		if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
			d.focus = hit.focus
			if d.focus >= hitTab {
				d.focus = focusPreview
			}
			if msg.Button == tea.MouseButtonWheelUp {
				return m.movePlacement("up")
			}
			return m.movePlacement("down")
		}
		if msg.Button != tea.MouseButtonLeft {
			return nil
		}
		switch hit.focus {
		case hitTab:
			d.focus = focusPreview
			d.tab = hit.index
			d.index = 0
			return nil
		case hitKeep:
			return m.toggleAssigned()
		case focusSubmit:
			d.focus = focusSubmit
			d.cancelButton = hit.index == 1
			return m.placementKey(tea.KeyMsg{Type: tea.KeyEnter})
		case focusPath:
			if hit.index == d.customIndex() {
				return m.editPlacement("path")
			}
		}
		return m.selectPlacement(hit.focus, hit.index)
	}
	return nil
}

func (m model) placementHints() []shortcut {
	d := m.dialog.placement
	if d.edit != "" {
		hints := []shortcut{{"Enter", "apply"}, {"Esc", "cancel"}}
		if d.edit == "path" {
			hints = append(hints, shortcut{"Tab", "complete"})
		}
		return hints
	}
	hints := []shortcut{{"Tab", "focus"}, {"↑/↓", "navigate"}, {"[ ]", "tab"}, {"e", "custom"}, {"n", "create workspace"}}
	if d.assigned {
		hints = append(hints, shortcut{"K", "keep paths"})
	}
	if d.focus == focusSubmit {
		hints = []shortcut{{"Enter", "confirm"}, {"←/→", "choose"}, {"Tab", "focus"}}
	}
	return append(hints, shortcut{"Esc", "cancel"})
}
