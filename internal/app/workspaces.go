package app

import (
	"context"
	"errors"
	"os"

	"gitmate/internal/domain"
	"gitmate/internal/git"
	"gitmate/internal/scheduler"
)

// An empty name scans all configured roots. Serialize discovery with moves
// and deletion so a checkout cannot be registered halfway through a move.
func (a *App) ScanWorkspace(name string) error {
	var failures []error
	matched := false
	for _, root := range a.workspace.Roots() {
		if name != "" && name != root.Name {
			continue
		}
		matched = true
		if name == "" && a.rootOffline(root.Path) {
			continue
		}
		err := a.scheduler.Submit(scheduler.Task{
			Pool: scheduler.Workspace, Name: "scan workspace", Dedup: "workspace:" + root.Path,
			Manual: name != "", Record: true, Progress: root.Name,
			Run: func(ctx context.Context, _ int64) error {
				keys, err := a.workspace.Scan(ctx, root, a.git.InspectOrigin)
				if name != "" {
					_, items, _ := a.workspace.Snapshot()
					keys = nil
					for k, item := range items {
						if item.WorkspacePath == root.Path {
							keys = append(keys, k)
						}
					}
				}
				for _, k := range keys {
					a.refresh(k)
				}
				a.checkRoots()
				return err
			}})
		if err != nil && !errors.Is(err, scheduler.ErrDuplicate) {
			failures = append(failures, err)
		}
	}
	if !matched {
		return errors.New("unknown workspace")
	}
	return errors.Join(failures...)
}

func (a *App) rootOffline(path string) bool {
	a.scanMu.Lock()
	defer a.scanMu.Unlock()
	return a.offlineRoots[path]
}

func (a *App) checkRoots() {
	offline := map[string]bool{}
	for _, r := range a.workspace.Roots() {
		info, err := os.Lstat(r.Path)
		if err != nil || !info.IsDir() {
			offline[r.Path] = true
		}
	}
	a.scanMu.Lock()
	a.offlineRoots = offline
	a.scanMu.Unlock()
}

func (a *App) project(ctx context.Context, key domain.Key) (domain.Project, error) {
	if key.ProjectID >= 0 {
		return a.store.Project(ctx, key)
	}
	item, ok := a.workspace.Get(key)
	if !ok {
		return domain.Project{}, errors.New("checkout no longer assigned")
	}
	remote := a.remoteKey(item)
	if remote.Instance == "" {
		return assignedProject(item), nil
	}
	p, err := a.store.Project(ctx, remote)
	p.Key = key
	return p, err
}

func (a *App) remoteKey(item domain.Assignment) domain.Key {
	a.snapshotMu.Lock()
	defer a.snapshotMu.Unlock()
	return a.cachedRows.origins[git.OriginKey(item.Origin)]
}

func (a *App) source(key domain.Key) string {
	if key.ProjectID >= 0 {
		return key.Instance
	}
	item, ok := a.workspace.Get(key)
	if !ok {
		return ""
	}
	return a.remoteKey(item).Instance
}
