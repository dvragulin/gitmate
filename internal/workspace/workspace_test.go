package workspace

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"gitmate/internal/config"
	"gitmate/internal/domain"
)

func setup(t *testing.T) (*Workspace, config.Config, config.Paths) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "xdg"))
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := paths.Lock()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unlock)
	cfg := config.Defaults()
	cfg.Workspaces = []config.Workspace{{Name: "source", Path: filepath.Join(root, "workspace", "source"), Default: true}, {Name: "dest", Path: filepath.Join(root, "workspace", "dest"), Default: false}}
	if err := config.WriteYAML(paths.Config, cfg); err != nil {
		t.Fatal(err)
	}
	w, err := Open(cfg, paths)
	if err != nil {
		t.Fatal(err)
	}
	return w, cfg, paths
}

func TestPathCollisions(t *testing.T) {
	w, _, _ := setup(t)
	a := domain.Project{Key: domain.Key{Instance: "one", ProjectID: 1}, NamespacePath: "top/sub/Repo"}
	b := domain.Project{Key: domain.Key{Instance: "two", ProjectID: 1}, NamespacePath: "top/sub/repo"}
	if _, err := Relative("../foo", ""); err == nil {
		t.Fatal("accepted traversal")
	}
	if _, err := Relative("top/.git/project", ""); err == nil {
		t.Fatal("accepted .git component")
	}
	if _, err := Relative("top/deep/Repo", "top/de"); err == nil {
		t.Fatal("accepted partial namespace")
	}
	path, err := Relative(a.NamespacePath, "top")
	if err != nil || path != "sub/Repo" {
		t.Fatalf("relative=%q err=%v", path, err)
	}
	if _, err := w.Assign([]domain.Project{a, b}, "source", "top", false); err == nil {
		t.Fatal("accepted a case-insensitive collision within one bulk operation")
	}
	if err := os.MkdirAll(w.Root(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(w.Root(), "source")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Assign([]domain.Project{a}, "source", "top", false); err == nil {
		t.Fatal("accepted symlink in target path")
	}
}

func TestRecoverAfterMoveAndClonePublication(t *testing.T) {
	w, cfg, paths := setup(t)
	ctx := context.Background()
	validate := func(string, domain.Assignment, bool) error { return nil }
	p := domain.Project{Key: domain.Key{Instance: "one", ProjectID: 9}, NamespacePath: "top/original"}
	plan, err := w.Assign([]domain.Project{p}, "source", "top", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Commit(ctx, plan, validate); err != nil {
		t.Fatal(err)
	}
	c, err := w.PrepareClone(p.Key, 3, "git@example.test:top/original.git")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(c.Source(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.Source(), "work.txt"), []byte("local edits"), 0600); err != nil {
		t.Fatal(err)
	}
	c.Ready, err = directoryID(c.Source())
	if err != nil {
		t.Fatal(err)
	}
	if err := config.WriteYAML(w.cloneJournal(p.Key), c); err != nil {
		t.Fatal(err)
	}
	if err := renameDirectory(c.Source(), c.Target, c.Ready); err != nil {
		t.Fatal(err)
	}
	w, err = Open(cfg, paths)
	if err != nil {
		t.Fatal(err)
	}
	clone := w.Recover()
	if len(clone) != 1 || !clone[0].Completed || clone[0].OperationID != 3 {
		t.Fatalf("clone recovery: %+v", clone)
	}
	a, _ := w.Get(p.Key)
	if !a.Managed || a.Origin != c.Assignment.Origin {
		t.Fatalf("assignment after clone: %+v", a)
	}
	p.NamespacePath = "new/renamed"
	plan, err = w.Assign([]domain.Project{p}, "dest", "", true)
	if err != nil {
		t.Fatal(err)
	}
	plan.OperationID = 4
	change := &plan.Changes[0]
	change.ID, err = directoryID(change.From)
	if err != nil {
		t.Fatal(err)
	}
	if !change.Move || change.After.RelativePath != "original" {
		t.Fatalf("bad migration: %+v", change)
	}
	if err := config.WriteYAML(paths.Journal, plan); err != nil {
		t.Fatal(err)
	}
	if err := renameDirectory(change.From, change.To, change.ID); err != nil {
		t.Fatal(err)
	}
	w, err = Open(cfg, paths)
	if err != nil {
		t.Fatal(err)
	}
	move := w.Recover()
	if len(move) != 1 || !move[0].Completed || move[0].OperationID != 4 {
		t.Fatalf("move recovery: %+v", move)
	}
	a, _ = w.Get(p.Key)
	data, err := os.ReadFile(filepath.Join(w.Path(a), "work.txt"))
	if a.Workspace != "dest" || string(data) != "local edits" || err != nil {
		t.Fatalf("after move: %+v, %q, %v", a, data, err)
	}
	if _, err := os.Stat(c.Container); !os.IsNotExist(err) {
		t.Fatalf("expected clone temporary cleanup, got %v", err)
	}
}

func TestCloneCollisionDoesNotTouchExistingDestination(t *testing.T) {
	w, _, _ := setup(t)
	ctx := context.Background()
	p := domain.Project{Key: domain.Key{Instance: "first", ProjectID: 2}, NamespacePath: "team/repo"}
	plan, err := w.Assign([]domain.Project{p}, "source", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Commit(ctx, plan, func(string, domain.Assignment, bool) error { return nil }); err != nil {
		t.Fatal(err)
	}
	c, err := w.PrepareClone(p.Key, 1, "git@example.test:team/repo.git")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(c.Source(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(c.Target, 0700); err != nil {
		t.Fatal(err)
	}
	stored := filepath.Join(c.Target, "user.txt")
	if err := os.WriteFile(stored, []byte("existing work"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := w.PublishClone(c); err == nil {
		t.Fatal("published over an existing directory")
	}
	if err := w.AbandonClone(c); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(stored); err != nil || string(data) != "existing work" {
		t.Fatalf("destination changed: %q, %v", data, err)
	}
	if a, _ := w.Get(p.Key); a.Managed {
		t.Fatalf("failed clone changed assignment: %+v", a)
	}
}

func TestVisibilityPersistsAcrossAssignmentsAndRestart(t *testing.T) {
	w, cfg, paths := setup(t)
	key := domain.Key{Instance: "first", ProjectID: 10}
	other := domain.Key{Instance: "second", ProjectID: 10}
	secondHidden := domain.Key{Instance: "second", ProjectID: 11}
	batch := []domain.Key{key, secondHidden}
	before, err := w.SetHidden(batch, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	state, err := w.SetHideArchived(true)
	if err != nil {
		t.Fatal(err)
	}
	if !state.HiddenProjects[key] || !state.HiddenProjects[secondHidden] || state.HiddenProjects[other] || !state.HideArchived || state.Revision != before.Revision+1 {
		t.Fatalf("unexpected visibility: %+v", state)
	}

	if _, err := w.SetHidden([]domain.Key{other, {}}, true, nil); err == nil {
		t.Fatal("invalid batch was accepted")
	}
	_, _, afterFailure := w.Snapshot()
	if afterFailure.Revision != state.Revision || afterFailure.HiddenProjects[other] {
		t.Fatal("invalid batch changed project visibility")
	}

	p := domain.Project{Key: other, NamespacePath: "team/api"}
	plan, err := w.Assign([]domain.Project{p}, "source", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Commit(context.Background(), plan, func(string, domain.Assignment, bool) error { return nil }); err != nil {
		t.Fatal(err)
	}

	w, err = Open(cfg, paths)
	if err != nil {
		t.Fatal(err)
	}
	_, items, restored := w.Snapshot()
	if !restored.HiddenProjects[key] || !restored.HiddenProjects[secondHidden] || !restored.HideArchived || restored.HiddenProjects[other] ||
		items[other].Workspace != "source" {
		t.Fatalf("restart lost preferences or assignments: %+v %+v", restored, items)
	}
	if _, err := w.SetHidden(batch, false, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := w.SetHideArchived(false); err != nil {
		t.Fatal(err)
	}

	w, err = Open(cfg, paths)
	if err != nil {
		t.Fatal(err)
	}
	_, items, restored = w.Snapshot()
	if restored.HideArchived || len(restored.HiddenProjects) > 0 || items[other].Workspace != "source" {
		t.Fatalf("restored visibility did not persist: %+v %+v", restored, items)
	}
}

func TestWorkspaceEditPreservesConcurrentConfigChanges(t *testing.T) {
	w, cfg, paths := setup(t)
	cfg.Workers.API = 12
	if err := config.WriteYAML(paths.Config, cfg); err != nil {
		t.Fatal(err)
	}
	if err := w.CreateWorkspace("new", filepath.Join(w.Root(), "new")); err != nil {
		t.Fatal(err)
	}
	got, err := config.Load(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	if got.Workers.API != 12 || len(got.Workspaces) != 3 {
		t.Fatalf("lost changes: %+v", got)
	}
	got.Workspaces = append(got.Workspaces, config.Workspace{Name: "external", Path: t.TempDir()})
	if err := config.WriteYAML(paths.Config, got); err != nil {
		t.Fatal(err)
	}
	if err := w.DeleteWorkspace("new"); err == nil {
		t.Fatal("overwrote a concurrent space edit")
	}
	saved, err := config.Load(paths.Config)
	if err != nil || len(saved.Workspaces) != 4 {
		t.Fatalf("changed conflicting file: %v %v", saved.Workspaces, err)
	}
}

func TestPathConflictsAllAffectedCheckouts(t *testing.T) {
	a, b, c, d := domain.Key{Instance: "lab", ProjectID: 1}, domain.Key{Instance: "lab", ProjectID: 2}, domain.Key{Instance: "hub", ProjectID: 1}, domain.Key{Instance: "hub", ProjectID: 2}
	conflicts := PathConflicts("/work", map[domain.Key]string{
		a: "/work/home/Café", b: "/work/home/cafe\u0301", c: "/work/home/Café/sub", d: "/work/home/Cafés",
	})
	if len(conflicts) != 3 || conflicts[a] == (domain.Key{}) || conflicts[b] == (domain.Key{}) || conflicts[c] == (domain.Key{}) {
		t.Fatal(conflicts)
	}
}
