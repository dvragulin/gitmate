package app

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"gitmate/internal/config"
	"gitmate/internal/scheduler"
)

func TestDiscoveryResumesPerSource(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("GITMATE_TEST_TOKEN", "test-token")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, "[]")
	}))
	defer server.Close()
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Defaults()
	cfg.Workspaces[0].Path = filepath.Join(root, "workspace")
	cfg.Sync.Discovery.Interval = 45 * time.Minute
	cfg.GitLab.Instances = []config.Instance{{Name: "lab", URL: server.URL, TokenEnv: "GITMATE_TEST_TOKEN"}}
	cfg.GitHub.Instances = []config.Instance{{Name: "hub", URL: server.URL, TokenEnv: "GITMATE_TEST_TOKEN"}}
	unlock, err := paths.Lock()
	if err != nil {
		t.Fatal(err)
	}
	err = config.WriteYAML(paths.Config, cfg)
	unlock()
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	open := func() *App {
		core, err := Open(ctx, paths)
		if err != nil {
			t.Fatal(err)
		}
		return core
	}
	seed := open()
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}
	// One interrupted refresh with an overdue catalog, one almost due.
	db, err := sql.Open("sqlite", paths.DB)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	deadline := now.Add(time.Second)
	_, err = db.Exec(`UPDATE sync_state SET last_attempt=?, last_success=CASE instance
        WHEN 'lab' THEN ? ELSE ? END`, now.UnixMilli(), now.Add(-time.Hour).UnixMilli(), deadline.Add(-cfg.Sync.Discovery.Interval).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	core := open()
	defer core.Close()
	core.Start()
	s := wait(t, core, func(s Snapshot) bool {
		return !s.Metrics[scheduler.API].Busy() && instanceStatus(s, "lab") == "ONLINE" && instanceStatus(s, "hub") == "ONLINE"
	})
	if len(s.Operations) != 2 {
		t.Fatalf("unexpected refreshes: %+v", s.Operations)
	}
	for _, op := range s.Operations {
		if (op.Instance == "lab") != op.Created.Before(deadline.Truncate(time.Millisecond)) {
			t.Errorf("wrong deadline for %s: created %v, hub due %v", op.Instance, op.Created, deadline)
		}
	}
}
