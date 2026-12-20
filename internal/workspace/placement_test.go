package workspace

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gitmate/internal/domain"
)

func TestPlacementStaysInsideRoot(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "root")
	for _, name := range []string{"root/team", "root/other/.git", "outside/child"} {
		if err := os.MkdirAll(filepath.Join(base, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(base, "outside"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	project := domain.Project{NamespacePath: "group/project"}
	for _, path := range []string{"../outside", "/absolute", ".git/subdir", "team//two", "team/../other", "~/folder"} {
		for _, batch := range []bool{false, true} {
			if _, err := CustomAssignment(project, domain.Assignment{}, "test", path, batch); err == nil {
				t.Errorf("accepted %q (batch %t)", path, batch)
			}
		}
	}
	for _, path := range []string{"link", "other", "../outside"} {
		change := Change{After: domain.Assignment{WorkspacePath: root}, To: filepath.Join(root, path, "new")}
		if err := Probe(&change, false); err == nil {
			t.Errorf("accepted unsafe path %s", path)
		}
		if got, _ := CompleteDirectory(root, path+"/"); len(got) != 0 {
			t.Errorf("offered %v in %s", got, path)
		}
	}
	matches, err := CompleteDirectory(root, "")
	if err != nil || !slices.Equal(matches, []string{"team/"}) {
		t.Fatalf("completion: %v, %v", matches, err)
	}
	if free := FreeSpace(filepath.Join(root, "new")); free < 0 {
		t.Fatal("no free space estimate for a new root")
	}
}
