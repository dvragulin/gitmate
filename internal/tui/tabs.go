package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

type tabHit struct {
	name       string
	start, end int
}

type tabLine struct {
	text string
	hits []tabHit
}

// Use terminal cells for both drawing and hit testing, including the left border.
func (m model) tabLayout(width int) tabLine {
	p := m.settings.palette
	tabs := m.catalogTabs()
	if !slices.Contains(tabs, m.view) {
		tabs = []string{m.view}
	}
	prefix := m.panelFrame(1).Render(" [1] ")
	type format struct {
		divider                           string
		counts, modes, essential, compact bool
	}
	for _, f := range []format{
		{divider: "   ", counts: true, modes: true},
		{divider: " ", counts: true, modes: true},
		{divider: " ", modes: true},
		{divider: " "},
		{divider: " ", compact: true},
		{divider: " ", essential: true},
	} {
		line := tabLine{text: prefix}
		x := 1 + ansi.StringWidth(prefix)
		add := func(name, label, divider string) {
			if len(line.hits) > 0 {
				line.text += p.menu.Render(divider)
				x += ansi.StringWidth(divider)
			}
			end := x + ansi.StringWidth(label)
			line.hits = append(line.hits, tabHit{name, x, end})
			line.text += label
			x = end
		}
		for _, tab := range tabs {
			if f.essential && tab != m.view {
				continue
			}
			name := strings.ToUpper(tab[:1]) + tab[1:]
			switch tab {
			case "github":
				name = "GitHub"
			case "gitlab":
				name = "GitLab"
			}
			name = m.tr(name)
			style := p.menu
			if tab == m.view {
				style = p.highlight.Bold(true)
			}
			label := style.Render(name)
			if tab == "starred" {
				if f.compact && tab != m.view {
					label = p.star.Render("★")
				} else {
					label = p.star.Render("★ ") + label
				}
			}
			if f.counts && len(tabs) > 1 {
				count := m.tabCounts[tab]
				tint := p.menu
				switch {
				case tab == m.view:
					tint = p.highlight
				case count > 0 && tab == "issues":
					tint = p.failure
				case count > 0 && tab == "outdated":
					tint = p.behind
				}
				label += tint.Render(fmt.Sprintf(" %d", count))
			}
			add(tab, label, f.divider)
		}
		if f.modes {
			tree, list := p.title.Render(m.tr("Tree")), p.title.Render(m.tr("List"))
			if m.tree {
				tree = p.highlight.Render("● " + m.tr("Tree"))
			} else {
				list = p.highlight.Render("● " + m.tr("List"))
			}
			add("tree", tree, " │ ")
			add("list", list, " / ")
		}
		if x <= width {
			line.text += " "
			return line
		}
	}
	mode := "List"
	if m.tree {
		mode = "Tree"
	}
	return tabLine{text: m.panelTitle(m.tr(mode))}
}

func (m model) tabTitle(width int) string { return m.tabLayout(width).text }

func (m *model) clickTab(x, width int) {
	title := m.tabLayout(width - 3 - ansi.StringWidth(m.catalogCount(width)))
	for _, hit := range title.hits {
		if x < hit.start || x >= hit.end {
			continue
		}
		switch hit.name {
		case "tree", "list":
			m.setTree(hit.name == "tree")
		default:
			m.selectTab(hit.name)
		}
		return
	}
}
