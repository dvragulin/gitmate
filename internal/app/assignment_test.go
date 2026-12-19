package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"gitmate/internal/domain"
)

func TestAssignmentNotificationFollowsCheckoutMove(t *testing.T) {
	core, a, old := checkoutFixture(t, "https://example.test/team/repo.git")
	if err := core.CreateWorkspace("work", filepath.Join(filepath.Dir(core.WorkspaceRoot()), "work")); err != nil {
		t.Fatal(err)
	}
	// With no discovery data, restoring the full path must still use the
	// original namespace after trimming it on the first move.
	for _, step := range []struct{ space, prefix, rel string }{
		{"work", "team", "repo"},
		{"home", "", "team/repo"},
	} {
		plan, err := core.PlanAssign([]domain.Key{a.Key}, step.space, step.prefix, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := core.Commit(plan, nil); err != nil {
			t.Fatal(err)
		}
		notified := make(chan bool, 1)
		go func() { notified <- core.WaitForAssignment() }()
		select {
		case ok := <-notified:
			if !ok {
				t.Fatal("writer stopped before notification")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no assignment notification")
		}
		s, err := core.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		r := projectRow(s, a.Key)
		want := filepath.Join(core.WorkspaceRoot(), step.space, step.rel)
		if r.NamespacePath != "team/repo" || r.Workspace() != step.space || r.LocalPath != want || !r.Repo.Present {
			t.Fatalf("after move: %+v, want local path %s", r, want)
		}
		if _, err := os.Stat(filepath.Join(want, ".git")); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(old); !os.IsNotExist(err) {
			t.Fatalf("old path still exists: %s (%v)", old, err)
		}
		old = want
	}
}
