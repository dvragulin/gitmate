package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"gitmate/internal/domain"
)

func TestPlacementMoveRechecksBeforeSubmit(t *testing.T) {
	core, a, old := checkoutFixture(t, "https://example.test/team/repo.git")
	o := Placement{Space: "home", Custom: true, Path: "custom/renamed"}
	keys := []domain.Key{a.Key}
	s, err := core.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	shown, err := ReviewPlacement(t.Context(), s, keys, o)
	target := filepath.Join(a.WorkspacePath, o.Path)
	if err != nil || len(shown.Items) != 1 || !shown.Items[0].Change.Move || shown.Items[0].Change.To != target {
		t.Fatalf("unexpected preview %+v, %v", shown, err)
	}
	if err := os.MkdirAll(target, 0700); err != nil {
		t.Fatal(err)
	}
	fresh, ok, err := core.SubmitPlacement(t.Context(), keys, o, shown)
	if err != nil || ok || fresh.Items[0].Conflict == "" {
		t.Fatalf("accepted stale preview: %+v %v %v", fresh, ok, err)
	}
	if _, err := os.Stat(filepath.Join(old, "file")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := core.SubmitPlacement(t.Context(), keys, o, shown); !ok || err != nil {
		t.Fatalf("submit: %v %v", ok, err)
	}
	s = wait(t, core, func(s Snapshot) bool { return completed(s, "assign", domain.Success, a.Key) })
	if len(s.Rows) != 1 || s.Rows[0].LocalPath != target || s.Rows[0].NamespacePath != "team/repo" {
		t.Fatalf("unexpected checkout after rename %+v", s.Rows)
	}
	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old path still present: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "file")); err != nil {
		t.Fatal(err)
	}
}

func TestPlacementSubmitReadyOnly(t *testing.T) {
	core, root, _ := newWorkspaceApp(t, false)
	defer core.Close()
	var keys []domain.Key
	var projects []domain.Project
	for i, path := range []string{"team/api", "dev/API", "team/ui"} {
		key := domain.Key{Instance: "lab", ProjectID: int64(i + 1)}
		keys = append(keys, key)
		projects = append(projects, domain.Project{Key: key, Path: filepath.Base(path), NamespacePath: path, Available: true})
	}
	if err := core.store.ApplyDiscovery(t.Context(), "lab", projects, nil); err != nil {
		t.Fatal(err)
	}
	keys = append(keys, domain.Key{Instance: "lab", ProjectID: 4})
	o := Placement{Space: "dev", Custom: true, Path: "tools"}
	s, err := core.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	shown, err := ReviewPlacement(t.Context(), s, keys, o)
	if err != nil || len(shown.Items) != 4 || shown.Items[0].Conflict == "" || shown.Items[1].Conflict == "" || shown.Items[3].Skip == "" {
		t.Fatalf("unexpected conflicts %+v, %v", shown, err)
	}
	if _, ok, err := core.SubmitPlacement(t.Context(), keys, o, shown); !ok || err != nil {
		t.Fatalf("submit: %+v %v", shown, err)
	}
	s = wait(t, core, func(s Snapshot) bool { return completed(s, "assign", domain.Success, keys[2]) })
	for _, r := range s.Rows {
		if r.Key == keys[2] {
			if r.LocalPath != filepath.Join(root, "tools", "ui") {
				t.Fatalf("unexpected path %q", r.LocalPath)
			}
		} else if r.Assignment != nil {
			t.Fatalf("conflicting project was assigned: %+v", r.Assignment)
		}
	}
}
