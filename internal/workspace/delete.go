package workspace

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"gitmate/internal/config"
	"gitmate/internal/domain"
)

const deletePrefix = ".gitmate-delete-"

// DeleteTarget pins the directory shown to the user, not just its pathname.
type DeleteTarget struct {
	Assignment domain.Assignment
	Path       string
	ID         identity
}

func (t DeleteTarget) Missing() bool { return t.ID == (identity{}) }

type deletion struct {
	Target      DeleteTarget
	Staged      string
	OperationID int64
}

func (w *Workspace) deleteJournal(k domain.Key) string {
	return filepath.Join(w.paths.Dir, fmt.Sprintf("delete-%s-%d.yaml", k.Instance, k.ProjectID))
}

func (w *Workspace) DeleteTarget(key domain.Key) (DeleteTarget, error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.deleteTarget(key)
}

func (w *Workspace) deleteTarget(key domain.Key) (DeleteTarget, error) {
	if w.blocked != nil {
		return DeleteTarget{}, w.blocked
	}
	a, ok := w.items[key]
	if !ok {
		return DeleteTarget{}, errors.New("no assigned checkout")
	}
	path := w.Path(a)
	present, err := w.checkPath(path)
	if err != nil {
		return DeleteTarget{}, err
	}
	if !present && !a.Managed {
		return DeleteTarget{}, fmt.Errorf("checkout missing: %s", path)
	}
	if collision(path, w.paths.Dir) {
		return DeleteTarget{}, errors.New("checkout overlaps the GitMate configuration directory")
	}
	for _, journal := range []string{w.cloneJournal(key), w.deleteJournal(key)} {
		if _, err := os.Lstat(journal); err == nil {
			return DeleteTarget{}, fmt.Errorf("unresolved checkout journal: %s", journal)
		} else if !errors.Is(err, os.ErrNotExist) {
			return DeleteTarget{}, err
		}
	}
	if !present {
		return DeleteTarget{Assignment: a, Path: path}, nil
	}
	id, err := directoryID(path)
	if err != nil {
		return DeleteTarget{}, err
	}
	return DeleteTarget{a, path, id}, nil
}

// Check the tree before the irreversible step. WalkDir never follows symlinks.
func (t DeleteTarget) checkContents(ctx context.Context, markers map[string]bool) error {
	return filepath.WalkDir(t.Path, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if strings.EqualFold(d.Name(), ".git") && filepath.Dir(path) != t.Path {
			// Only the exact gitfiles reviewed for registered submodules are allowed.
			if markers[path] && d.Type().IsRegular() {
				return nil
			}
			return fmt.Errorf("nested Git checkout: %s", path)
		}
		if !d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok || uint64(st.Dev) != t.ID.Device {
			return fmt.Errorf("cannot delete across filesystems: %s", path)
		}
		return nil
	})
}

// The scheduler holds this project's resource until cleanup finishes. Move the
// exact directory to a private name first so a new checkout at Path is untouched.
func (w *Workspace) DeleteCheckout(ctx context.Context, t DeleteTarget, operationID int64, markers map[string]bool, verify func() error) error {
	if t.Missing() {
		// A missing checkout can only be forgotten. Never remove a directory
		// that appeared after the user reviewed the missing path.
		w.mu.Lock()
		defer w.mu.Unlock()
		current, err := w.deleteTarget(t.Assignment.Key)
		if err != nil {
			return err
		}
		if current != t {
			return errors.New("checkout changed since confirmation")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return w.forgetCheckout(t.Assignment.Key)
	}
	current, err := w.DeleteTarget(t.Assignment.Key)
	if err != nil {
		return err
	}
	if current != t {
		return errors.New("checkout changed since confirmation")
	}
	if err := t.checkContents(ctx, markers); err != nil {
		return err
	}
	if err := verify(); err != nil {
		return err
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	d := deletion{Target: t, Staged: filepath.Join(filepath.Dir(t.Path), fmt.Sprintf("%s%x", deletePrefix, nonce)), OperationID: operationID}
	if err := w.stageDelete(ctx, d); err != nil {
		return err
	}
	id, err := directoryID(d.Staged)
	if err != nil || id != t.ID {
		return fmt.Errorf("cannot verify staged directory: %s", d.Staged)
	}
	if err := os.RemoveAll(d.Staged); err != nil {
		return fmt.Errorf("incomplete deletion, inspect %s: %w", d.Staged, err)
	}
	if err := config.SyncDir(filepath.Dir(t.Path)); err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	_, err = w.finishDelete(d)
	return err
}

func (w *Workspace) stageDelete(ctx context.Context, d deletion) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	key := d.Target.Assignment.Key
	current, err := w.deleteTarget(key)
	if err != nil {
		return err
	}
	if current != d.Target {
		return errors.New("checkout changed since confirmation")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := config.WriteYAML(w.deleteJournal(key), d); err != nil {
		return err
	}
	if err := renameDirectory(current.Path, d.Staged, current.ID); err != nil {
		_, reconcile := w.finishDelete(d)
		return errors.Join(err, reconcile)
	}
	return nil
}

// Recovery only reconciles metadata. Never resume recursive removal on startup.
func (w *Workspace) finishDelete(d deletion) (bool, error) {
	t := d.Target
	a, ok := w.items[t.Assignment.Key]
	if !ok {
		// The assignment was already removed before the journal was cleared.
		a = t.Assignment
	}
	if a != t.Assignment || !config.ValidInstance(a.Instance) || a.ProjectID == 0 || !config.ValidSegment(a.Workspace) || !validRelative(a.RelativePath) || t.Path != w.Path(a) || t.Missing() ||
		filepath.Dir(d.Staged) != filepath.Dir(t.Path) || !strings.HasPrefix(filepath.Base(d.Staged), deletePrefix) {
		return false, errors.New("cannot verify interrupted checkout deletion")
	}
	if _, err := os.Lstat(d.Staged); err == nil {
		return false, fmt.Errorf("interrupted deletion of %s, inspect remaining files at %s", t.Path, d.Staged)
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	id, err := directoryID(t.Path)
	if err == nil && id == t.ID {
		return false, removeJournal(w.deleteJournal(a.Key))
	}
	if !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("checkout changed during deletion: %s", t.Path)
	}
	if ok {
		if err := w.forgetCheckout(a.Key); err != nil {
			return false, err
		}
	}
	return true, removeJournal(w.deleteJournal(a.Key))
}

func (w *Workspace) forgetCheckout(key domain.Key) error {
	items := maps.Clone(w.items)
	delete(items, key)
	return w.savePreferences(items, w.visibility)
}
