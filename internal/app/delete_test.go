package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"gitmate/internal/config"
	"gitmate/internal/domain"
	"gitmate/internal/workspace"
)

func deletionFixture(t *testing.T) (*App, domain.Assignment, string) {
	t.Helper()
	return checkoutFixture(t, "https://example.test/team/repo.git")
}

func checkoutFixture(t *testing.T, origin string) (*App, domain.Assignment, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "xdg"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Defaults()
	cfg.Workspaces = []config.Workspace{{Name: "home", Path: filepath.Join(root, "ws", "home"), Default: true}}
	a := domain.Assignment{Key: domain.Key{Instance: "demo", ProjectID: 1}, Workspace: "home", WorkspacePath: cfg.Workspaces[0].Path, RelativePath: "team/repo", Managed: true, Origin: origin}
	unlock, err := paths.Lock()
	if err != nil {
		t.Fatal(err)
	}
	err = config.WriteYAML(paths.Config, cfg)
	if err == nil {
		err = config.WriteYAML(paths.Assignments, map[string]any{"version": 1, "assignments": []domain.Assignment{a}})
	}
	unlock()
	if err != nil {
		t.Fatal(err)
	}
	path := workspace.AssignmentPath(cfg.Workspaces[0].Path, a)
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	runGit(t, path, "init", "--initial-branch=main")
	commit(t, path, "file", "before")
	runGit(t, path, "remote", "add", "origin", a.Origin)
	core, err := Open(context.Background(), paths)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = core.Close() })
	if err := core.refreshNow(context.Background(), a.Key); err != nil {
		t.Fatal(err)
	}
	return core, a, path
}

func TestDeleteLocalCheckout(t *testing.T) {
	core, a, path := deletionFixture(t)
	outside := path + "-sibling"
	if err := os.WriteFile(outside, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(path, "link")); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{"file": "modified", "new": "untracked", ".gitignore": "ignored\n", "ignored": "secret"} {
		if err := os.WriteFile(filepath.Join(path, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	plans, err := core.PlanDelete(context.Background(), []domain.Key{a.Key, a.Key}, nil)
	if err != nil || len(plans) != 1 || plans[0].Path != path || plans[0].Status.Changed != 1 || plans[0].Status.Untracked != 3 {
		t.Fatalf("review: %+v %v", plans, err)
	}
	if _, err := os.Stat(filepath.Join(path, "ignored")); err != nil {
		t.Fatal(err)
	}
	if err := core.DeleteCheckouts(plans); err != nil {
		t.Fatal(err)
	}
	s := wait(t, core, func(s Snapshot) bool { return completed(s, "delete", domain.Success, a.Key) })
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("folder still exists: %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(outside) {
		t.Fatalf("unexpected remaining files: %v %v", entries, err)
	}
	row := projectRow(s, a.Key)
	catalog, err := core.store.Catalog(context.Background())
	if err != nil || len(catalog.Repos) != 0 {
		t.Fatal("cached repository remained", err)
	}
	if row.Assignment != nil || row.Repo.Present || row.LocalPath != "" || len(s.Rows) != 0 {
		t.Fatalf("after deletion: %+v", row)
	}
}

func TestDeleteRejectsChanges(t *testing.T) {
	for _, test := range []string{"changed status", "replacement", "nested repository", "wrong origin"} {
		t.Run(test, func(t *testing.T) {
			core, a, path := deletionFixture(t)
			plans, err := core.PlanDelete(context.Background(), []domain.Key{a.Key}, nil)
			if err != nil {
				t.Fatal(err)
			}
			switch test {
			case "changed status":
				if err := os.WriteFile(filepath.Join(path, "new"), []byte("keep"), 0600); err != nil {
					t.Fatal(err)
				}
			case "replacement":
				if err := os.Rename(path, path+"-old"); err != nil {
					t.Fatal(err)
				}
				runGit(t, filepath.Dir(path), "clone", path+"-old", path)
				runGit(t, path, "remote", "set-url", "origin", a.Origin)
			case "nested repository":
				runGit(t, path, "init", "nested")
				plans, err = core.PlanDelete(context.Background(), []domain.Key{a.Key}, nil)
				if err != nil {
					t.Fatal(err)
				}
			case "wrong origin":
				runGit(t, path, "remote", "set-url", "origin", "https://example.test/other.git")
				if _, err := core.PlanDelete(context.Background(), []domain.Key{a.Key}, nil); err == nil {
					t.Fatal("accepted wrong origin")
				}
			}
			if err := core.DeleteCheckouts(plans); err != nil {
				t.Fatal(err)
			}
			wait(t, core, func(s Snapshot) bool { return completed(s, "delete", domain.Failed, a.Key) })
			if _, err := os.Stat(filepath.Join(path, "file")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestForgetMissingCheckout(t *testing.T) {
	for _, reappears := range []bool{false, true} {
		t.Run(map[bool]string{true: "folder reappears", false: "remove records"}[reappears], func(t *testing.T) {
			core, a, path := deletionFixture(t)
			ctx := context.Background()
			if err := os.Rename(path, path+"-saved"); err != nil {
				t.Fatal(err)
			}
			if err := core.refreshNow(ctx, a.Key); err != nil {
				t.Fatal(err)
			}
			plans, err := core.PlanDelete(ctx, []domain.Key{a.Key}, nil)
			if err != nil || !plans[0].Missing() {
				t.Fatal(plans, err)
			}
			status := domain.Success
			if reappears {
				if err := os.Rename(path+"-saved", path); err != nil {
					t.Fatal(err)
				}
				status = domain.Failed
			}
			if err := core.DeleteCheckouts(plans); err != nil {
				t.Fatal(err)
			}
			wait(t, core, func(s Snapshot) bool { return completed(s, "forget", status, a.Key) })
			_, assigned := core.workspace.Get(a.Key)
			if assigned != reappears {
				t.Fatal("unexpected assignment", assigned)
			}
			if reappears {
				if _, err := os.Stat(filepath.Join(path, "file")); err != nil {
					t.Fatal(err)
				}
			} else {
				if _, err := os.Stat(filepath.Join(path+"-saved", "file")); err != nil {
					t.Fatal(err)
				}
				catalog, err := core.store.Catalog(ctx)
				if err != nil || len(catalog.Repos) != 0 {
					t.Fatal(catalog.Repos, err)
				}
			}
		})
	}
}

func TestDeleteKeepsServerProjectBeforeDiscovery(t *testing.T) {
	for _, mode := range []string{"managed before first refresh", "managed", "scanned", "two scanned copies", "starred"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			core, root, _ := newWorkspaceApp(t, false)
			defer core.Close()
			project := domain.Project{
				Key:  domain.Key{Instance: "lab", ProjectID: 77},
				Name: "Deploy Service", Path: "deploy", NamespacePath: "team/deploy",
				HTTP: "https://example.test/team/deploy.git", DefaultBranch: "main",
			}
			if mode != "managed before first refresh" {
				if err := core.store.ApplyDiscovery(ctx, "lab", []domain.Project{project}, nil); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "starred" {
				if err := core.store.ApplyStarred(ctx, "lab", []domain.Project{project}); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "scanned" || mode == "two scanned copies" {
				makeLocal(t, filepath.Join(root, "first"), project.HTTP)
				if mode == "two scanned copies" {
					makeLocal(t, filepath.Join(root, "second"), project.HTTP)
				}
				if err := core.ScanWorkspace("dev"); err != nil {
					t.Fatal(err)
				}
				waitForScans(t, core)
			} else {
				plan, err := core.workspace.Assign([]domain.Project{project}, "dev", "team", false)
				if err != nil {
					t.Fatal(err)
				}
				plan.Changes[0].After.Origin = project.HTTP
				plan.Changes[0].After.Managed = true
				if err := core.workspace.Commit(ctx, plan, nil); err != nil {
					t.Fatal(err)
				}
				makeLocal(t, filepath.Join(root, "deploy"), project.HTTP)
				if err := core.refreshNow(ctx, project.Key); err != nil {
					t.Fatal(err)
				}
			}
			s, err := core.Snapshot()
			expected := 1
			if mode == "two scanned copies" {
				expected = 2
			}
			if err != nil || len(s.Rows) != expected {
				t.Fatal(err, s.Rows)
			}
			for remaining := len(s.Rows); remaining > 0; remaining-- {
				key := s.Rows[0].Key
				if !s.Rows[0].Repo.Present {
					t.Fatalf("expected a local checkout: %+v", s.Rows[0])
				}
				plans, err := core.PlanDelete(ctx, []domain.Key{key}, nil)
				if err != nil {
					t.Fatal(err)
				}
				if err := core.DeleteCheckouts(plans); err != nil {
					t.Fatal(err)
				}
				s = wait(t, core, func(s Snapshot) bool { return completed(s, "delete", domain.Success, key) })
				if len(s.Rows) != 1 || s.Rows[0].NamespacePath != project.NamespacePath || s.Rows[0].Multiple {
					t.Fatalf("unexpected catalog after deletion: %+v", s.Rows)
				}
				select {
				case <-core.assignmentChanges:
				default:
					t.Error("deletion did not notify the catalog")
				}
			}
			r := s.Rows[0]
			if r.Key != project.Key || r.Assignment != nil || r.LocalPath != "" || !r.Status("remote") || r.Starred != (mode == "starred") {
				t.Fatalf("expected original server project without a checkout: %+v", r)
			}
			if mode == "managed before first refresh" {
				if r.Available || r.HTTP != project.HTTP {
					t.Fatalf("unexpected provisional project: %+v", r)
				}
				if err := core.store.ApplyDiscovery(ctx, "lab", []domain.Project{project}, nil); err != nil {
					t.Fatal(err)
				}
				s, err = core.Snapshot()
				if err != nil || len(s.Rows) != 1 {
					t.Fatal(err, s.Rows)
				}
				r = s.Rows[0]
			}
			if r.Name != project.Name || r.DefaultBranch != project.DefaultBranch || !r.Available {
				t.Fatalf("server metadata changed: %+v", r)
			}
		})
	}
}
