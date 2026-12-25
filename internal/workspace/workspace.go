package workspace

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"

	"gitmate/internal/config"
	"gitmate/internal/domain"
)

type assignmentsFile struct {
	Version        int                 `yaml:"version"`
	Assignments    []domain.Assignment `yaml:"assignments"`
	HiddenProjects []domain.Key        `yaml:"hidden_projects,omitempty"`
	HideArchived   bool                `yaml:"hide_archived,omitempty"`
}

type Visibility struct {
	HiddenProjects map[domain.Key]bool
	HideArchived   bool
	Revision       uint64
}

func (v Visibility) clone() Visibility {
	v.HiddenProjects = maps.Clone(v.HiddenProjects)
	return v
}

type Workspace struct {
	roots      atomic.Pointer[[]config.Workspace]
	paths      config.Paths
	mu         sync.RWMutex
	cfg        config.Config
	items      map[domain.Key]domain.Assignment
	visibility Visibility
	blocked    error
}

func Open(cfg config.Config, paths config.Paths) (*Workspace, error) {
	roots, err := expand(cfg.Workspaces)
	if err != nil {
		return nil, err
	}
	if err := config.EnsureYAML(paths.Assignments, assignmentsFile{Version: 1}); err != nil {
		return nil, err
	}
	if err := config.PrivateFile(paths.Assignments); err != nil {
		return nil, err
	}
	return readAssignments(cfg, paths, roots)
}

// ReadSnapshot reads saved assignments and visibility without probing workspace directories.
func ReadSnapshot(cfg config.Config, paths config.Paths) ([]config.Workspace, map[domain.Key]domain.Assignment, Visibility, error) {
	roots, err := expandedPaths(cfg.Workspaces)
	if err != nil {
		return nil, nil, Visibility{}, err
	}
	w, err := readAssignments(cfg, paths, roots)
	if err != nil {
		return nil, nil, Visibility{}, err
	}
	return roots, w.items, w.visibility, nil
}

func readAssignments(cfg config.Config, paths config.Paths, roots []config.Workspace) (*Workspace, error) {
	w := &Workspace{paths: paths, cfg: cfg, items: make(map[domain.Key]domain.Assignment)}
	w.roots.Store(&roots)
	file := assignmentsFile{Version: 1}
	if err := config.ReadExistingYAML(paths.Assignments, &file); err != nil {
		return nil, err
	}
	if file.Version != 1 {
		return nil, fmt.Errorf("unsupported assignments.yaml version %d", file.Version)
	}
	for _, a := range file.Assignments {
		if a.WorkspacePath == "" {
			return nil, fmt.Errorf("assignment %s is missing workspace_path", a.Key)
		}
		i := slices.IndexFunc(roots, func(r config.Workspace) bool { return r.Path == a.WorkspacePath })
		if i < 0 {
			continue
		}
		a.Workspace = roots[i].Name
		if !config.ValidInstance(a.Instance) || a.ProjectID == 0 || (a.ProjectID < 0 && (a.Instance != "local" || a.LocalOnly != (a.Origin == ""))) ||
			!config.ValidSegment(a.Workspace) || !validRelative(a.RelativePath) ||
			(a.NamespaceRoot != "" && !validRelative(a.NamespaceRoot)) || (a.ProjectPath != "" && !validRelative(a.ProjectPath)) {
			return nil, fmt.Errorf("invalid assignment %s", a.Key)
		}
		if _, ok := w.items[a.Key]; ok {
			return nil, fmt.Errorf("duplicate assignment %s", a.Key)
		}
		w.items[a.Key] = a
	}
	w.visibility = Visibility{HiddenProjects: make(map[domain.Key]bool, len(file.HiddenProjects)), HideArchived: file.HideArchived}
	for _, key := range file.HiddenProjects {
		if !config.ValidInstance(key.Instance) || key.ProjectID == 0 {
			return nil, fmt.Errorf("invalid hidden project %s", key)
		}
		w.visibility.HiddenProjects[key] = true
	}
	if err := w.validateCollisions(w.items); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *Workspace) Get(key domain.Key) (domain.Assignment, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	a, ok := w.items[key]
	return a, ok
}

func (w *Workspace) Snapshot() ([]config.Workspace, map[domain.Key]domain.Assignment, Visibility) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.Roots(), maps.Clone(w.items), w.visibility.clone()
}

// Checkouts maps server projects without a direct assignment to their scanned copies.
type Checkouts map[domain.Key][]domain.Key

// Resolve translates server preferences to visible row IDs on a detached snapshot.
func (links Checkouts) Resolve(v Visibility) Visibility {
	links.expand(v, nil)
	return v
}

// When restoring a selection, split only the server preferences it touches.
// Unselected siblings stay hidden in the same atomic write.
func (links Checkouts) expand(v Visibility, selected map[domain.Key]bool) {
	for project, keys := range links {
		if !v.HiddenProjects[project] {
			continue
		}
		if selected != nil && !slices.ContainsFunc(keys, func(k domain.Key) bool { return selected[k] }) {
			continue
		}
		delete(v.HiddenProjects, project)
		for _, key := range keys {
			v.HiddenProjects[key] = true
		}
	}
}

func (w *Workspace) SetHidden(keys []domain.Key, hidden bool, links Checkouts) (Visibility, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	next := w.visibility.clone()
	if !hidden && len(links) != 0 {
		selected := make(map[domain.Key]bool, len(keys))
		for _, k := range keys {
			selected[k] = true
		}
		links.expand(next, selected)
	}
	changed := false
	for _, key := range keys {
		if !config.ValidInstance(key.Instance) || key.ProjectID == 0 {
			return Visibility{}, fmt.Errorf("invalid project %s", key)
		}
		if next.HiddenProjects[key] == hidden {
			continue
		}
		if hidden {
			next.HiddenProjects[key] = true
		} else {
			delete(next.HiddenProjects, key)
		}
		changed = true
	}
	if !changed {
		return next, nil
	}
	return w.saveVisibility(next)
}

func (w *Workspace) SetHideArchived(hidden bool) (Visibility, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.visibility.HideArchived == hidden {
		return w.visibility.clone(), nil
	}
	next := w.visibility
	next.HideArchived = hidden
	return w.saveVisibility(next)
}

func (w *Workspace) saveVisibility(next Visibility) (Visibility, error) {
	if w.blocked != nil {
		return Visibility{}, w.blocked
	}
	next.Revision++
	if err := w.savePreferences(w.items, next); err != nil {
		return Visibility{}, err
	}
	return next.clone(), nil
}

func (w *Workspace) savePreferences(items map[domain.Key]domain.Assignment, visibility Visibility) error {
	file := assignmentsFile{Version: 1, Assignments: make([]domain.Assignment, 0, len(items)), HideArchived: visibility.HideArchived}
	for _, a := range items {
		file.Assignments = append(file.Assignments, a)
	}
	slices.SortFunc(file.Assignments, func(a, b domain.Assignment) int { return compareKeys(a.Key, b.Key) })
	for key := range visibility.HiddenProjects {
		file.HiddenProjects = append(file.HiddenProjects, key)
	}
	slices.SortFunc(file.HiddenProjects, compareKeys)
	if err := config.WriteYAML(w.paths.Assignments, file); err != nil {
		return err
	}
	w.items, w.visibility = items, visibility
	return nil
}

func compareKeys(a, b domain.Key) int {
	if order := cmp.Compare(a.Instance, b.Instance); order != 0 {
		return order
	}
	return cmp.Compare(a.ProjectID, b.ProjectID)
}

type Change struct {
	Before, After domain.Assignment
	From, To      string
	Move          bool
	ID            identity
}

type Plan struct {
	OperationID     int64
	Kind, Workspace string
	RequireVacant   bool `yaml:"require_vacant,omitempty"`
	Changes         []Change
}

type ValidateRepo func(path string, a domain.Assignment, moving bool) error

func (w *Workspace) Assign(projects []domain.Project, space, namespace string, keep bool) (Plan, error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.blocked != nil {
		return Plan{}, w.blocked
	}
	if w.resolve(space) == "" {
		return Plan{}, fmt.Errorf("workspace %q not found", space)
	}
	plan := Plan{Kind: "assign", Workspace: space}
	for _, p := range projects {
		a := w.items[p.Key]
		next, err := ProposedAssignment(p, a, space, namespace, keep)
		if err != nil {
			return Plan{}, fmt.Errorf("%s: %w", p.Key, err)
		}
		next.WorkspacePath = w.resolve(space)
		plan.Changes = append(plan.Changes, Change{Before: a, After: next})
	}
	return w.checkPlan(plan)
}

func (w *Workspace) checkPlan(plan Plan) (Plan, error) {
	plan.Changes = slices.Clone(plan.Changes)
	items := maps.Clone(w.items)
	for i, change := range plan.Changes {
		if root := w.resolve(change.After.Workspace); root == "" || root != change.After.WorkspacePath || !validRelative(change.After.RelativePath) {
			return Plan{}, errors.New("workspace changed, retry the operation")
		}
		k := change.After.Key
		if items[k] != change.Before {
			return Plan{}, fmt.Errorf("assignment %s changed. Retry the operation", k)
		}
		items[k] = change.After
		change.To = w.Path(change.After)
		if change.Before.RelativePath != "" {
			change.From = w.Path(change.Before)
		}
		if change.From != change.To || plan.RequireVacant {
			if change.From != "" && change.From != change.To && collision(change.From, change.To) {
				return Plan{}, fmt.Errorf("source and destination paths conflict: %s → %s", change.From, change.To)
			}
			if exists, err := w.checkPath(change.To); err != nil {
				return Plan{}, err
			} else if exists && (change.From != "" || plan.RequireVacant) {
				return Plan{}, fmt.Errorf("destination directory already exists: %s", change.To)
			}
			if change.From != "" && change.From != change.To {
				present, err := w.checkPath(change.From)
				if err != nil {
					return Plan{}, err
				}
				change.Move = present
			}
		}
		plan.Changes[i] = change
	}
	if err := w.validateCollisions(items); err != nil {
		return Plan{}, err
	}
	return plan, nil
}

func (w *Workspace) validateCollisions(items map[domain.Key]domain.Assignment) error {
	paths := make(map[domain.Key]string, len(items))
	for k, item := range items {
		paths[k] = w.Path(item)
	}
	for key, other := range PathConflicts("", paths) {
		if config.Fold(paths[key]) == config.Fold(paths[other]) {
			return fmt.Errorf("path collision between %s and %s: %s", key, other, paths[key])
		}
		return fmt.Errorf("paths overlap for %s and %s: %s", key, other, paths[key])
	}
	return nil
}

func (w *Workspace) Commit(ctx context.Context, plan Plan, validate ValidateRepo) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.blocked != nil {
		return w.blocked
	}
	checked, err := w.checkPlan(plan)
	if err != nil {
		return err
	}
	for i, change := range checked.Changes {
		if _, err := os.Lstat(w.deleteJournal(change.After.Key)); err == nil {
			return errors.New("an interrupted deletion requires review")
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if change.Move != plan.Changes[i].Move {
			return fmt.Errorf("local checkout appeared or disappeared: %s", change.From)
		}
		if change.Move {
			change.ID, err = directoryID(change.From)
			if err != nil {
				return err
			}
			if prior := plan.Changes[i].ID; prior != (identity{}) && change.ID != prior {
				return fmt.Errorf("source directory changed: %s", change.From)
			}
			if err := validate(change.From, change.Before, true); err != nil {
				return err
			}
		} else if exists, err := w.checkPath(change.To); err != nil {
			return err
		} else if exists {
			if err := validate(change.To, change.After, false); err != nil {
				return err
			}
		}
		checked.Changes[i] = change
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Lstat(w.paths.Journal); err == nil {
		return fmt.Errorf("a recovery journal already exists: %s", w.paths.Journal)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := config.WriteYAML(w.paths.Journal, checked); err != nil {
		return err
	}
	for _, change := range checked.Changes {
		if err = ctx.Err(); err != nil {
			break
		}
		if change.Move {
			if _, err = w.checkPath(change.To); err == nil {
				err = renameDirectory(change.From, change.To, change.ID)
			}
			if err != nil {
				break
			}
		}
	}
	_, recoveryErr := w.applyPlan(checked)
	if recoveryErr != nil {
		w.blocked = fmt.Errorf("could not reconcile %s: %w", w.paths.Journal, recoveryErr)
	}
	return errors.Join(err, recoveryErr)
}

func (w *Workspace) applyPlan(plan Plan) (bool, error) {
	items := maps.Clone(w.items)
	completed := true
	for _, c := range plan.Changes {
		if !c.Move {
			continue
		}
		dst, dstErr := directoryID(c.To)
		src, srcErr := directoryID(c.From)
		switch {
		case dstErr == nil && dst == c.ID && errors.Is(srcErr, os.ErrNotExist):
			items[c.After.Key] = c.After
		case srcErr == nil && src == c.ID && dst != c.ID:
			items[c.Before.Key] = c.Before
			completed = false
		default:
			return false, fmt.Errorf("could not determine the location of %s (%s → %s)", c.After.Key, c.From, c.To)
		}
	}
	if completed {
		for _, c := range plan.Changes {
			items[c.After.Key] = c.After
		}
	}
	if err := w.savePreferences(items, w.visibility); err != nil {
		return false, err
	}
	return completed, removeJournal(w.paths.Journal)
}

func removeJournal(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return config.SyncDir(filepath.Dir(path))
}

func (w *Workspace) SaveUI(expected, next config.UI, before, after config.Launchers) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return config.UpdateUI(w.paths.Config, expected, next, before, after)
}
