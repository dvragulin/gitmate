package tui

import (
	"strconv"
	"strings"
	"time"

	"gitmate/internal/domain"

	tea "github.com/charmbracelet/bubbletea"
)

type frameMsg time.Time

func animationTick() tea.Cmd {
	return tea.Tick(125*time.Millisecond, func(t time.Time) tea.Msg { return frameMsg(t) })
}

const spinnerFrames = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"

func (m model) spinner() string {
	frames := []rune(spinnerFrames)
	return string(frames[m.frame%len(frames)])
}

type notification struct {
	at      time.Time
	text    string
	failed  bool
	group   string
	details []string
}

func (n notification) kind() string {
	if n.failed {
		return "Error"
	}
	return "Notice"
}

func (m *model) dismissToast() { m.toast = nil }
func (m *model) expireToast() {
	if m.toast != nil && !m.toast.failed && time.Since(m.toast.at) >= 3*time.Second {
		m.dismissToast()
	}
}

func (m *model) notifyResult(text string, err error) {
	if err != nil {
		text = err.Error()
	}
	if err == nil {
		text = m.tr(text)
	}
	m.notify(text, err != nil)
}

func (m *model) notify(text string, failed bool) {
	if text == "" {
		return
	}
	if m.toast != nil && m.toast.text == text && m.toast.failed == failed {
		return
	}
	m.publish(notification{at: time.Now(), text: clean(text), failed: failed})
}

func (m *model) publish(n notification) {
	m.events = append([]notification{n}, m.events[:min(99, len(m.events))]...)
	if m.toast == nil || !m.toast.failed || n.failed {
		m.toast = &n
	}
	if m.view == "notifications" {
		m.rebuild()
	}
}

func (m *model) operationNotices(previous, ops []domain.Operation) {
	old := map[int64]domain.OpStatus{}
	var newest int64
	for _, op := range previous {
		old[op.ID] = op.Status
		newest = max(newest, op.ID)
	}
	latest := map[domain.Key]domain.Operation{}
	for _, op := range ops {
		if (op.Kind == "fetch" || op.Kind == "pull" || op.Kind == "clone" || op.Kind == "delete") && op.ID > latest[op.Key].ID {
			latest[op.Key] = op
		}
	}
	until := time.Now().Add(3 * time.Second)
	for k, op := range latest {
		if op.Status != domain.Success {
			delete(m.successUntil, k)
		} else if op.ID > newest || old[op.ID] == domain.Pending || old[op.ID] == domain.Running {
			m.successUntil[k] = until
		}
	}
	groups := map[string][]domain.Operation{}
	for _, op := range ops {
		if op.Status == domain.Pending || op.Status == domain.Running {
			continue
		}
		if op.ID <= newest && old[op.ID] != domain.Pending && old[op.ID] != domain.Running {
			continue
		}
		key := m.tr(operationName(op.Kind)) + " · " + m.stateLabel(titleCase(string(op.Status)))
		groups[key] = append(groups[key], op)
	}
	for _, key := range sortedKeys(groups) {
		list := groups[key]
		op := list[0]
		n := notification{at: time.Now(), group: key, failed: jobFailed(op)}
		for _, item := range list {
			detail := m.operationTarget(item)
			if item.Error != "" {
				detail += " · " + item.Error
			} else if info := m.progressDetail(item); info != "" {
				detail += " · " + info
			}
			n.details = append(n.details, clean(detail))
		}
		// Workers finish across multiple refreshes. Merge adjacent completions
		// while the first notification is still visible.
		for i, old := range m.events {
			if n.at.Sub(old.at) > 3*time.Second {
				break
			}
			if old.group == key {
				n.details = append(n.details, old.details...)
				m.events = append(m.events[:i], m.events[i+1:]...)
				break
			}
		}
		n.text = key + " · " + n.details[0]
		if len(n.details) > 1 {
			n.text = key + m.trf(" · %d tasks", len(n.details))
		}
		m.publish(n)
	}
}

func (m *model) openNotice(n notification) {
	lines := n.details
	if len(lines) == 0 {
		lines = []string{n.text}
	}
	title := m.tr(n.kind())
	if n.group != "" {
		title = n.group
	}
	m.zoom = false
	m.dialog = &dialog{kind: "detail", title: title, lines: lines}
	m.dismissToast()
}

func progressBar(progress string) string {
	phase, percent, ok := strings.Cut(progress, ": ")
	if !ok || !strings.HasSuffix(percent, "%") {
		return progress
	}
	n, err := strconv.Atoi(strings.TrimSuffix(percent, "%"))
	if err != nil || n < 0 || n > 100 {
		return progress
	}
	return strings.Repeat("█", n/10) + strings.Repeat("░", 10-n/10) + " " + percent + " " + phase
}
