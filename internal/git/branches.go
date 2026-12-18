package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gitmate/internal/domain"
)

const originPrefix = "refs/remotes/origin/"

type Branch struct {
	Name, OID, Upstream string
	InUse               bool
}

type Branches struct {
	Current       domain.GitStatus
	Default       string
	Local, Remote map[string]Branch
	Candidates    []Branch
	InProgress    bool
}

type BranchOptions struct {
	Kind, Name                 string
	Remote, Fetch, Track, Pull bool
}

type BranchAction struct {
	BranchOptions
	From, Target, Upstream           string
	Head, LocalOID, PreviousUpstream string
	Candidates                       []Branch
}

func (m Manager) Branches(ctx context.Context, path, def, kind string) (Branches, error) {
	var b Branches
	g, _, err := m.ReviewStatus(ctx, path)
	if err != nil {
		return b, err
	}
	b.Current = g
	b.Default = def
	for _, marker := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply", "sequencer", "BISECT_START"} {
		if _, err := os.Lstat(filepath.Join(path, ".git", marker)); err == nil {
			b.InProgress = true
			break
		} else if !errors.Is(err, os.ErrNotExist) {
			return b, err
		}
	}
	out, err := m.command(ctx, "branches", path, "for-each-ref", "--format=%(refname)%00%(objectname)%00%(upstream)%00%(worktreepath)%00%(symref)", "refs/heads/", "refs/remotes/origin/")
	if err != nil {
		return b, err
	}
	b.Local, b.Remote = map[string]Branch{}, map[string]Branch{}
	for _, line := range strings.Split(strings.TrimSuffix(string(out), "\n"), "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\x00")
		if len(f) != 5 {
			return b, errors.New("invalid branch record")
		}
		if f[4] != "" {
			if f[0] == originPrefix+"HEAD" && b.Default == "" && strings.HasPrefix(f[4], originPrefix) {
				b.Default = strings.TrimPrefix(f[4], originPrefix)
			}
			continue
		}
		name, local := strings.CutPrefix(f[0], "refs/heads/")
		refs := b.Local
		if !local {
			name = strings.TrimPrefix(f[0], originPrefix)
			refs = b.Remote
		}
		if name == "" || name == "HEAD" || strings.HasPrefix(name, "-") {
			continue
		}
		refs[name] = Branch{Name: name, OID: f[1], Upstream: f[2], InUse: f[3] != ""}
	}
	switch kind {
	case "clean":
		if _, ok := b.Local[b.Default]; !ok {
			return b, nil
		}
		out, err = m.command(ctx, "merged", path, "for-each-ref", "--merged=refs/heads/"+b.Default, "--format=%(refname)", "refs/heads/")
		if err != nil {
			return b, err
		}
		for _, ref := range strings.Fields(string(out)) {
			name := strings.TrimPrefix(ref, "refs/heads/")
			if item, ok := b.Local[name]; ok && !item.InUse && name != g.Branch && name != b.Default {
				b.Candidates = append(b.Candidates, item)
			}
		}
	case "prune":
		// Only prune standard origin mappings. Never touch tags or other remotes.
		spec, err := m.command(ctx, "prune", path, "config", "--get-all", "remote.origin.fetch")
		if err != nil {
			return b, err
		}
		if strings.TrimPrefix(strings.TrimSpace(string(spec)), "+") != "refs/heads/*:"+originPrefix+"*" {
			return b, errors.New("non-standard origin fetch mapping")
		}
		heads, err := m.command(ctx, "prune", path, "ls-remote", "--heads", "origin")
		if err != nil {
			return b, err
		}
		live := make(map[string]bool)
		for _, line := range strings.Split(strings.TrimSuffix(string(heads), "\n"), "\n") {
			if line == "" {
				continue
			}
			_, ref, ok := strings.Cut(line, "\trefs/heads/")
			if !ok {
				return b, errors.New("invalid origin branch record")
			}
			live[ref] = true
		}
		for name, item := range b.Remote {
			if !live[name] {
				b.Candidates = append(b.Candidates, item)
			}
		}
		slices.SortFunc(b.Candidates, func(x, y Branch) int { return strings.Compare(x.Name, y.Name) })
	}
	return b, nil
}

// Plan uses only inspected refs. Nothing supplied by the UI is interpreted as
// a revision expression or a Git option.
func (b Branches) Plan(o BranchOptions) (BranchAction, string) {
	g := b.Current
	head, ok := b.Local[g.Branch]
	a := BranchAction{BranchOptions: o, From: g.Branch, Head: head.OID}
	if b.InProgress {
		return a, "Git operation in progress"
	}
	if o.Kind == "prune" {
		a.Candidates = b.Candidates
		if len(a.Candidates) == 0 {
			return a, "No stale origin branches"
		}
		return a, ""
	}
	if g.Detached || g.Unborn || !ok {
		return a, "No active local branch"
	}
	if g.Dirty && o.Kind != "upstream" {
		return a, "Local changes"
	}
	switch o.Kind {
	case "clean":
		a.Target = b.Default
		a.LocalOID = b.Local[b.Default].OID
		if a.LocalOID == "" {
			return a, "Default branch unavailable locally"
		}
		a.Candidates = b.Candidates
		if len(a.Candidates) == 0 {
			return a, "No merged branches"
		}
	case "sync":
		if !strings.HasPrefix(head.Upstream, originPrefix) {
			return a, "No upstream on origin"
		}
		a.Upstream = strings.TrimPrefix(head.Upstream, originPrefix)
		if g.Ahead > 0 && g.Behind > 0 {
			return a, "Branches diverged"
		}
	case "upstream":
		a.Target = g.Branch
		a.Upstream = o.Name
		a.PreviousUpstream = head.Upstream
		if a.Upstream == "" {
			if head.Upstream != "" {
				return a, "Already configured"
			}
			a.Upstream = g.Branch
		}
		if _, ok := b.Remote[a.Upstream]; !ok {
			return a, "Remote branch missing"
		}
		if head.Upstream == originPrefix+a.Upstream {
			return a, "Already configured"
		}
	case "default", "switch":
		a.Target = o.Name
		if o.Kind == "default" {
			a.Target = b.Default
		}
		if a.Target == "" {
			return a, "Default branch unknown"
		}
		target, local := b.Local[a.Target]
		_, remote := b.Remote[a.Target]
		if o.Kind == "switch" && ((!o.Remote && !local) || (o.Remote && !remote)) {
			return a, "Branch unavailable"
		}
		if !local && !remote && !o.Fetch {
			return a, "Branch unavailable"
		}
		if local && target.InUse && g.Branch != a.Target {
			return a, "Branch in another worktree"
		}
		a.LocalOID = target.OID
		a.PreviousUpstream = target.Upstream
		if target.Upstream != "" && target.Upstream != originPrefix+a.Target && (o.Pull || o.Remote) {
			return a, "Different upstream configured"
		}
		if target.Upstream == "" && o.Track && (remote || o.Fetch) {
			a.Upstream = a.Target
		}
		if o.Pull && a.Upstream == "" && target.Upstream == "" {
			return a, "No upstream on origin"
		}
		if a.Target == g.Branch && !o.Pull && a.Upstream == "" {
			return a, "Already on target branch"
		}
	default:
		return a, "Unknown branch action"
	}
	return a, ""
}

func (m Manager) ApplyBranch(ctx context.Context, path, def string, a BranchAction) error {
	b, err := m.Branches(ctx, path, def, a.Kind)
	if err != nil {
		return err
	}
	check, reason := b.Plan(a.BranchOptions)
	if reason != "" {
		return errors.New(reason)
	}
	if check.From != a.From || check.Head != a.Head || check.Target != a.Target || check.LocalOID != a.LocalOID || check.PreviousUpstream != a.PreviousUpstream || check.Upstream != a.Upstream || !slices.Equal(check.Candidates, a.Candidates) {
		return errors.New("branches changed, review again")
	}
	run := func(args ...string) error { _, err := m.command(ctx, a.Kind, path, args...); return err }
	track := func() error { return run("branch", "--set-upstream-to="+originPrefix+a.Upstream, "--", a.Target) }
	switch a.Kind {
	case "clean":
		for _, item := range a.Candidates {
			if err := run("branch", "-d", "--", item.Name); err != nil {
				return err
			}
		}
	case "prune":
		for _, item := range a.Candidates {
			if err := run("update-ref", "--no-deref", "-d", originPrefix+item.Name, item.OID); err != nil {
				return err
			}
		}
	case "upstream":
		return track()
	case "sync":
		return m.Pull(ctx, path)
	case "default", "switch":
		if _, ok := b.Remote[a.Target]; !ok && (a.Upstream != "" || a.LocalOID == "" || a.Pull) {
			return fmt.Errorf("origin/%s unavailable", a.Target)
		}
		if a.LocalOID == "" {
			mode := "--no-track"
			if a.Upstream != "" {
				mode = "--track"
			}
			if err := run("switch", "--no-overwrite-ignore", "--no-recurse-submodules", mode, "-c", a.Target, originPrefix+a.Target); err != nil {
				return err
			}
		} else {
			if a.Target != a.From {
				if err := run("switch", "--no-overwrite-ignore", "--no-recurse-submodules", "--no-guess", "--", a.Target); err != nil {
					return err
				}
			}
			if a.Upstream != "" {
				if err := track(); err != nil {
					return err
				}
			}
		}
		if a.Pull {
			return m.Pull(ctx, path)
		}
	}
	return nil
}
