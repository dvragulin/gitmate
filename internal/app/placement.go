package app

import (
	"context"
	"slices"

	"gitmate/internal/domain"
	"gitmate/internal/workspace"
)

type Placement struct {
	Clone, KeepAssigned, KeepRelative, Custom bool
	Space, Prefix, Path                       string
}

type Destination struct {
	Key            domain.Key
	Project        string
	Change         workspace.Change
	Kept           bool
	Skip, Conflict string
}

type PlacementReview struct {
	Items []Destination
	Free  int64
}

func PlacementSkip(r *domain.Row, clone bool) string {
	switch {
	case r == nil || r.NamespacePath == "":
		return "Project is no longer in the catalog"
	case r.Checking:
		return "Checking"
	case r.Operation != nil && (r.Operation.Status == domain.Pending || r.Operation.Status == domain.Running):
		return "Operation in progress"
	case clone && r.Repo.Present:
		return "Already cloned"
	case clone && r.ProjectID < 0:
		return "No server project"
	case r.Repo.StatusError != "":
		return "Checkout error"
	case !clone && r.WorkspaceOffline && r.Assignment != nil && r.Assignment.Managed:
		return "Offline"
	}
	return ""
}

// ReviewPlacement runs outside the event loop against one immutable snapshot.
// A kept clone destination participates in the same checks as a newly chosen one.
func ReviewPlacement(ctx context.Context, s Snapshot, keys []domain.Key, o Placement) (PlacementReview, error) {
	roots := make(map[string]string)
	for _, w := range s.Workspaces {
		roots[w.Name] = w.Path
	}
	if err := ctx.Err(); err != nil {
		return PlacementReview{}, err
	}
	result := PlacementReview{Free: workspace.FreeSpace(roots[o.Space])}
	unavailable := map[string]bool{}
	rows := make(map[domain.Key]*domain.Row, len(keys))
	paths := make(map[domain.Key]string)
	for _, k := range keys {
		rows[k] = nil
	}
	for i := range s.Rows {
		r := &s.Rows[i]
		if _, ok := rows[r.Key]; ok {
			rows[r.Key] = r
		}
		if r.Assignment != nil {
			paths[r.Key] = r.LocalPath
			if r.Assignment.Managed && r.WorkspaceOffline {
				unavailable[r.Assignment.WorkspacePath] = true
			}
		}
	}
	for _, k := range keys {
		if err := ctx.Err(); err != nil {
			return PlacementReview{}, err
		}
		r := rows[k]
		item := Destination{Key: k, Project: k.String(), Skip: PlacementSkip(r, o.Clone)}
		if r != nil {
			item.Project = r.SourceName() + " / " + r.NamespacePath
			if r.Assignment != nil {
				item.Change.Before = *r.Assignment
				item.Change.From = r.LocalPath
			}
		}
		if item.Skip == "" {
			item.Kept = o.Clone && o.KeepAssigned && r.Assignment != nil
			c := &item.Change
			var err error
			switch {
			case item.Kept:
				c.After = c.Before
			case o.Custom:
				c.After, err = workspace.CustomAssignment(r.Project, c.Before, o.Space, o.Path, len(keys) > 1)
			default:
				c.After, err = workspace.ProposedAssignment(r.Project, c.Before, o.Space, o.Prefix, o.KeepRelative)
			}
			c.After.WorkspacePath = roots[c.After.Workspace]
			switch {
			case err != nil:
				item.Conflict = err.Error()
			case unavailable[c.After.WorkspacePath]:
				item.Conflict = "Workspace offline"
			case c.After.WorkspacePath == "":
				item.Conflict = "Workspace is no longer available"
			default:
				c.To = workspace.AssignmentPath(c.After.WorkspacePath, c.After)
				if !o.Clone && c.To == c.From {
					item.Skip = "Path unchanged"
				} else {
					// A failed or skipped change retains its old assignment. Reserve
					// that source too, so no other target depends on it being released.
					if c.From != "" && c.From != c.To {
						// Real keys always have an instance.
						paths[domain.Key{ProjectID: int64(len(result.Items) + 1)}] = c.From
					}
					paths[k] = c.To
				}
			}
		}
		result.Items = append(result.Items, item)
	}
	conflicts := workspace.PathConflicts("", paths)
	for i := range result.Items {
		if err := ctx.Err(); err != nil {
			return PlacementReview{}, err
		}
		item := &result.Items[i]
		if item.Skip != "" || item.Conflict != "" {
			continue
		}
		if _, ok := conflicts[item.Key]; ok {
			item.Conflict = "Duplicate or overlapping destination"
			continue
		}
		if err := workspace.Probe(&item.Change, o.Clone); err != nil {
			item.Conflict = err.Error()
			continue
		}
		if !o.Clone && item.Change.Before.Managed && !item.Change.Move {
			item.Conflict = "Local checkout is missing"
		}
	}
	return result, nil
}

// Recheck before enqueueing. If even one destination changed, return the
// revised review instead of silently changing the scope of the operation.
func (a *App) SubmitPlacement(ctx context.Context, keys []domain.Key, o Placement, shown PlacementReview) (PlacementReview, bool, error) {
	s, err := a.Snapshot()
	if err != nil {
		return shown, false, err
	}
	fresh, err := ReviewPlacement(ctx, s, keys, o)
	if err != nil {
		return shown, false, err
	}
	if !slices.Equal(shown.Items, fresh.Items) {
		return fresh, false, nil
	}
	plan := workspace.Plan{Kind: "assign", Workspace: o.Space, RequireVacant: true}
	var clone []domain.Key
	for _, item := range fresh.Items {
		if item.Skip != "" || item.Conflict != "" {
			continue
		}
		plan.Changes = append(plan.Changes, item.Change)
		if o.Clone {
			clone = append(clone, item.Key)
		}
	}
	if len(plan.Changes) == 0 {
		return fresh, false, nil
	}
	if err = ctx.Err(); err == nil {
		err = a.Commit(plan, clone)
	}
	return fresh, err == nil, err
}
