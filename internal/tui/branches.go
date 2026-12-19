package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"gitmate/internal/app"
	"gitmate/internal/domain"
	"gitmate/internal/git"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type branchReview struct {
	keys     []domain.Key
	cancel   context.CancelFunc
	options  git.BranchOptions
	projects []app.BranchReview
	jobs     []app.BranchJob
	search   bool
	query    string
}

type branchesMsg struct {
	review   *branchReview
	projects []app.BranchReview
}

func (m *model) startBranches(kind string) tea.Cmd {
	var local []domain.Key
	keys := m.keys()
	for _, k := range keys {
		if r := m.row(k); r != nil && batchReason(kind, r) == "" {
			local = append(local, k)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	b := &branchReview{keys: keys, cancel: cancel, options: git.BranchOptions{Kind: kind, Track: kind == "default", Fetch: kind == "default"}}
	m.checkBranches, m.busy = b, true
	core := m.core
	return func() tea.Msg {
		defer cancel()
		return branchesMsg{b, core.ReviewBranches(ctx, local, kind)}
	}
}

func (m *model) showBranches(msg branchesMsg) {
	b := msg.review
	if m.checkBranches != b {
		return
	}
	m.checkBranches, m.busy = nil, false
	b.projects = msg.projects
	kind := b.options.Kind
	title := map[string]string{"default": "Switch to default branch", "switch": "Switch branch", "sync": "Sync", "upstream": "Set upstream", "clean": "Clean merged branches", "prune": "Prune origin"}[kind]
	d := &dialog{kind: "branches", title: m.tr(title), keys: b.keys, branches: b, gitAction: kind}
	m.dismissToast()
	m.dialog = d
	if kind == "switch" && slices.ContainsFunc(b.projects, func(p app.BranchReview) bool { return p.Problem == "" && len(p.Refs.Local)+len(p.Refs.Remote) > 0 }) {
		return
	}
	if kind == "upstream" && len(b.keys) == 1 && len(b.projects) == 1 && len(b.projects[0].Refs.Remote) > 0 {
		d.tab = 1
		return
	}
	m.reviewBranches(d)
}

func (b *branchReview) choices(remote bool) ([]string, map[string]int) {
	counts := map[string]int{}
	query := strings.ToLower(b.query)
	for _, p := range b.projects {
		if p.Problem != "" {
			continue
		}
		refs := p.Refs.Local
		if remote {
			refs = p.Refs.Remote
		}
		for name := range refs {
			if strings.Contains(strings.ToLower(name), query) {
				counts[name]++
			}
		}
	}
	names := sortedKeys(counts)
	if len(b.projects) == 1 && b.options.Kind == "upstream" {
		if i := slices.Index(names, b.projects[0].Refs.Current.Branch); i > 0 {
			name := names[i]
			copy(names[1:], names[:i])
			names[0] = name
		}
	}
	return names, counts
}

func (m *model) branchKey(key string) tea.Cmd {
	d := m.dialog
	b := d.branches
	if b.search {
		switch key {
		case "esc":
			b.search = false
			b.query = ""
			d.cursor = 0
		case "enter":
			b.search = false
		case "backspace":
			_, size := utf8.DecodeLastRuneInString(b.query)
			b.query = b.query[:len(b.query)-size]
			d.cursor = 0
		default:
			if utf8.RuneCountInString(key) == 1 {
				b.query += key
				d.cursor = 0
			}
		}
		return nil
	}
	names, _ := b.choices(d.tab == 1)
	switch key {
	case "/":
		b.search = true
	case "[", "]", "tab", "shift+tab":
		if d.gitAction == "switch" {
			d.tab = 1 - d.tab
			d.cursor = 0
		}
	case "enter":
		if d.cursor < len(names) {
			b.options.Name = names[d.cursor]
			b.options.Remote = d.tab == 1
			b.options.Track = b.options.Remote
			m.reviewBranches(d)
		}
	default:
		d.cursor = moveOffset(key, d.cursor, len(names), 1)
	}
	return nil
}

func (m model) branchOverlay(screen []string) {
	d, p := m.dialog, m.settings.palette
	b := d.branches
	names, counts := b.choices(d.tab == 1)
	w, h := min(78, m.width-2), min(20, len(screen))
	var labels []string
	for i, v := range []string{"Local", "Remote"} {
		if d.gitAction == "upstream" && i == 0 {
			continue
		}
		name := m.tr(v)
		if d.tab == i {
			name = "● " + name
		}
		labels = append(labels, name)
	}
	rows := []string{p.highlight.Render(" " + strings.Join(labels, " / "))}
	if d.gitAction == "upstream" && h >= 7 {
		rows = append(rows, p.body.Render(" "+pad(clean(b.projects[0].Refs.Current.Branch)+" → origin/…", w-4)))
	}
	if (b.search || b.query != "") && h >= 6 {
		rows = append(rows, p.body.Render(" /"+pad(clean(b.query), w-5)))
	}
	room := max(1, h-len(rows)-2)
	start := max(0, d.cursor-room+1)
	for i := start; i < min(start+room, len(names)); i++ {
		name := names[i]
		count := fmt.Sprintf("%d/%d", counts[name], len(b.projects))
		label := name
		if d.tab == 1 {
			label = "origin/" + name
		}
		if d.gitAction == "upstream" && name == b.projects[0].Refs.Current.Branch {
			count = m.tr("Recommended")
		}
		style := p.body
		if i == d.cursor {
			style = p.cursor
		}
		rows = append(rows, style.Render(" "+pad(clean(label), w-5-ansi.StringWidth(count))+" "+count+" "))
	}
	if len(names) == 0 {
		rows = append(rows, p.menu.Render(" "+m.tr("No matching branches")))
	}
	box := renderPanel(p.highlight.Render(" "+d.title+" "), "", rows, w, h, p.promptCommandBorder, p.body)
	m.scrollbar(box, h-room-1, room, len(names), start)
	overlay(screen, box, (m.width-w)/2, (len(screen)-h)/2, m.width)
}

func (m *model) reviewBranches(d *dialog) {
	b := d.branches
	b.jobs = nil
	review := &batchReview{}
	byKey := map[domain.Key]*app.BranchReview{}
	for i := range b.projects {
		p := &b.projects[i]
		byKey[p.Key] = p
	}
	counts := map[string]int{}
	for _, key := range b.keys {
		r, p := m.row(key), byKey[key]
		name := key.String()
		if r != nil {
			name = r.SourceName() + "  " + r.NamespacePath
			if !m.includeProject(*r) {
				review.outside++
			}
		}
		reason := batchReason(d.gitAction, r)
		if reason == "" && b.options.Fetch && r.SourceOffline {
			reason = fetchPausedReason
		}
		var action git.BranchAction
		if reason == "" {
			switch {
			case p == nil:
				reason = "Operation in progress"
			case p.Problem != "":
				reason = p.Problem
			case !m.selected[key] || r.LocalPath != p.Path:
				reason = "Targets changed. Review again."
			default:
				action, reason = p.Refs.Plan(b.options)
			}
		}
		if reason != "" {
			counts[reason]++
			review.conflicts = append(review.conflicts, m.tr(reason)+" · "+name)
			continue
		}
		review.ready = append(review.ready, key)
		b.jobs = append(b.jobs, app.BranchJob{Key: key, Path: p.Path, Default: p.Default, Action: action})
		line := name + "  " + action.From
		switch action.Kind {
		case "clean", "prune":
			for _, ref := range action.Candidates {
				target := ref.Name
				if action.Kind == "prune" {
					target = "origin/" + target
				}
				review.preview = append(review.preview, name+"  − "+target)
			}
			continue
		case "switch", "default":
			line += " → " + action.Target
			if action.LocalOID == "" {
				line += " (" + m.tr("Create") + ")"
			}
		case "upstream":
			if action.PreviousUpstream != "" {
				line += " (" + strings.TrimPrefix(action.PreviousUpstream, "refs/remotes/") + ")"
			}
		}
		if action.Upstream != "" {
			line += " → origin/" + action.Upstream
		}
		review.preview = append(review.preview, line)
	}
	review.summary = []string{m.trf("Selected: %d", len(d.keys)), m.trf("Ready: %d", len(review.ready)), m.trf("Skipped: %d", len(review.conflicts))}
	switch d.gitAction {
	case "default":
		o := b.options
		option := func(key, label string, on bool) string {
			mark := "[ ]"
			if on {
				mark = "[✓]"
			}
			return mark + " " + key + "  " + m.tr(label)
		}
		review.summary = append(review.summary, "", option("F", "Fetch before switch", o.Fetch), option("u", "Configure missing upstream", o.Track), option("p", "Pull after switch (ff-only)", o.Pull), "")
	case "clean", "prune":
		label := "Local branches to delete: %d"
		if d.gitAction == "prune" {
			label = "Local origin refs to prune: %d"
		}
		review.summary = append(review.summary, m.trf(label, len(review.preview)), m.tr("Review names in Preview. Remote branches are kept."))
	case "sync":
		review.summary = append(review.summary, "git fetch origin → git pull --ff-only")
	case "upstream", "switch":
		if b.options.Name != "" {
			target := b.options.Name
			if b.options.Remote {
				target = "origin/" + target
			}
			review.summary = append(review.summary, "→ "+target)
		}
	}
	if review.outside > 0 {
		review.summary = append(review.summary, m.trf("%d selected outside this view", review.outside))
	}
	for _, reason := range sortedKeys(counts) {
		review.summary = append(review.summary, fmt.Sprintf("%s: %d", m.tr(reason), counts[reason]))
	}
	d.kind, d.batch, d.tab, d.cursor, d.offset = "batch", review, 0, 0, 0
	if d.gitAction == "clean" || d.gitAction == "prune" {
		d.cursor = 1
		d.tab = 1
	}
	if len(d.keys) == 1 && len(review.preview) == 1 && d.tab == 0 {
		review.summary = append(review.summary, review.preview[0])
	}
}

func (m *model) submitBranches(d *dialog) tea.Cmd {
	jobs := d.branches.jobs
	m.dialog = nil
	for _, job := range jobs {
		r := m.row(job.Key)
		if !m.selected[job.Key] || batchReason(d.gitAction, r) != "" || (job.Action.Fetch && r.SourceOffline) || r.LocalPath != job.Path {
			m.notify(m.tr("Targets changed. Review again."), true)
			return nil
		}
	}
	core := m.core
	return m.submitOperation(d.gitAction, d.batch.ready, func() error { return core.RunBranches(jobs) })
}
