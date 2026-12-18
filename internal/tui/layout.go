package tui

import (
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Widths are stored as relative weights, so a saved layout adapts to a new terminal.
type panelLayout struct {
	Columns [10]int
	Height  int
	Hidden  [5]bool
	Weights [5]int
}
type panelDrag struct {
	height         bool
	left, right, x int
	widths         [5]int
}

func (m model) bottomPanels() []int {
	if m.zoom {
		return []int{m.focus}
	}
	var panels []int
	for i := 2; i <= 4; i++ {
		if !m.layout.Hidden[i] {
			panels = append(panels, i)
		}
	}
	capacity := 3
	if m.width < 96 {
		capacity = 2
	}
	if m.width < 68 {
		capacity = 1
	}
	if len(panels) <= capacity {
		return panels
	}
	prefer := m.focus
	if prefer < 2 || prefer > 4 {
		if m.request.pending != "" || activeJob(m.primaryOperation()) || time.Since(m.request.at) < 12*time.Second {
			prefer = 4
		}
	}
	if i := slices.Index(panels, prefer); i >= capacity {
		panels[capacity-1] = prefer
	}
	return panels[:capacity]
}

func (m model) panelWidths(panels []int) [5]int {
	var widths [5]int
	if len(panels) == 0 {
		return widths
	}
	available := m.width - len(panels) + 1
	if len(panels) == 1 {
		widths[panels[0]] = available
		return widths
	}
	if len(panels) == 2 {
		widths[panels[0]] = min(max(m.width*44/100, m.settings.ui.SidebarWidth), m.width-35)
		widths[panels[1]] = available - widths[panels[0]]
	} else {
		widths[4] = max(31, m.width*32/100)
		widths[2] = min(max(m.width*29/100, m.settings.ui.SidebarWidth), available-widths[4]-30)
		widths[3] = available - widths[2] - widths[4]
	}
	total := 0
	for _, i := range panels {
		if m.layout.Weights[i] <= 0 || m.layout.Weights[i] > 100000 {
			return widths
		}
		total += m.layout.Weights[i]
	}
	for j, i := range panels {
		widths[i] = min(max(28, available*m.layout.Weights[i]/total), available-(len(panels)-j-1)*28)
		total -= m.layout.Weights[i]
		available -= widths[i]
	}
	return widths
}

func (m model) panelSize(number int) (int, int) {
	g := m.geometry()
	if m.zoom || g.dashboardHeight == 0 {
		return m.width, m.height - footerHeight
	}
	return m.panelWidths(m.bottomPanels())[number], g.dashboardHeight
}

func (m *model) layoutMouse(msg tea.MouseMsg, g geometry) bool {
	if msg.Action == tea.MouseActionRelease {
		m.drag = panelDrag{}
		return true
	}
	if m.zoom || g.dashboardHeight == 0 {
		return false
	}
	if msg.Action == tea.MouseActionMotion {
		d := m.drag
		if d.height {
			m.layout.Height = max(3, min(m.height-footerHeight-5, m.height-footerHeight-msg.Y))
			m.ensureVisible()
			return true
		}
		if d.left != 0 {
			sum := d.widths[d.left] + d.widths[d.right]
			left := max(28, min(sum-28, d.widths[d.left]+msg.X-d.x))
			for i := 2; i <= 4; i++ {
				if d.widths[i] > 0 {
					m.layout.Weights[i] = d.widths[i]
				} else if m.layout.Weights[i] == 0 {
					m.layout.Weights[i] = max(1, m.width/3)
				}
			}
			m.layout.Weights[d.left], m.layout.Weights[d.right] = left, sum-left
			return true
		}
	}
	if msg.Action != tea.MouseActionPress {
		return false
	}
	if msg.Button == tea.MouseButtonLeft && (msg.Y == g.catalogHeight || msg.Y == g.catalogHeight-1) {
		m.drag = panelDrag{height: true}
		return true
	}
	if msg.Y < g.catalogHeight || msg.Y >= g.catalogHeight+g.dashboardHeight {
		return false
	}
	panels := m.bottomPanels()
	widths := m.panelWidths(panels)
	end := 0
	for j, i := range panels {
		end += widths[i]
		if j+1 < len(panels) && msg.X >= end-1 && msg.X <= end+1 && msg.Button == tea.MouseButtonLeft {
			m.drag = panelDrag{left: i, right: panels[j+1], x: msg.X, widths: widths}
			return true
		}
		if msg.X < end {
			if i != m.focus {
				m.panelOffset = 0
			}
			m.focus = i
			if i == 4 {
				m.pinProgressRow()
			}
			switch msg.Button {
			case tea.MouseButtonWheelDown:
				m.panelKey("down")
			case tea.MouseButtonWheelUp:
				m.panelKey("up")
			}
			return true
		}
		end++
	}
	return true
}

func (m *model) focusPanel(number int) {
	if number > 1 {
		m.layout.Hidden[number] = false
		m.compact = false
	}
	if m.focus == number && m.lastPanel == number && time.Since(m.lastPress) < 400*time.Millisecond {
		m.zoom = !m.zoom
		m.lastPanel = 0
	} else {
		m.lastPanel = number
		m.lastPress = time.Now()
	}
	m.focus = number
	if number == 4 {
		m.pinProgressRow()
	}
	m.panelOffset = 0
	if number != 1 && m.geometry().dashboardHeight == 0 {
		m.zoom = true
	}
}
