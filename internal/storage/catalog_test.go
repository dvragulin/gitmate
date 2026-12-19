package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"gitmate/internal/config"
	"gitmate/internal/domain"
)

func TestCatalogSeparatesProgressAndProjectChanges(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "catalog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	read := func() Catalog { t.Helper(); c, err := s.Catalog(ctx); must(err); return c }
	must(s.Register(ctx, []config.Source{{Instance: config.Instance{Name: "acme", URL: "https://gitlab.example.org"}}}))
	k := domain.Key{Instance: "acme", ProjectID: 1}
	projects := []domain.Project{{Key: k, NamespacePath: "platform/services/billing"}}
	must(s.ApplyDiscovery(ctx, k.Instance, projects, nil))
	repo := domain.Repository{Key: k, Present: true}
	must(s.SaveRepo(ctx, repo))
	id, err := s.CreateOp(ctx, "fetch", k, "")
	must(err)
	must(s.StartOp(ctx, id))
	before := read()
	must(s.SaveRepo(ctx, repo))
	must(s.SetOpProgress(ctx, id, "Receiving objects: 60%"))
	after := read()
	if &before.Projects[0] != &after.Projects[0] || &before.Repos[0] != &after.Repos[0] || before.Jobs != after.Jobs || before.Operations[0].Progress == after.Operations[0].Progress {
		t.Fatal("progress invalidated catalog or did not refresh")
	}
	must(s.FinishOp(ctx, id, domain.Success, ""))
	repo.Git.Branch = "main"
	must(s.SaveRepo(ctx, repo))
	updated := read()
	if updated.ProjectOps[0].Status != domain.Success || updated.Repos[0].Git.Branch != "main" || before.Repos[0].Git.Branch != "" {
		t.Fatal("snapshot mutation or stale data")
	}
	must(s.DeleteRepo(ctx, k))
	must(s.ApplyDiscovery(ctx, k.Instance, nil, nil))
	removed := read()
	if len(removed.Repos) != 0 || removed.Projects[0].Available {
		t.Fatal("stale checkout after deletion or discovery")
	}
}

func TestDuePausesOnlyOfflineSourceUntilRecovery(t *testing.T) {
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s, err := Open(ctx, filepath.Join(t.TempDir(), "catalog.db"))
	must(err)
	defer s.Close()
	sources := []config.Source{
		{Instance: config.Instance{Name: "north", URL: "https://north.example.org"}},
		{Instance: config.Instance{Name: "south", URL: "https://south.example.org"}},
	}
	must(s.Register(ctx, sources))
	for _, src := range sources {
		must(s.SaveRepo(ctx, domain.Repository{Key: domain.Key{Instance: src.Name, ProjectID: 1}, Present: true}))
	}
	for _, status := range []string{"OFFLINE", "SYNCING", "CACHED"} {
		must(s.DiscoveryState(ctx, "north", status, ""))
		if status == "OFFLINE" {
			must(s.Register(ctx, sources))
		}
		due, err := s.Due(ctx, time.Now())
		must(err)
		if len(due) != 1 || due[0].Instance != "south" {
			t.Fatalf("after %s, due = %v", status, due)
		}
	}
	must(s.ApplyDiscovery(ctx, "north", nil, nil))
	due, err := s.Due(ctx, time.Now())
	must(err)
	if len(due) != 2 {
		t.Fatalf("after recovery, due = %v", due)
	}
}
