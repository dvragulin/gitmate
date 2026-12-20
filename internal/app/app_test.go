package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gitmate/internal/config"
	"gitmate/internal/domain"
	"gitmate/internal/git"
	"gitmate/internal/scheduler"
)

func TestWorkspaceLifecycle(t *testing.T) {
	// Keep local Git preferences and hooks out of the mock server workflow.
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	remotes := filepath.Join(root, "server")
	if err := os.MkdirAll(filepath.Join(remotes, "team"), 0700); err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(remotes, "team", "repo.git")
	source := filepath.Join(root, "source")
	runGit(t, root, "init", "--bare", "--initial-branch=main", bare)
	runGit(t, root, "init", "--initial-branch=main", source)
	commit(t, source, "one", "initial commit")
	runGit(t, source, "remote", "add", "origin", bare)
	runGit(t, source, "push", "-u", "origin", "main")
	cgiGit := &cgi.Handler{Path: gitBin, Args: []string{"http-backend"}, Dir: remotes, InheritEnv: []string{"PATH"},
		Env: []string{"GIT_PROJECT_ROOT=" + remotes, "GIT_HTTP_EXPORT_ALL=1"}}
	var failPage atomic.Bool
	var omitSecond atomic.Bool
	var renamed atomic.Bool
	var projectRequests atomic.Int32
	api := func(secondary bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if strings.Contains(r.URL.Path, ".git/") {
				if r.Header.Get("PRIVATE-TOKEN") != "" {
					t.Error("Git received a GitLab API token")
				}
				cgiGit.ServeHTTP(w, r)
				return
			}
			address, name, token := "http://"+r.Host, "team/repo", "primary-secret"
			if secondary {
				name, token = "other/service", "secondary-secret"
			}
			if r.Header.Get("PRIVATE-TOKEN") != token {
				http.Error(w, "bad token", http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/api/v4/projects":
				if r.URL.Query().Get("starred") == "true" {
					fmt.Fprint(w, "[]")
					return
				}
				projectRequests.Add(1)
				if r.URL.Query().Get("id_after") == "1" && !secondary {
					if failPage.Load() {
						http.Error(w, "private details", http.StatusForbidden)
						return
					}
					if omitSecond.Load() {
						fmt.Fprint(w, "[]")
						return
					}
					_ = json.NewEncoder(w).Encode([]map[string]any{{"id": 2, "name": "docs", "path": "docs", "path_with_namespace": "team/docs"}})
					return
				}
				if !secondary {
					w.Header().Set("Link", fmt.Sprintf("<%s/api/v4/projects?id_after=1>; something; rel=\"next\"", address))
					if renamed.Load() {
						name = "new-group/renamed"
					}
				}
				_ = json.NewEncoder(w).Encode([]map[string]any{{
					"id": 1, "name": filepath.Base(name), "path": filepath.Base(name), "path_with_namespace": name,
					"http_url_to_repo": address + "/team/repo.git", "web_url": address + "/" + name, "default_branch": "main",
					"namespace": map[string]string{"full_path": filepath.Dir(name)}, "topics": []string{"gitmate"},
				}})
			case "/api/v4/groups":
				fmt.Fprint(w, `[{"id":1,"name":"Team","path":"team","full_path":"team"}]`)
			default:
				http.NotFound(w, r)
			}
		}
	}
	primary := httptest.NewServer(api(false))
	defer primary.Close()
	secondary := httptest.NewServer(api(true))
	defer secondary.Close()
	t.Setenv("TEST_GITMATE_ONE_TOKEN", "primary-secret")
	t.Setenv("TEST_GITMATE_TWO_TOKEN", "secondary-secret")
	t.Setenv("TEST_GITMATE_ABSENT", "")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Defaults()
	cfg.Workspaces = []config.Workspace{{Name: "home", Path: filepath.Join(root, "ws", "home"), Default: true}, {Name: "moved", Path: filepath.Join(root, "ws", "moved"), Default: false}}
	cfg.Sync.Discovery.OnStartup = true
	cfg.Sync.Discovery.Interval = time.Hour
	cfg.Sync.Fetch.Interval = 500 * time.Millisecond
	cfg.Sync.Status.Interval = 50 * time.Millisecond
	cfg.GitLab.Instances = []config.Instance{
		{Name: "first", URL: primary.URL, TokenEnv: "TEST_GITMATE_ONE_TOKEN", CloneProtocol: "http"},
		{Name: "second", URL: secondary.URL, TokenEnv: "TEST_GITMATE_TWO_TOKEN", CloneProtocol: "http"},
		{Name: "absent", URL: secondary.URL, TokenEnv: "TEST_GITMATE_ABSENT", CloneProtocol: "http"},
	}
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
	core, err := Open(ctx, paths)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if core != nil {
			_ = core.Close()
		}
	})
	core.Start()
	key := domain.Key{Instance: "first", ProjectID: 1}
	wait(t, core, func(s Snapshot) bool {
		api := s.Metrics[scheduler.API]
		return api.Active == 0 && api.Pending == 0 && len(s.Rows) == 3 && len(s.Groups) == 2 && instanceStatus(s, "first") == "ONLINE" &&
			instanceStatus(s, "second") == "ONLINE" && instanceStatus(s, "absent") == "NO TOKEN"
	})
	if projectRequests.Load() < 3 {
		t.Fatal("paginated discovery did not fetch all pages")
	}

	failPage.Store(true)
	renamed.Store(true)
	omitSecond.Store(true)
	if err := core.Discover(true); err != nil {
		t.Fatal(err)
	}
	cached := wait(t, core, func(s Snapshot) bool { return instanceStatus(s, "first") == "OFFLINE" })
	if row := projectRow(cached, key); row.NamespacePath != "team/repo" || !row.Available || !row.Stale || !row.SourceOffline ||
		!projectRow(cached, domain.Key{Instance: "first", ProjectID: 2}).Available {
		t.Fatalf("partial discovery altered cached metadata: %+v", cached.Rows)
	}
	failPage.Store(false)
	omitSecond.Store(false)
	renamed.Store(false)
	keys := []domain.Key{key}
	options := Placement{Space: "home", Clone: true, Prefix: "team"}
	shown, err := ReviewPlacement(ctx, cached, keys, options)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(cfg.Workspaces[0].Path, "repo"); shown.Items[0].Change.To != want {
		t.Fatal(shown)
	}
	if _, ok, err := core.SubmitPlacement(ctx, keys, options, shown); err != nil || !ok {
		t.Fatalf("submit clone %v %v", ok, err)
	}
	cloned := wait(t, core, func(s Snapshot) bool {
		row := projectRow(s, key)
		return row.Assignment != nil && row.Assignment.Managed && row.Repo.Present && row.Repo.Git.Upstream == "origin/main"
	})
	path := projectRow(cloned, key).LocalPath
	if n, partial := core.GroupUsage(ctx, []domain.Key{key}); n <= 0 || partial {
		t.Fatalf("checkout usage %d, partial %v", n, partial)
	}
	stopped, stop := context.WithCancel(ctx)
	stop()
	if n, partial := core.GroupUsage(stopped, []domain.Key{key}); n != 0 || !partial {
		t.Fatal("cancelled scan continued")
	}
	if info, err := os.Stat(filepath.Join(path, "one")); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("clone did not publish working files: %v", err)
	}
	commit(t, source, "two", "remote update")
	runGit(t, source, "push")
	if err := core.Fetch([]domain.Key{key}, true); !errors.Is(err, errFetchPaused) {
		t.Fatalf("manual fetch while offline: %v", err)
	}
	if err := core.RunBranches([]BranchJob{{Key: key, Action: git.BranchAction{BranchOptions: git.BranchOptions{Kind: "sync"}}}}); !errors.Is(err, errFetchPaused) {
		t.Fatalf("sync while offline: %v", err)
	}
	if err := core.Discover(true); err != nil {
		t.Fatal(err)
	}
	wait(t, core, func(s Snapshot) bool {
		row := projectRow(s, key)
		return !row.SourceOffline && row.Repo.Git.Behind == 1 && !row.Repo.LastFetch.IsZero()
	})
	if _, err := os.Stat(filepath.Join(path, "two")); !os.IsNotExist(err) {
		t.Fatalf("periodic fetch modified working files: %v", err)
	}
	if err := core.Pull([]domain.Key{key}); err != nil {
		t.Fatal(err)
	}
	wait(t, core, func(s Snapshot) bool {
		return completed(s, "pull", domain.Success, key) && projectRow(s, key).Repo.Git.Behind == 0
	})
	if _, err := os.Stat(filepath.Join(path, "two")); err != nil {
		t.Fatalf("explicit pull did not update work tree: %v", err)
	}

	commit(t, path, "local", "local branch work")
	commit(t, source, "three", "divergent remote update")
	runGit(t, source, "push")
	if err := os.WriteFile(filepath.Join(path, "one"), []byte("working tree edits"), 0600); err != nil {
		t.Fatal(err)
	}
	wait(t, core, func(s Snapshot) bool {
		git := projectRow(s, key).Repo.Git
		return git.Ahead == 1 && git.Behind == 1 && git.Dirty
	})
	if err := core.Pull([]domain.Key{key}); err != nil {
		t.Fatal(err)
	}
	wait(t, core, func(s Snapshot) bool { return completed(s, "pull", domain.Failed, key) })
	renamed.Store(true)
	omitSecond.Store(true)
	if err := core.Discover(true); err != nil {
		t.Fatal(err)
	}
	now := wait(t, core, func(s Snapshot) bool { return projectRow(s, key).NamespacePath == "new-group/renamed" })
	if row := projectRow(now, domain.Key{Instance: "first", ProjectID: 2}); row.Name != "docs" || row.Available {
		t.Fatalf("complete discovery did not retain the unavailable project: %+v", row)
	}
	plan, err := core.PlanAssign([]domain.Key{key}, "moved", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := core.Commit(plan, nil); err != nil {
		t.Fatal(err)
	}
	moved := wait(t, core, func(s Snapshot) bool {
		return projectRow(s, key).Workspace() == "moved" && completed(s, "assign", domain.Success, key)
	})
	row := projectRow(moved, key)
	if row.Assignment.RelativePath != "repo" || row.Assignment.Origin != primary.URL+"/team/repo.git" {
		t.Fatalf("move lost frozen placement: %+v", row.Assignment)
	}
	if data, err := os.ReadFile(filepath.Join(row.LocalPath, "one")); err != nil || string(data) != "working tree edits" {
		t.Fatalf("move lost working changes: %q, %v", data, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("old clone path still exists: %v", err)
	}
	if err := core.EditWorkspace("moved", "new-space", row.Assignment.WorkspacePath); err != nil {
		t.Fatal(err)
	}
	afterRename, err := core.Snapshot()
	if err != nil || projectRow(afterRename, key).LocalPath != row.LocalPath || projectRow(afterRename, key).Workspace() != "new-space" {
		t.Fatal("rename changed path", err)
	}

	if err := core.Close(); err != nil {
		t.Fatal(err)
	}
	core = nil
	if err := os.Remove(paths.DB); err != nil {
		t.Fatal(err)
	}
	primary.Close()
	core, err = Open(ctx, paths)
	if err != nil {
		t.Fatal(err)
	}
	core.Start()
	reopened := wait(t, core, func(s Snapshot) bool { return projectRow(s, key).Repo.Present })
	row = projectRow(reopened, key)
	if row.Available || !row.Repo.Git.Dirty || row.Workspace() != "new-space" || !row.Assignment.Managed {
		t.Fatalf("catalog deletion or offline startup lost repository: %+v", row)
	}
	if err := os.Rename(row.LocalPath, filepath.Join(root, "offline-backup")); err != nil {
		t.Fatal(err)
	}
	missing := wait(t, core, func(s Snapshot) bool { return projectRow(s, key).Status("missing") })
	if r := projectRow(missing, key); r.Assignment == nil || !r.Assignment.Managed || r.Workspace() != "new-space" {
		t.Fatalf("missing checkout lost persistent placement: %+v", r)
	}
	if data, err := os.ReadFile(paths.Log); err != nil || strings.Contains(string(data), "primary-secret") || strings.Contains(string(data), "secondary-secret") {
		t.Fatalf("GitLab token leaked or log missing: %v", err)
	}
}

func runGit(t *testing.T, dir string, arguments ...string) string {
	t.Helper()
	args := append([]string{"-C", dir, "-c", "user.name=GitMate Test", "-c", "user.email=test@example.test", "-c", "commit.gpgsign=false"}, arguments...)
	cmd := exec.Command("git", args...)
	data, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", arguments, err, data)
	}
	return string(data)
}

func commit(t *testing.T, dir, file, message string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(message), 0600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "--", file)
	runGit(t, dir, "commit", "-m", message)
}

func wait(t *testing.T, core *App, pred func(Snapshot) bool) Snapshot {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	var s Snapshot
	for {
		var err error
		s, err = core.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		if pred(s) {
			return s
		}
		if time.Now().After(deadline) {
			t.Fatalf("condition timed out: instances=%+v rows=%+v operations=%+v", s.Instances, s.Rows, s.Operations)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func instanceStatus(s Snapshot, name string) string {
	for _, inst := range s.Instances {
		if inst.Name == name {
			return inst.Status
		}
	}
	return ""
}

func projectRow(s Snapshot, key domain.Key) domain.Row {
	for _, row := range s.Rows {
		if row.Project.Key == key {
			return row
		}
	}
	return domain.Row{}
}

func completed(s Snapshot, kind string, status domain.OpStatus, key domain.Key) bool {
	for _, op := range s.Operations {
		if op.Kind == kind && op.Key == key && op.Status == status {
			return true
		}
	}
	return false
}

func TestQueuedFetchStopsWhenSourceGoesOffline(t *testing.T) {
	core, a, _ := checkoutFixture(t, "http://127.0.0.1:1/team/repo.git")
	ctx := context.Background()
	if err := core.store.Register(ctx, []config.Source{{Instance: config.Instance{Name: a.Instance, URL: "https://example.test"}}}); err != nil {
		t.Fatal(err)
	}
	release, err := core.scheduler.Hold(a.Key)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := core.Fetch([]domain.Key{a.Key}, true); err != nil {
		t.Fatal(err)
	}
	if err := core.store.DiscoveryState(ctx, a.Instance, "OFFLINE", "timeout"); err != nil {
		t.Fatal(err)
	}
	release()
	wait(t, core, func(s Snapshot) bool { return completed(s, "fetch", domain.Cancelled, a.Key) })
	repo, err := core.store.Repo(ctx, a.Key)
	if err != nil || !repo.LastFetchAttempt.IsZero() || repo.Failures != 0 {
		t.Fatalf("queued fetch ran while offline: %+v %v", repo, err)
	}
}

func TestFetchBackoff(t *testing.T) {
	now := time.Now()
	repo := domain.Repository{}
	asIs := func(s string) string { return s }
	for _, delay := range []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, time.Hour} {
		updateFetch(&repo, errors.New("timeout"), now, time.Hour, asIs)
		if !repo.NextFetch.Equal(now.Add(delay)) {
			t.Fatalf("failures=%d next=%s want delay=%s", repo.Failures, repo.NextFetch, delay)
		}
	}
	updateFetch(&repo, &git.CommandError{Auth: true, Message: "access denied"}, now, time.Hour, asIs)
	if repo.NextFetch.UnixMilli() != -1 || repo.FetchStatus != "AUTH REQUIRED" {
		t.Fatalf("auth was scheduled again: %+v", repo)
	}
	updateFetch(&repo, nil, now, 42*time.Minute, asIs)
	if !repo.NextFetch.Equal(now.Add(42*time.Minute)) || repo.Failures != 0 || !repo.LastFetch.Equal(now) || repo.FetchError != "" {
		t.Fatalf("success did not reset fetch: %+v", repo)
	}
}

func TestGitLabAndGitHubShareCatalogWithoutSharingProjectIDs(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("TEST_GITLAB_SOURCE", "gitlab-test-token")
	t.Setenv("TEST_GITHUB_SOURCE", "github-test-token")
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/lab/api/v4/projects":
			if r.Header.Get("PRIVATE-TOKEN") != "gitlab-test-token" {
				t.Error("GitLab did not receive its own token")
			}
			fmt.Fprint(w, `[{"id":42,"name":"lab-project","path":"lab-project","path_with_namespace":"team/lab-project"}]`)
		case "/lab/api/v4/groups":
			fmt.Fprint(w, "[]")
		case "/hub/user/starred":
			fmt.Fprint(w, "[]")
		case "/hub/user/repos":
			if r.Header.Get("Authorization") != "Bearer github-test-token" ||
				r.URL.Query().Get("affiliation") != "owner,organization_member" {
				t.Error("GitHub discovery used the wrong token or affiliation")
			}
			fmt.Fprint(w, `[{"id":42,"name":"hub-project","full_name":"org/hub-project","owner":{"id":1,"login":"org"},"ssh_url":"git@github.com:org/hub-project.git","html_url":"https://github.com/org/hub-project"}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer host.Close()

	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Defaults()
	cfg.Workspaces[0].Path = filepath.Join(root, "workspace")
	cfg.GitLab.Instances = []config.Instance{{Name: "lab", URL: host.URL + "/lab", TokenEnv: "TEST_GITLAB_SOURCE"}}
	cfg.GitHub.Instances = []config.Instance{{Name: "hub", URL: host.URL + "/hub", TokenEnv: "TEST_GITHUB_SOURCE"}}
	unlock, err := paths.Lock()
	if err != nil {
		t.Fatal(err)
	}
	err = config.WriteYAML(paths.Config, cfg)
	unlock()
	if err != nil {
		t.Fatal(err)
	}

	core, err := Open(context.Background(), paths)
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	core.Start()
	initial, err := core.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if initial.Metrics[scheduler.API].Busy() || len(initial.Operations) != 0 || len(initial.Rows) != 0 {
		t.Fatal("default startup queued discovery")
	}
	if err := core.Discover(true); err != nil {
		t.Fatal(err)
	}
	s := wait(t, core, func(s Snapshot) bool {
		return len(s.Rows) == 2 && instanceStatus(s, "lab") == "ONLINE" && instanceStatus(s, "hub") == "ONLINE"
	})
	lab := projectRow(s, domain.Key{Instance: "lab", ProjectID: 42})
	hub := projectRow(s, domain.Key{Instance: "hub", ProjectID: 42})
	if lab.Provider != config.GitLabProvider || hub.Provider != config.GitHubProvider ||
		hub.NamespacePath != "org/hub-project" || hub.SSH != "git@github.com:org/hub-project.git" {
		t.Fatalf("sources were not preserved in the catalog: %+v %+v", lab, hub)
	}
}
