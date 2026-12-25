package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"gitmate/internal/config"
)

func expandedPaths(raw []config.Workspace) ([]config.Workspace, error) {
	roots := slices.Clone(raw)
	for i, r := range roots {
		path, err := config.ExpandRoot(r.Path)
		if err != nil {
			return nil, err
		}
		roots[i].Path = path
	}
	return roots, nil
}

func expand(raw []config.Workspace) ([]config.Workspace, error) {
	roots, err := expandedPaths(raw)
	if err != nil {
		return nil, err
	}
	for _, root := range roots {
		path := root.Path
		if fd, err := openDir(path, false); err == nil {
			_ = os.NewFile(uintptr(fd), path).Close()
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	return roots, nil
}

func (w *Workspace) Roots() []config.Workspace { return slices.Clone(*w.roots.Load()) }

func (w *Workspace) resolve(name string) string {
	for _, r := range *w.roots.Load() {
		if r.Name == name {
			return r.Path
		}
	}
	return ""
}

// Root is a display prefix only. Scans always start inside individual roots.
func (w *Workspace) Root() string {
	roots := *w.roots.Load()
	if len(roots) == 1 {
		return roots[0].Path
	}
	parent := filepath.Dir(roots[0].Path)
	if parent == "/" {
		return ""
	}
	for _, r := range roots {
		if filepath.Dir(r.Path) != parent {
			return ""
		}
	}
	return parent
}

func (w *Workspace) CreateWorkspace(name, path string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.saveRoots(append(slices.Clone(w.cfg.Workspaces), config.Workspace{Name: name, Path: path}))
}

func (w *Workspace) EditWorkspace(name, next, path string) error {
	return w.editRoot(name, func(roots []config.Workspace, i int) []config.Workspace {
		roots[i].Name = next
		if path != w.resolve(name) {
			roots[i].Path = path
		}
		return roots
	})
}

func (w *Workspace) DefaultWorkspace(name string) error {
	return w.editRoot(name, func(roots []config.Workspace, i int) []config.Workspace {
		for j := range roots {
			roots[j].Default = i == j
		}
		return roots
	})
}

func (w *Workspace) DeleteWorkspace(name string) error {
	return w.editRoot(name, func(roots []config.Workspace, i int) []config.Workspace {
		def := roots[i].Default
		roots = slices.Delete(roots, i, i+1)
		if def && len(roots) > 0 {
			roots[0].Default = true
		}
		return roots
	})
}

func (w *Workspace) editRoot(name string, edit func([]config.Workspace, int) []config.Workspace) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	for i, r := range w.cfg.Workspaces {
		if r.Name == name {
			return w.saveRoots(edit(slices.Clone(w.cfg.Workspaces), i))
		}
	}
	return fmt.Errorf("unknown workspace %q", name)
}

func (w *Workspace) saveRoots(next []config.Workspace) error {
	if w.blocked != nil {
		return w.blocked
	}
	roots, err := expand(next)
	if err != nil {
		return err
	}
	// Do not detach a checkout between staging and publishing (or deleting)
	// its directory. Both operations leave a journal while the lock is free.
	for k, a := range w.items {
		if slices.ContainsFunc(roots, func(r config.Workspace) bool { return r.Name == a.Workspace && r.Path == a.WorkspacePath }) {
			continue
		}
		for _, journal := range []string{w.cloneJournal(k), w.deleteJournal(k)} {
			if _, err := os.Lstat(journal); err == nil {
				return errors.New("workspace has an unfinished operation")
			} else if !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	if err = config.UpdateWorkspaces(w.paths.Config, w.cfg.Workspaces, next); err != nil {
		return err
	}
	w.cfg.Workspaces = next
	w.roots.Store(&roots)
	changed := false
	for key, a := range w.items {
		i := slices.IndexFunc(roots, func(r config.Workspace) bool { return r.Path == a.WorkspacePath })
		if i < 0 {
			changed = true
			delete(w.items, key)
			continue
		}
		if a.Workspace == roots[i].Name {
			continue
		}
		changed = true
		a.Workspace = roots[i].Name
		w.items[key] = a
	}
	if changed {
		return w.savePreferences(w.items, w.visibility)
	}
	return nil
}
