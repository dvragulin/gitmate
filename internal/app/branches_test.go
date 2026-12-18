package app

import (
	"context"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gitmate/internal/domain"
	"gitmate/internal/git"
)

func TestBranchActions(t *testing.T) {
	ctx := context.Background()
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	server := httptest.NewServer(&cgi.Handler{Path: gitBin, Args: []string{"http-backend"}, Dir: root, InheritEnv: []string{"PATH"}, Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"}})
	defer server.Close()
	core, a, path := checkoutFixture(t, server.URL+"/origin.git")
	gitCmd := func(args ...string) string { return strings.TrimSpace(runGit(t, path, args...)) }
	bare := filepath.Join(root, "origin.git")
	gitCmd("clone", "--bare", path, bare)
	gitCmd("fetch", "origin")
	gitCmd("remote", "set-head", "origin", "main")
	gitCmd("switch", "-c", "feature")
	plan := func(o git.BranchOptions) BranchJob {
		t.Helper()
		r := core.ReviewBranches(ctx, []domain.Key{a.Key}, o.Kind)[0]
		if r.Problem != "" {
			t.Fatal(r.Problem)
		}
		action, reason := r.Refs.Plan(o)
		if reason != "" {
			t.Fatalf("%v: %s", o, reason)
		}
		return BranchJob{Key: a.Key, Path: path, Default: r.Default, Action: action}
	}
	var last int64
	apply := func(job BranchJob, want domain.OpStatus) {
		t.Helper()
		if err := core.RunBranches([]BranchJob{job}); err != nil {
			t.Fatal(err)
		}
		wait(t, core, func(s Snapshot) bool {
			for _, op := range s.Operations {
				if op.ID <= last || op.Status == domain.Pending || op.Status == domain.Running {
					continue
				}
				if op.Status != want {
					t.Fatalf("unexpected result %+v", op)
				}
				last = op.ID
				return true
			}
			return false
		})
	}
	run := func(o git.BranchOptions) { t.Helper(); apply(plan(o), domain.Success) }
	run(git.BranchOptions{Kind: "default", Fetch: true, Track: true, Pull: true})
	if gitCmd("branch", "--show-current") != "main" || gitCmd("rev-parse", "--abbrev-ref", "@{upstream}") != "origin/main" {
		t.Fatal("default switch or tracking failed")
	}
	gitCmd("branch", "--unset-upstream")
	run(git.BranchOptions{Kind: "upstream"})
	source := filepath.Join(root, "source")
	gitCmd("clone", bare, source)
	commit(t, source, "new", "remote commit")
	runGit(t, source, "push", "origin", "main")
	run(git.BranchOptions{Kind: "sync"})
	if _, err := os.Stat(filepath.Join(path, "new")); err != nil {
		t.Fatal(err)
	}
	run(git.BranchOptions{Kind: "switch", Name: "feature"})
	gitCmd("update-ref", "refs/remotes/origin/release", "HEAD")
	run(git.BranchOptions{Kind: "switch", Name: "release", Remote: true, Track: true})
	if gitCmd("rev-parse", "--abbrev-ref", "@{upstream}") != "origin/release" {
		t.Fatal("tracking branch not created")
	}
	run(git.BranchOptions{Kind: "prune"})
	if strings.Contains(gitCmd("branch", "-r"), "origin/release") || !strings.Contains(gitCmd("branch", "-r"), "origin/main") {
		t.Fatal("wrong origin refs pruned")
	}
	run(git.BranchOptions{Kind: "upstream", Name: "main"})
	run(git.BranchOptions{Kind: "default", Track: true})
	gitCmd("switch", "-c", "unmerged")
	commit(t, path, "only-here", "unique")
	gitCmd("switch", "main")
	clean := plan(git.BranchOptions{Kind: "clean"})
	if len(clean.Action.Candidates) != 2 {
		t.Fatal(clean)
	}
	gitCmd("branch", "new-after-review")
	apply(clean, domain.Failed)
	if gitCmd("branch", "--list", "feature") == "" {
		t.Fatal("stale plan removed branch")
	}
	run(git.BranchOptions{Kind: "clean"})
	if gitCmd("branch", "--list", "feature") != "" || gitCmd("branch", "--list", "unmerged") == "" {
		t.Fatal("wrong local branches deleted")
	}
	gitCmd("branch", "test")
	job := plan(git.BranchOptions{Kind: "switch", Name: "test"})
	if err := os.WriteFile(filepath.Join(path, "dirty"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	apply(job, domain.Failed)
	if gitCmd("branch", "--show-current") != "main" {
		t.Fatal("switched a dirty checkout")
	}
}
