package workspace

import (
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"gitmate/internal/config"
	"gitmate/internal/domain"
	"golang.org/x/sys/unix"
)

const clonePrefix = ".gitmate-clone-"

type Clone struct {
	OperationID       int64
	Assignment        domain.Assignment
	Container, Target string
	Owner, Ready      identity
}

func (c Clone) Source() string { return filepath.Join(c.Container, "repository") }

func (w *Workspace) cloneJournal(key domain.Key) string {
	return filepath.Join(w.paths.Dir, fmt.Sprintf("clone-%s-%d.yaml", key.Instance, key.ProjectID))
}

func (w *Workspace) PrepareClone(key domain.Key, operationID int64, origin string) (Clone, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	var c Clone
	if w.blocked != nil {
		return c, w.blocked
	}
	a, ok := w.items[key]
	if !ok {
		return c, errors.New("assign a workspace to this project")
	}
	if _, err := os.Lstat(w.deleteJournal(key)); err == nil {
		return c, errors.New("an interrupted deletion requires review")
	} else if !errors.Is(err, os.ErrNotExist) {
		return c, err
	}
	journal := w.cloneJournal(key)
	if _, err := os.Lstat(journal); err == nil {
		return c, fmt.Errorf("a journal remains for the interrupted clone: %s", journal)
	} else if !errors.Is(err, os.ErrNotExist) {
		return c, err
	}
	target := w.Path(a)
	for other, assignment := range w.items {
		if other != key && collision(w.Path(assignment), target) {
			return c, fmt.Errorf("path conflicts with assignment %s: %s", other, target)
		}
	}
	exists, err := w.checkPath(target)
	if err != nil {
		return c, err
	}
	if exists {
		return c, fmt.Errorf("destination directory already exists: %s", target)
	}
	parent := filepath.Dir(target)
	fd, err := openDir(parent, true)
	if err != nil {
		return c, err
	}
	defer unix.Close(fd)
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return c, err
	}
	base := fmt.Sprintf("%s%x", clonePrefix, id)
	a.Managed, a.Origin = true, origin
	c = Clone{OperationID: operationID, Assignment: a, Container: filepath.Join(parent, base), Target: target}
	if err := config.WriteYAML(journal, c); err != nil {
		return c, err
	}
	if err := unix.Mkdirat(fd, base, 0700); err != nil {
		return c, errors.Join(err, removeJournal(journal))
	}
	c.Owner, err = directoryID(c.Container)
	if err != nil {
		return c, err
	}
	if err := config.WriteYAML(journal, c); err != nil {
		return c, err
	}
	return c, nil
}

func (w *Workspace) PublishClone(c Clone) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.blocked != nil {
		return w.blocked
	}
	target, err := w.checkPath(c.Target)
	if err != nil {
		return err
	}
	if target {
		return fmt.Errorf("destination directory already exists: %s", c.Target)
	}
	c.Ready, err = directoryID(c.Source())
	if err != nil {
		return err
	}
	journal := w.cloneJournal(c.Assignment.Key)
	if err := config.WriteYAML(journal, c); err != nil {
		return err
	}
	err = renameDirectory(c.Source(), c.Target, c.Ready)
	_, recoverErr := w.finishClone(c)
	return errors.Join(err, recoverErr)
}

func (w *Workspace) AbandonClone(c Clone) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	// Reload the journal because publish may have completed the rename
	// before reporting a disk or persistence error.
	path := w.cloneJournal(c.Assignment.Key)
	if err := config.ReadYAML(path, &c); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	_, err := w.finishClone(c)
	return err
}

func (w *Workspace) finishClone(c Clone) (bool, error) {
	published := false
	if c.Ready != (identity{}) {
		id, err := directoryID(c.Target)
		if err == nil && id == c.Ready {
			items := maps.Clone(w.items)
			items[c.Assignment.Key] = c.Assignment
			if err := w.savePreferences(items, w.visibility); err != nil {
				return false, err
			}
			published = true
		} else if src, srcErr := directoryID(c.Source()); srcErr != nil || src != c.Ready {
			return false, fmt.Errorf("could not verify the location of clone %s", c.Target)
		}
	}
	id, err := directoryID(c.Container)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return published, err
	case c.Owner != (identity{}) && id == c.Owner:
		if err := os.RemoveAll(c.Container); err != nil {
			return published, err
		}
		if err := config.SyncDir(filepath.Dir(c.Container)); err != nil {
			return published, err
		}
	default:
		return published, fmt.Errorf("temporary directory requires manual review: %s", c.Container)
	}
	return published, removeJournal(w.cloneJournal(c.Assignment.Key))
}

type Recovery struct {
	OperationID int64
	Completed   bool
	Message     string
}

func (w *Workspace) Recover() []Recovery {
	w.mu.Lock()
	defer w.mu.Unlock()
	var result []Recovery
	var plan Plan
	err := config.ReadYAML(w.paths.Journal, &plan)
	if err == nil {
		for _, c := range plan.Changes {
			if c.To != w.Path(c.After) || c.Move && c.From != w.Path(c.Before) {
				err = errors.New("the recovery journal refers to a different workspace path")
				break
			}
			for _, path := range []string{c.From, c.To} {
				if path != "" {
					if _, err = w.checkPath(path); err != nil {
						break
					}
				}
			}
			if err != nil {
				break
			}
		}
		if err == nil {
			var complete bool
			complete, err = w.applyPlan(plan)
			result = append(result, recovery(plan.OperationID, complete, err))
		}
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		w.blocked = fmt.Errorf("the workspace journal requires manual review (%s): %w", w.paths.Journal, err)
		result = append(result, Recovery{Message: w.blocked.Error()})
		return result
	}
	entries, err := os.ReadDir(w.paths.Dir)
	if err != nil {
		return append(result, Recovery{Message: err.Error()})
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "delete-") && filepath.Ext(entry.Name()) == ".yaml" {
			var d deletion
			path := filepath.Join(w.paths.Dir, entry.Name())
			err := config.ReadYAML(path, &d)
			done := false
			if err == nil && path != w.deleteJournal(d.Target.Assignment.Key) {
				err = errors.New("invalid deletion journal name")
			}
			if err == nil {
				done, err = w.finishDelete(d)
			}
			result = append(result, recovery(d.OperationID, done, err))
			continue
		}
		if !strings.HasPrefix(entry.Name(), "clone-") || filepath.Ext(entry.Name()) != ".yaml" {
			continue
		}
		var c Clone
		err := config.ReadYAML(filepath.Join(w.paths.Dir, entry.Name()), &c)
		if err == nil {
			if entry.Name() != filepath.Base(w.cloneJournal(c.Assignment.Key)) ||
				!config.ValidInstance(c.Assignment.Instance) || c.Assignment.ProjectID <= 0 ||
				c.Target != w.Path(c.Assignment) || filepath.Dir(c.Container) != filepath.Dir(c.Target) ||
				!strings.HasPrefix(filepath.Base(c.Container), clonePrefix) {
				err = errors.New("could not verify ownership of the temporary clone directory")
			} else if _, err = w.checkPath(c.Container); err == nil {
				_, err = w.checkPath(c.Target)
			}
		}
		completed := false
		if err == nil {
			completed, err = w.finishClone(c)
		}
		result = append(result, recovery(c.OperationID, completed, err))
	}
	return result
}

func recovery(id int64, complete bool, err error) Recovery {
	message := "Interrupted operation checked. Restart it manually to continue."
	if complete {
		message = "Operation result recovered from the filesystem."
	}
	if err != nil {
		message = err.Error()
	}
	return Recovery{OperationID: id, Completed: complete && err == nil, Message: message}
}
