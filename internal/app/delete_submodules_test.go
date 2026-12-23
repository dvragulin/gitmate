package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitmate/internal/domain"
)

func addTestSubmodule(t *testing.T, parent, name, path string) string {
	t.Helper()
	src := t.TempDir()
	runGit(t, src, "init", "--initial-branch=main")
	commit(t, src, "file", "original")
	runGit(t, parent, "-c", "protocol.file.allow=always", "submodule", "add", "--name", name, src, path)
	runGit(t, parent, "commit", "-m", "Add submodule")
	sub := filepath.Join(parent, path)
	runGit(t, sub, "switch", "--detach")
	return sub
}

func TestDeleteRegisteredSubmodules(t *testing.T) {
	core, a, root := deletionFixture(t)
	sub := addTestSubmodule(t, root, "lib", "deps/lib")
	nested := addTestSubmodule(t, sub, "nested/child", "nested/child")
	// Publish the parent submodule commit to its test remote so it is backed up.
	runGit(t, sub, "push", "origin", "HEAD:refs/heads/with-child")
	runGit(t, root, "add", "deps/lib")
	runGit(t, root, "commit", "-m", "Update lib")
	if err := core.git.VerifyMovable(t.Context(), root, []string{a.Origin}); err == nil || !strings.Contains(err.Error(), ".git/modules") {
		t.Fatalf("move restriction: %v", err)
	}
	plans, err := core.PlanDelete(t.Context(), []domain.Key{a.Key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if mods := plans[0].Submodules; len(mods) != 2 || mods[0].Path != sub || mods[1].Path != nested {
		t.Fatalf("submodules: %+v", mods)
	}
	if err := core.DeleteCheckouts(plans); err != nil {
		t.Fatal(err)
	}
	wait(t, core, func(s Snapshot) bool { return completed(s, "delete", domain.Success, a.Key) })
	if _, err := os.Lstat(root); !os.IsNotExist(err) {
		t.Fatalf("checkout still present: %v", err)
	}
}

func TestDeleteSubmoduleGuards(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"untracked", "untracked files"},
		{"modified", "uncommitted changes"},
		{"stash", "stashes"},
		{"local branch", "remote-tracking"},
		{"different HEAD", "HEAD"},
		{"unregistered", "unverified submodule"},
		{"bad gitlink", "gitlink"},
		{"worktree", "cannot safely delete"},
		{"uninitialized metadata", "initialized submodule"},
		{"redirected worktree", "redirected"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core, a, root := deletionFixture(t)
			sub := addTestSubmodule(t, root, "lib", "lib")
			switch tc.name {
			case "modified", "untracked", "stash":
				name := "file"
				if tc.name == "untracked" {
					name = "new"
				}
				if err := os.WriteFile(filepath.Join(sub, name), []byte("modified"), 0600); err != nil {
					t.Fatal(err)
				}
				if tc.name == "stash" {
					runGit(t, sub, "stash", "push")
				}
			case "local branch":
				runGit(t, sub, "switch", "-c", "topic")
				commit(t, sub, "file", "local only")
				runGit(t, sub, "switch", "--detach", "origin/main")
			case "different HEAD":
				commit(t, sub, "file", "new HEAD")
			case "unregistered":
				runGit(t, root, "config", "-f", ".gitmodules", "--remove-section", "submodule.lib")
			case "bad gitlink":
				runGit(t, root, "rm", "--cached", "lib")
			case "worktree":
				runGit(t, sub, "worktree", "add", "--detach", filepath.Join(t.TempDir(), "other"))
			case "uninitialized metadata":
				runGit(t, root, "submodule", "deinit", "-f", "lib")
			case "redirected worktree":
				if err := os.Rename(sub, sub+"-old"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(sub+"-old", sub); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := core.PlanDelete(t.Context(), []domain.Key{a.Key}, nil); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
		})
	}
}

func TestDeleteSubmoduleRecheck(t *testing.T) {
	for _, test := range []string{"new file", "branch changed", "nested repository"} {
		t.Run(test, func(t *testing.T) {
			core, a, root := deletionFixture(t)
			sub := addTestSubmodule(t, root, "lib", "lib")
			runGit(t, root, "config", "submodule.lib.ignore", "all")
			plans, err := core.PlanDelete(t.Context(), []domain.Key{a.Key}, nil)
			if err != nil {
				t.Fatal(err)
			}
			switch test {
			case "new file":
				if err := os.WriteFile(filepath.Join(sub, "new"), []byte("important"), 0600); err != nil {
					t.Fatal(err)
				}
			case "branch changed":
				runGit(t, sub, "switch", "main")
			case "nested repository":
				runGit(t, root, "init", "independent")
				// Confirm the parent status again so only the nested checkout guard prevents deletion.
				plans, err = core.PlanDelete(t.Context(), []domain.Key{a.Key}, nil)
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := core.DeleteCheckouts(plans); err != nil {
				t.Fatal(err)
			}
			wait(t, core, func(s Snapshot) bool { return completed(s, "delete", domain.Failed, a.Key) })
			if _, err := os.Stat(filepath.Join(sub, "file")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
