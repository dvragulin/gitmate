package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"gitmate/internal/config"
	"gitmate/internal/domain"
	"gitmate/internal/scheduler"
)

func TestStarredSyncIsIndependent(t *testing.T) {
	var phase atomic.Int32
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/user/repos":
			fmt.Fprint(w, `[{"id":1,"full_name":"team/owned","owner":{"id":1,"login":"team"}}]`)
		case "/user/starred":
			switch phase.Load() {
			case 0:
				fmt.Fprint(w, `[{"id":1,"full_name":"team/owned","owner":{"id":1,"login":"team"}},{"id":2,"full_name":"external/tool","owner":{"id":2,"login":"external"}}]`)
			case 1:
				if r.URL.Query().Get("page") == "2" {
					http.Error(w, "forbidden", http.StatusForbidden)
					return
				}
				w.Header().Set("Link", `</user/starred?page=2>; rel="next"`)
				fmt.Fprint(w, `[{"id":3,"full_name":"external/partial","owner":{"id":2,"login":"external"}}]`)
			default:
				fmt.Fprint(w, "[]")
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer host.Close()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "config"))
	t.Setenv("STARS_TEST_TOKEN", "fixture")
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Defaults()
	cfg.Workspaces[0].Path = filepath.Join(base, "work")
	cfg.GitHub.Instances = []config.Instance{{Name: "hub", TokenEnv: "STARS_TEST_TOKEN", URL: host.URL}}
	cfg.Sync.Discovery.Enabled = false
	cfg.Sync.Starred.OnStartup = true
	cfg.Sync.Status.Enabled = false
	cfg.Sync.Fetch.Enabled = false
	cfg.UI.AutoScan = false
	unlock, err := paths.Lock()
	if err != nil {
		t.Fatal(err)
	}
	err = config.WriteYAML(paths.Config, cfg)
	unlock()
	if err != nil {
		t.Fatal(err)
	}
	open := func() *App {
		a, err := Open(t.Context(), paths)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	core := open()
	defer func() { _ = core.Close() }()
	idle := func(s Snapshot) bool { return !s.Metrics[scheduler.API].Busy() }
	core.Start()
	s := wait(t, core, idle)
	owned := domain.Key{Instance: "hub", ProjectID: 1}
	other := domain.Key{Instance: "hub", ProjectID: 2}
	if len(s.Rows) != 2 || !projectRow(s, other).Starred || projectRow(s, other).Stale || !s.Instances[0].LastSuccess.IsZero() {
		t.Fatalf("startup stars triggered discovery or missing stars: %+v", s.Instances)
	}
	if err := core.discover(cfg.Sources(), false); err != nil {
		t.Fatal(err)
	}
	s = wait(t, core, idle)
	if len(s.Rows) != 2 || !projectRow(s, owned).Starred || projectRow(s, owned).StarOnly || !projectRow(s, other).Available {
		t.Fatal("ordinary discovery changed starred membership or duplicated projects")
	}
	if err := core.Close(); err != nil {
		t.Fatal(err)
	}
	core = open()
	phase.Store(1)
	if err := core.Discover(true); err != nil {
		t.Fatal(err)
	}
	s = wait(t, core, idle)
	if !completed(s, "starred", domain.Failed, domain.Key{Instance: "hub"}) || instanceStatus(s, "hub") != "ONLINE" ||
		len(s.Rows) != 2 || !projectRow(s, owned).Starred || !projectRow(s, other).Starred {
		t.Fatal("partial failure cleared saved stars or disabled normal discovery")
	}
	phase.Store(2)
	if err := core.Discover(true); err != nil {
		t.Fatal(err)
	}
	s = wait(t, core, idle)
	if len(s.Rows) != 1 || s.Rows[0].Key != owned || s.Rows[0].Starred {
		t.Fatal("unstar did not restore ordinary catalog")
	}
}

func TestStarredLocalCheckoutSurvivesUnstar(t *testing.T) {
	core, root, _ := newWorkspaceApp(t, true)
	defer core.Close()
	remote := domain.Project{Key: domain.Key{Instance: "lab", ProjectID: 10}, Path: "tool", NamespacePath: "org/tool", HTTP: "https://example.test/org/tool.git"}
	path := filepath.Join(root, "custom")
	makeLocal(t, path, remote.HTTP)
	if err := core.store.ApplyStarred(t.Context(), "lab", []domain.Project{remote}); err != nil {
		t.Fatal(err)
	}
	if err := core.ScanWorkspace("dev"); err != nil {
		t.Fatal(err)
	}
	s := waitForScans(t, core)
	if len(s.Rows) != 1 || !s.Rows[0].Starred || s.Rows[0].RemoteKey != remote.Key {
		t.Fatal("star did not link to local checkout")
	}
	if err := core.store.ApplyStarred(t.Context(), "lab", nil); err != nil {
		t.Fatal(err)
	}
	s, err := core.Snapshot()
	if err != nil || len(s.Rows) != 1 || s.Rows[0].Starred || !s.Rows[0].Repo.Present || s.Rows[0].LocalPath != path {
		t.Fatalf("unstar lost local copy: %v", err)
	}
}

func TestStarredDefaults(t *testing.T) {
	period := config.Defaults().Sync.Starred
	if period.OnStartup || period.Interval != 6*time.Hour || !period.Enabled {
		t.Fatal(period)
	}
}
