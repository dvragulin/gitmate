package tui

import (
	"context"
	"strings"
	"sync/atomic"

	"gitmate/internal/app"
	"gitmate/internal/domain"

	tea "github.com/charmbracelet/bubbletea"
)

type deleteReview struct {
	completed atomic.Int64
	total     int
	keys      []domain.Key
	cancel    context.CancelFunc
}

type deleteReviewMsg struct {
	review *deleteReview
	plans  []app.CheckoutDeletion
	err    error
}

func (m *model) reviewDelete() tea.Cmd {
	keys := m.keys()
	var local []domain.Key
	for _, k := range keys {
		if r := m.row(k); r != nil && (r.Repo.Present || r.Status("missing")) {
			local = append(local, k)
		}
	}
	if len(local) == 0 {
		m.notify(m.tr("No local checkouts selected"), false)
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	review := &deleteReview{keys: keys, cancel: cancel, total: len(local)}
	m.checkDelete, m.busy = review, true
	core := m.core
	return func() tea.Msg {
		defer cancel()
		plans, err := core.PlanDelete(ctx, local, func(n int) { review.completed.Store(int64(n)) })
		return deleteReviewMsg{review, plans, err}
	}
}

// Recheck the selection after both the asynchronous review and the user prompt.
func (m *model) deleteKeys(d *dialog) []domain.Key {
	changed := func() []domain.Key {
		m.notify(m.tr("Targets changed. Review again."), true)
		return nil
	}
	if len(d.keys) != len(m.selected) || len(d.deletions) == 0 {
		return changed()
	}
	keys := make([]domain.Key, 0, len(d.deletions))
	for _, k := range d.keys {
		r := m.row(k)
		if r == nil || !m.selected[k] {
			return changed()
		}
		if !r.Repo.Present && !r.Status("missing") {
			continue
		}
		if len(keys) >= len(d.deletions) {
			return changed()
		}
		plan := d.deletions[len(keys)]
		if plan.Assignment.Key != k || plan.Path != r.LocalPath || plan.Missing() != r.Status("missing") {
			return changed()
		}
		keys = append(keys, k)
	}
	if len(keys) != len(d.deletions) {
		return changed()
	}
	return keys
}

func (m *model) showDelete(msg deleteReviewMsg) {
	if m.checkDelete != msg.review {
		return
	}
	m.checkDelete, m.busy = nil, false
	if msg.err != nil {
		m.notifyResult("", msg.err)
		return
	}
	folders, modules := 0, 0
	for _, plan := range msg.plans {
		if !plan.Missing() {
			folders++
			modules += len(plan.Submodules)
		}
	}
	d := &dialog{kind: "delete", keys: msg.review.keys, deletions: msg.plans, cursor: 1,
		title: m.trf("Delete local folders · %d", folders)}
	if m.deleteKeys(d) == nil {
		return
	}
	if folders > 0 {
		d.lines = []string{m.tr("Permanently delete these folders from disk?"), m.tr("All files, including ignored files, .git, local branches and stashes will be lost.")}
		if modules > 0 {
			d.lines = append(d.lines, m.trf("Submodules to delete: %d", modules))
		}
	} else {
		d.gitAction = "forget"
		d.title = m.trf("Forget missing checkouts · %d", len(msg.plans))
		d.lines = []string{m.tr("These folders are missing. Remove their local records?")}
	}
	d.lines = append(d.lines, m.tr("Local paths and cached Git state will be cleared. Remotes are kept."))
	if m.selectedOutside > 0 {
		d.lines = append(d.lines, m.trf("%d selected outside this view. Review all targets below.", m.selectedOutside))
	}
	if skipped := len(d.keys) - len(d.deletions); skipped > 0 {
		d.lines = append(d.lines, m.trf("Skipped without a local copy: %d", skipped))
	}
	for _, plan := range d.deletions {
		r := m.row(plan.Assignment.Key)
		if plan.Missing() {
			d.lines = append(d.lines, "", r.SourceName()+"  "+r.NamespacePath, "  "+m.tr("Forget only")+" · "+plan.Path)
			continue
		}
		g := plan.Status
		state := g.Branch
		if g.Detached {
			state = m.tr("Detached")
		} else if g.Upstream == "" {
			state += " · " + m.tr("No upstream configured")
		} else if g.Ahead > 0 {
			state += " · " + m.trf("↑%d ahead of %s", g.Ahead, g.Upstream)
		}
		if g.Dirty {
			state += " · " + m.trf("Changes: %d tracked · %d untracked", g.Changed, g.Untracked)
		}
		d.lines = append(d.lines, "", r.SourceName()+"  "+r.NamespacePath, "  "+plan.Path, "  "+state)
		for _, sub := range plan.Submodules {
			d.lines = append(d.lines, "    ↳ "+strings.TrimPrefix(sub.Path, plan.Path+"/"))
		}
	}
	m.dismissToast()
	m.dialog = d
}

func (m *model) submitDelete(d *dialog) tea.Cmd {
	keys := m.deleteKeys(d)
	if len(keys) == 0 {
		return nil
	}
	core := m.core
	kind := "delete"
	if d.gitAction == "forget" {
		kind = "forget"
	}
	return m.submitOperation(kind, keys, func() error { return core.DeleteCheckouts(d.deletions) })
}
