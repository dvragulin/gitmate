package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"gitmate/internal/config"
	"gitmate/internal/domain"
	"gitmate/internal/scheduler"
)

func newWorkspaceApp(t *testing.T, auto bool) (*App, string, config.Paths) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "config"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "work")
	cfg := config.Defaults()
	cfg.Workspaces = []config.Workspace{{Name: "dev", Path: root, Default: true}}
	cfg.UI.AutoScan = auto
	cfg.Sync.Discovery.Enabled = false
	cfg.Sync.Fetch.Enabled = false
	cfg.Sync.Status.Enabled = false
	cfg.GitLab.Instances = []config.Instance{{Name: "lab", URL: "https://example.test", TokenEnv: "GITMATE_TEST_WORKSPACE", CloneProtocol: "https"}}
	unlock, err := paths.Lock()
	if err != nil {
		t.Fatal(err)
	}
	err = config.WriteYAML(paths.Config, cfg)
	unlock()
	if err != nil {
		t.Fatal(err)
	}
	core, err := Open(t.Context(), paths)
	if err != nil {
		t.Fatal(err)
	}
	return core, root, paths
}

func makeLocal(t *testing.T, path, origin string) {
	t.Helper()
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	runGit(t, path, "init", "--initial-branch=main")
	if origin != "" {
		runGit(t, path, "remote", "add", "origin", origin)
	}
}

func waitForScans(t *testing.T, core *App) Snapshot {
	t.Helper()
	return wait(t, core, func(s Snapshot) bool {
		return !s.Metrics[scheduler.Workspace].Busy() && !s.Metrics[scheduler.Status].Busy()
	})
}

func TestIndependentCheckoutsAndMove(t *testing.T) {
	core, root, paths := newWorkspaceApp(t, true)
	const origin = "https://example.test/cicd/deploy.git"
	makeLocal(t, filepath.Join(root, "deploy"), origin)
	makeLocal(t, filepath.Join(root, "cicd/deploy"), origin)
	makeLocal(t, filepath.Join(root, "private"), "")
	makeLocal(t, filepath.Join(root, "unlinked"), "https://other.example.test/cicd/deploy")
	outside := filepath.Join(filepath.Dir(root), "outside")
	makeLocal(t, outside, origin)
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	core.Start()
	s := waitForScans(t, core)
	if len(s.Rows) != 4 {
		t.Fatalf("found %d rows", len(s.Rows))
	}
	remote := domain.Project{Key: domain.Key{Instance: "lab", ProjectID: 77}, HTTP: origin, Path: "deploy", Name: "deploy", NamespacePath: "cicd/deploy", Available: true}
	if err := core.store.ApplyDiscovery(t.Context(), "lab", []domain.Project{remote}, nil); err != nil {
		t.Fatal(err)
	}
	s, err := core.Snapshot()
	if err != nil || len(s.Rows) != 4 {
		t.Fatalf("after discovery %v rows=%d", err, len(s.Rows))
	}
	keys := map[string]domain.Key{}
	for _, r := range s.Rows {
		if r.Assignment == nil || !r.Repo.Present {
			t.Fatalf("unverified checkout: %v", r)
		}
		path := r.Assignment.RelativePath
		keys[path] = r.Key
		switch path {
		case "private":
			if !r.Status("local_only") {
				t.Fatal(r.Flags())
			}
		case "unlinked":
			if !r.Status("unlinked") {
				t.Fatal(r.Flags())
			}
		default:
			if !r.Multiple || r.RemoteKey != remote.Key || r.SourceName() != "lab" {
				t.Fatal(r)
			}
		}
	}
	if keys["deploy"] == keys["cicd/deploy"] {
		t.Fatal("merged two checkouts")
	}
	if err = core.ScanWorkspace("dev"); err != nil {
		t.Fatal(err)
	}
	if len(waitForScans(t, core).Rows) != 4 {
		t.Fatal("scan created duplicates")
	}
	target := filepath.Join(filepath.Dir(root), "elsewhere", "code")
	if err = core.CreateWorkspace("second", target); err != nil {
		t.Fatal(err)
	}
	if err = core.DefaultWorkspace("second"); err != nil {
		t.Fatal(err)
	}
	key := keys["deploy"]
	plan, err := core.PlanAssign([]domain.Key{key}, "second", "", true)
	if err != nil || plan.Changes[0].To != filepath.Join(target, "deploy") {
		t.Fatal(plan, err)
	}
	if err = core.Commit(plan, nil); err != nil {
		t.Fatal(err)
	}
	wait(t, core, func(s Snapshot) bool { return completed(s, "assign", domain.Success, key) })
	if err = core.EditWorkspace("second", "other", target); err != nil {
		t.Fatal(err)
	}
	if err = core.Close(); err != nil {
		t.Fatal(err)
	}
	core, err = Open(context.Background(), paths)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	s, err = core.Snapshot()
	if err != nil || !s.Workspaces[1].Default || projectRow(s, key).Workspace() != "other" || projectRow(s, key).LocalPath != filepath.Join(target, "deploy") {
		t.Fatal("move lost identity", err)
	}
	if err = core.DeleteWorkspace("other"); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{filepath.Join(target, "deploy"), filepath.Join(root, "cicd/deploy")} {
		if _, err = os.Stat(filepath.Join(dir, ".git")); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := core.workspace.Get(key); ok {
		t.Fatal("removed root still active")
	}
}

func TestHiddenProjectWithScannedCheckouts(t *testing.T) {
	core, root, _ := newWorkspaceApp(t, true)
	defer core.Close()
	remote := domain.Project{Key: domain.Key{Instance: "lab", ProjectID: 77}, HTTP: "https://example.test/team/api.git", Path: "api", NamespacePath: "team/api", Available: true}
	if err := core.store.ApplyDiscovery(t.Context(), "lab", []domain.Project{remote}, nil); err != nil {
		t.Fatal(err)
	}
	setHidden := func(key domain.Key, hidden bool) {
		t.Helper()
		if _, err := core.SetProjectsHidden([]domain.Key{key}, hidden); err != nil {
			t.Fatal(err)
		}
	}
	setHidden(remote.Key, true)
	makeLocal(t, filepath.Join(root, "custom", "api"), remote.HTTP)
	core.Start()
	s := waitForScans(t, core)
	if len(s.Rows) != 1 || s.Rows[0].Multiple || s.Rows[0].RemoteKey != remote.Key {
		t.Fatal("hidden server entry counted as a second checkout")
	}
	key := s.Rows[0].Key
	check := func(count int, hidden bool) {
		t.Helper()
		s := waitForScans(t, core)
		if len(s.Rows) != count || s.Visibility.HiddenProjects[key] != hidden {
			t.Fatalf("got %d rows, hidden=%v", len(s.Rows), s.Visibility.HiddenProjects[key])
		}
	}
	check(1, true)
	if state, err := core.SetHideArchived(true); err != nil || !state.HiddenProjects[key] {
		t.Fatal("archive toggle lost inherited visibility", err)
	}
	if err := core.ScanWorkspace("dev"); err != nil {
		t.Fatal(err)
	}
	check(1, true)
	setHidden(key, false)
	check(1, false)
	setHidden(key, true)
	check(1, true)
	setHidden(key, false)
	setHidden(remote.Key, true)
	makeLocal(t, filepath.Join(root, "second"), remote.HTTP)
	if err := core.ScanWorkspace("dev"); err != nil {
		t.Fatal(err)
	}
	check(2, true)
	setHidden(key, false)
	check(2, false)
	s = waitForScans(t, core)
	for _, r := range s.Rows {
		if !r.Multiple || s.Visibility.HiddenProjects[r.Key] != (r.Key != key) {
			t.Fatal("partial restore changed the other checkout")
		}
	}
}

func TestManualWorkspaceScan(t *testing.T) {
	core, root, _ := newWorkspaceApp(t, false)
	defer core.Close()
	makeLocal(t, filepath.Join(root, "repo"), "")
	core.Start()
	if len(waitForScans(t, core).Rows) != 0 {
		t.Fatal("scanned with autoScan disabled")
	}
	if err := core.ScanWorkspace("dev"); err != nil {
		t.Fatal(err)
	}
	s := waitForScans(t, core)
	if len(s.Rows) != 1 || !s.Rows[0].Repo.Present {
		t.Fatal("manual scan failed")
	}
	other := filepath.Join(filepath.Dir(root), "changed")
	makeLocal(t, filepath.Join(other, "new"), "")
	if err := core.EditWorkspace("dev", "dev", other); err != nil {
		t.Fatal(err)
	}
	if _, ok := core.workspace.Get(s.Rows[0].Key); ok {
		t.Fatal("old assignment changed target")
	}
	if _, err := os.Stat(filepath.Join(root, "repo", ".git")); err != nil {
		t.Fatal(err)
	}
	if err := core.ScanWorkspace("dev"); err != nil {
		t.Fatal(err)
	}
	s = waitForScans(t, core)
	if len(s.Rows) != 1 || s.Rows[0].LocalPath != filepath.Join(other, "new") {
		t.Fatal("wrong workspace after edit")
	}
	if err := core.DeleteWorkspace("dev"); err == nil {
		t.Fatal("removed last workspace")
	}
	if err := core.CreateWorkspace("nested", filepath.Join(other, "new")); err == nil {
		t.Fatal("accepted overlapping roots")
	}
}
