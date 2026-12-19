package app

import (
	"testing"

	"gitmate/internal/domain"
	"gitmate/internal/scheduler"
)

func TestLocalScanDoesNotRequeueCheckedPaths(t *testing.T) {
	core, checkout, _ := checkoutFixture(t, "https://example.test/team/repo.git")
	other := domain.Project{Key: domain.Key{Instance: checkout.Instance, ProjectID: 2}, NamespacePath: "team/other"}
	plan, err := core.workspace.Assign([]domain.Project{other}, "home", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := core.workspace.Commit(core.ctx, plan, nil); err != nil {
		t.Fatal(err)
	}

	// Simulate a slow checkout while the second path finishes immediately.
	release, err := core.scheduler.Hold(checkout.Key)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	core.cfg.Sync.Fetch.Enabled = false
	core.cfg.Sync.Discovery.Enabled = false
	core.Start()
	wait(t, core, func(s Snapshot) bool { return s.LocalScan.Completed == 1 && s.Metrics[scheduler.Status].Active == 0 })
	snapshot, err := core.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if row := projectRow(snapshot, checkout.Key); !row.Checking || row.Status("missing") || !row.Repo.Present {
		t.Fatal("lost cached checkout during initial scan")
	}
	blockOther, err := core.scheduler.Hold(other.Key)
	if err != nil {
		t.Fatal(err)
	}
	defer blockOther()
	for range 4 {
		core.refreshAll()
		s, err := core.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		if s.RowsVersion != snapshot.RowsVersion || &s.Rows[0] != &snapshot.Rows[0] {
			t.Fatal("unchanged snapshot rebuilt the catalog")
		}
		if s.LocalScan != (ScanProgress{Startup: true, Completed: 1, Total: 2}) || s.Metrics[scheduler.Status].Pending != 1 {
			t.Fatalf("requeued a checked path: %+v %+v", s.LocalScan, s.Metrics)
		}
	}
	release()
	wait(t, core, func(s Snapshot) bool { return s.LocalScan.Total == 0 && !s.Metrics[scheduler.Status].Busy() })
	core.refreshAll()
	wait(t, core, func(s Snapshot) bool { return s.LocalScan == (ScanProgress{Completed: 1, Total: 2}) })
	blockOther()
	wait(t, core, func(s Snapshot) bool { return s.LocalScan.Total == 0 })
}
