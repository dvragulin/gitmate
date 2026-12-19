package workspace

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"

	"gitmate/internal/config"
	"gitmate/internal/domain"
)

type InspectOrigin func(context.Context, string) (string, error)

// Scan visits only directories below the configured root. A checkout is a
// leaf, including linked worktrees and submodules with a .git file.
func (w *Workspace) Scan(ctx context.Context, root config.Workspace, inspect InspectOrigin) ([]domain.Key, error) {
	if root.Path != w.resolve(root.Name) {
		return nil, errors.New("workspace changed")
	}
	_, items, _ := w.Snapshot()
	known := make(map[string]bool, len(items))
	for _, a := range items {
		known[config.Fold(w.Path(a))] = true
	}
	var found []domain.Assignment
	var problems []error
	var walk func(string) error
	walk = func(path string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		fd, err := openDir(path, false)
		if err != nil {
			return err
		}
		dir := os.NewFile(uintptr(fd), path)
		entries, err := dir.ReadDir(-1)
		_ = dir.Close()
		if err != nil {
			return err
		}
		for _, e := range entries {
			if !strings.EqualFold(e.Name(), ".git") {
				continue
			}
			if path == root.Path || !e.IsDir() || e.Name() != ".git" || known[config.Fold(path)] {
				return nil
			}
			rel, err := filepath.Rel(root.Path, path)
			if err != nil {
				return err
			}
			if present, err := w.checkPath(path); err != nil || !present {
				return err
			}
			origin, err := inspect(ctx, path)
			if err != nil {
				return fmt.Errorf("cannot inspect checkout %s", path)
			}
			found = append(found, domain.Assignment{Workspace: root.Name, WorkspacePath: root.Path, RelativePath: filepath.ToSlash(rel), Managed: true, LocalOnly: origin == "", Origin: origin})
			return nil
		}
		for _, e := range entries {
			name := e.Name()
			if !e.IsDir() || !config.ValidSegment(name) || strings.HasPrefix(name, clonePrefix) || strings.HasPrefix(name, deletePrefix) {
				continue
			}
			if err := walk(filepath.Join(path, name)); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				problems = append(problems, err)
			}
		}
		return nil
	}
	if err := walk(root.Path); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	keys, err := w.register(root, found)
	return keys, errors.Join(err, errors.Join(problems...))
}

// Local IDs are separate from positive provider IDs. They remain stable
// through moves and never collapse two checkouts of the same origin.
func (w *Workspace) register(root config.Workspace, found []domain.Assignment) ([]domain.Key, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.blocked != nil {
		return nil, w.blocked
	}
	if root.Path != w.resolve(root.Name) {
		return nil, errors.New("workspace changed during scan")
	}
	if len(found) == 0 {
		return nil, nil
	}
	items := maps.Clone(w.items)
	paths := make(map[domain.Key]string, len(items)+len(found))
	for k, a := range items {
		paths[k] = w.Path(a)
	}
	for i := range found {
		key := domain.Key{Instance: "local"}
		for key.ProjectID == 0 || paths[key] != "" || w.visibility.HiddenProjects[key] {
			key.ProjectID = -1 - rand.Int64()
		}
		found[i].Key = key
		paths[key] = w.Path(found[i])
	}
	conflicts := PathConflicts("", paths)
	var keys []domain.Key
	for _, a := range found {
		if _, conflict := conflicts[a.Key]; conflict {
			continue
		}
		items[a.Key] = a
		keys = append(keys, a.Key)
	}
	if len(keys) > 0 {
		if err := w.savePreferences(items, w.visibility); err != nil {
			return nil, err
		}
	}
	return keys, nil
}
