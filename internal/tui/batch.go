package tui

import (
	"fmt"
	"slices"
	"strings"

	"gitmate/internal/domain"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type batchReview struct {
	wrapped                     [3][]string
	wrapWidth                   int
	outside                     int
	ready                       []domain.Key
	preview, conflicts, summary []string
}

// Only the app and Git can validate the actual worktree. This review uses the
// same snapshot as the catalog and is rechecked before submitting any work.
const fetchPausedReason = "Connection error · r to retry Discovery"

func batchReason(kind string, r *domain.Row) string {
	if r == nil {
		return "Project is no longer in the catalog"
	}
	if kind == "hide" || kind == "restore" {
		return ""
	}
	if r.WorkspaceOffline && kind != "clone" {
		return "Offline"
	}
	if (kind == "fetch" || kind == "sync" || kind == "pull") && r.Assignment != nil && (r.Assignment.LocalOnly || strings.HasPrefix(r.Assignment.Origin, "digest/")) {
		return "No supported Git origin"
	}
	if r.Checking {
		return "Checking"
	}
	if r.Operation != nil && activeJob(*r.Operation) {
		return "Operation in progress"
	}
	if kind == "clone" {
		if r.Repo.Present {
			return "Already cloned"
		}
		if r.Repo.StatusError != "" {
			return "Checkout error"
		}
		return ""
	}
	if !r.Repo.Present {
		return "No local checkout"
	}
	if r.SourceOffline && (kind == "fetch" || kind == "sync") {
		return fetchPausedReason
	}
	if kind == "pull" {
		g := r.Repo.Git
		switch {
		case r.Repo.StatusError != "":
			return "Checkout error"
		case g.Dirty:
			return "Local changes"
		case g.Detached || !strings.HasPrefix(g.Upstream, "origin/"):
			return "No upstream on origin"
		case g.Ahead > 0 && g.Behind > 0:
			return "Branches diverged"
		case g.Behind == 0:
			return "No known incoming commits"
		}
	}
	return ""
}

func (m model) reviewBatch(kind string, keys []domain.Key) *batchReview {
	b := &batchReview{}
	counts := map[string]int{}
	outside := 0
	for _, k := range keys {
		r := m.row(k)
		name := k.String()
		if r != nil {
			name = r.SourceName() + "  " + r.NamespacePath
			if !m.includeProject(*r) {
				outside++
			}
		}
		reason := batchReason(kind, r)
		if r != nil && !m.selected[k] {
			reason = "No longer selected"
		}
		if reason != "" {
			counts[reason]++
			b.conflicts = append(b.conflicts, m.tr(reason)+" · "+name)
			continue
		}
		b.ready = append(b.ready, k)
		switch kind {
		case "clone":
			if r.Assignment == nil {
				name += " → " + m.tr("Choose workspace")
			} else {
				name += " → " + r.LocalPath
			}
		case "pull":
			g := r.Repo.Git
			name += fmt.Sprintf("  %s → %s  ↓%d", g.Branch, g.Upstream, g.Behind)
		}
		b.preview = append(b.preview, name)
	}
	b.summary = []string{m.trf("Selected: %d", len(keys)), m.trf("Ready: %d", len(b.ready)), m.trf("Skipped: %d", len(b.conflicts))}
	if kind == "pull" {
		b.summary = append([]string{"git pull --ff-only"}, b.summary...)
	}
	b.outside = outside
	if outside > 0 {
		b.summary = append(b.summary, m.trf("%d selected outside this view", outside))
	}
	for _, reason := range sortedKeys(counts) {
		b.summary = append(b.summary, fmt.Sprintf("%s: %d", m.tr(reason), counts[reason]))
	}
	return b
}

func (m *model) startBatch(kind string, keys []domain.Key) {
	m.dialog = &dialog{kind: "batch", title: m.tr(operationName(kind)), keys: keys, gitAction: kind, batch: m.reviewBatch(kind, keys)}
}

func (m *model) cloneTargets(keys []domain.Key, confirmed bool) tea.Cmd {
	var unassigned []domain.Key
	for _, k := range keys {
		if row := m.row(k); row != nil && row.Assignment == nil {
			unassigned = append(unassigned, k)
		}
	}
	if len(unassigned) > 0 {
		m.assign(unassigned, keys)
		return nil
	}
	if confirmed {
		return m.submitGit("clone", keys)
	}
	m.confirmProjects("clone", keys)
	return nil
}

func (m *model) batchKey(key string) tea.Cmd {
	d := m.dialog
	if d.branches != nil && d.gitAction == "default" {
		o := &d.branches.options
		switch key {
		case "F":
			o.Fetch = !o.Fetch
		case "u":
			o.Track = !o.Track
		case "p":
			o.Pull = !o.Pull
		}
		if key == "F" || key == "u" || key == "p" {
			m.reviewBranches(d)
			return nil
		}
	}
	switch key {
	case "[", "]", "tab", "shift+tab":
		d.tab = adjacentTab(d.tab, 3, key)
		d.offset = 0
	case "left", "right":
		d.cursor = 1 - d.cursor
	case "n":
		m.dialog = nil
	case "y", "enter":
		if key == "enter" && d.cursor == 1 || len(d.batch.ready) == 0 {
			m.dialog = nil
			return nil
		}
		if d.branches != nil {
			return m.submitBranches(d)
		}
		fresh := m.reviewBatch(d.gitAction, d.keys)
		if fresh.outside != d.batch.outside || !slices.Equal(fresh.ready, d.batch.ready) || !slices.Equal(fresh.preview, d.batch.preview) || !slices.Equal(fresh.conflicts, d.batch.conflicts) {
			fresh.summary = append([]string{m.tr("Targets changed. Review again.")}, fresh.summary...)
			d.batch = fresh
			d.tab = 0
			d.offset = 0
			d.cursor = 1
			return nil
		}
		m.dialog = nil
		switch d.gitAction {
		case "hide", "restore":
			return m.changeProjects(fresh.ready, d.gitAction == "hide")
		case "clone":
			return m.cloneTargets(fresh.ready, true)
		default:
			return m.submitGit(d.gitAction, fresh.ready)
		}
	default:
		_, h, lines := m.batchLayout()
		d.offset = moveOffset(key, d.offset, len(lines), max(1, h-4))
	}
	return nil
}

func (m model) batchLayout() (int, int, []string) {
	d := m.dialog
	b := d.batch
	w, h := min(92, m.width-2), min(17, m.height-footerHeight)
	// Rendering an animation frame should not rewrap thousands of paths.
	if b.wrapWidth != w {
		b.wrapped = [3][]string{}
		b.wrapWidth = w
	}
	if b.wrapped[d.tab] != nil {
		return w, h, b.wrapped[d.tab]
	}
	content := [][]string{b.summary, b.preview, b.conflicts}[d.tab]
	if len(content) == 0 {
		content = []string{"—"}
	}
	var lines []string
	for _, v := range content {
		lines = append(lines, strings.Split(ansi.Hardwrap(clean(v), max(1, w-4), true), "\n")...)
	}
	b.wrapped[d.tab] = lines
	return w, h, lines
}

func (m model) batchOverlay(screen []string) {
	d, p := m.dialog, m.settings.palette
	w, h, lines := m.batchLayout()
	tabs := []string{m.tr("Summary"), m.tr("Preview"), m.tr("Conflicts")}
	for i := range tabs {
		if d.tab == i {
			tabs[i] = "● " + tabs[i]
		}
	}
	labels := strings.Join(tabs, "  ")
	if ansi.StringWidth(labels) > w-4 {
		labels = fmt.Sprintf("%d/3 %s", d.tab+1, tabs[d.tab])
	}
	rows := []string{p.highlight.Render(" " + pad(labels, w-4))}
	start := min(d.offset, max(0, len(lines)-h+4))
	for i := start; i < start+h-4; i++ {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		style := p.body
		if d.tab == 2 {
			style = p.warning
		}
		rows = append(rows, style.Render(" "+pad(line, w-4)))
	}
	ok, cancel := p.body, p.body
	n := len(d.batch.ready)
	if d.cursor == 0 && n > 0 {
		ok = p.cursor
	} else {
		cancel = p.cursor
	}
	button := ""
	if n > 0 {
		button = ok.Render(fmt.Sprintf("[ %s %d ]", d.title, n)) + " "
	}
	cancelLabel := "[ " + m.tr("Cancel") + " ]"
	if ansi.StringWidth(button+cancelLabel) > w-2 {
		button = ok.Render(fmt.Sprintf("[ ✓ %d ] ", n))
		cancelLabel = "[ × ]"
	}
	rows = append(rows, button+cancel.Render(cancelLabel))
	box := renderPanel(p.highlight.Render(" "+d.title+" "), fmt.Sprintf(" %d/%d ", n, len(d.keys)), rows, w, h, p.promptCommandBorder, p.body)
	m.scrollbar(box, 2, h-4, len(lines), start)
	overlay(screen, box, (m.width-w)/2, (len(screen)-h)/2, m.width)
}
