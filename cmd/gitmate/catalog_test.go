package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitmate/internal/config"
	"gitmate/internal/domain"
	"gitmate/internal/storage"
)

func runCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := command()
	cmd.SetArgs(args)
	var out bytes.Buffer
	cmd.SetOut(&out)
	err := cmd.ExecuteContext(t.Context())
	return out.String(), err
}

func TestCatalogViews(t *testing.T) {
	// Keep both the application lock and a live WAL writer. The workspace
	// deliberately does not exist: only the saved checkout state should matter.
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "catalog #1"))
	paths, err := config.ResolvePaths()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(err)
	unlock, err := paths.Lock()
	must(err)
	defer unlock()
	root := filepath.Join(t.TempDir(), "my code")
	cfg := config.Defaults()
	cfg.Workspaces = []config.Workspace{{Name: "work", Path: root, Default: true}}
	cfg.GitLab.Instances = []config.Instance{{Name: "lab", URL: "https://gitlab.example.com", TokenEnv: "LAB_TOKEN"}}
	cfg.GitHub.Instances = []config.Instance{{Name: "hub", TokenEnv: "HUB_TOKEN"}}
	must(config.WriteYAML(paths.Config, cfg))
	ctx := t.Context()
	s, err := storage.Open(ctx, paths.DB)
	must(err)
	defer s.Close()
	must(s.Register(ctx, cfg.Sources()))
	api := domain.Project{Key: domain.Key{Instance: "lab", ProjectID: 1}, NamespacePath: "org/api", HTTP: "https://gitlab.example.com/org/api.git"}
	worker := domain.Project{Key: domain.Key{Instance: "lab", ProjectID: 2}, NamespacePath: "org/worker"}
	old := domain.Project{Key: domain.Key{Instance: "lab", ProjectID: 3}, NamespacePath: "old/tool", Archived: true}
	secret := domain.Project{Key: domain.Key{Instance: "lab", ProjectID: 4}, NamespacePath: "org/private"}
	external := domain.Project{Key: domain.Key{Instance: "hub", ProjectID: 1}, NamespacePath: "other/lib"}
	must(s.ApplyDiscovery(ctx, "lab", []domain.Project{worker, api, secret, old}, nil))
	must(s.ApplyStarred(ctx, "lab", []domain.Project{api}))
	must(s.ApplyStarred(ctx, "hub", []domain.Project{external}))
	copyKey := domain.Key{Instance: "local", ProjectID: -1}
	assignments := []domain.Assignment{
		{Key: api.Key, WorkspacePath: root, RelativePath: "src/api"},
		{Key: copyKey, WorkspacePath: root, RelativePath: "copy", Origin: api.HTTP},
		{Key: secret.Key, WorkspacePath: root, RelativePath: "src/private"},
	}
	must(config.WriteYAML(paths.Assignments, map[string]any{
		"version": 1, "assignments": assignments, "hidden_projects": []domain.Key{secret.Key}, "hide_archived": true,
	}))
	must(s.SaveRepo(ctx, domain.Repository{Key: api.Key, Present: true, Git: domain.GitStatus{Dirty: true, Behind: 3}}))
	must(s.SaveRepo(ctx, domain.Repository{Key: copyKey, Present: true, FetchError: "offline"}))
	must(s.SaveRepo(ctx, domain.Repository{Key: secret.Key, Present: true}))
	must(os.Chmod(paths.Assignments, 0400))
	copies := "lab/org/api\t" + root + "/copy\nlab/org/api\t" + root + "/src/api\n"
	for _, tt := range []struct{ args, want string }{
		{"projects", copies + "lab/org/worker\n"},
		{"projects --all", "lab/old/tool\n" + copies + "lab/org/private\nlab/org/worker\n"},
		{"projects --tree", "lab\n└── org/\n    ├── api\t" + root + "/copy\n    ├── api\t" + root + "/src/api\n    └── worker\n"},
		{"local --list", root + "/copy\n" + root + "/src/api\n"},
		{"local --all -t", root + "\n├── copy\n└── src/\n    ├── api\n    └── private\n"},
		{"local --all=false --tree=false", root + "/copy\n" + root + "/src/api\n"},
		{"remote", "hub/other/lib\nlab/org/worker\n"},
		{"hidden", "lab/org/private\n"},
		{"hidden -t", "lab\n└── org/\n    └── private\n"},
		{"starred", "hub/other/lib\n" + copies},
		{"issues", "lab/org/api\n"},
		{"dirty", "lab/org/api\n"},
		{"outdated", "lab/org/api\n"},
		{"unassigned", "hub/other/lib\nlab/org/worker\n"},
		{"gitlab", copies + "lab/org/worker\n"},
		{"github", "hub/other/lib\n"},
		{"workspace work", "work/copy\nwork/src/api\n"},
	} {
		t.Run(tt.args, func(t *testing.T) {
			got, err := runCLI(t, strings.Fields(tt.args)...)
			if err != nil || got != tt.want {
				t.Fatalf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
	for _, args := range []string{"projects --tree --list", "workspace unknown", "local extra"} {
		if out, err := runCLI(t, strings.Fields(args)...); err == nil || out != "" {
			t.Fatalf("%s returned %q, %v", args, out, err)
		}
	}
	info, err := os.Stat(paths.Assignments)
	must(err)
	if info.Mode().Perm() != 0400 {
		t.Fatal("modified assignments permissions")
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("created workspace")
	}
}

func TestCatalogDoesNotInitializeFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	if out, err := runCLI(t, "local"); err == nil || out != "" {
		t.Fatalf("got %q, %v", out, err)
	}
	if files, err := os.ReadDir(home); err != nil || len(files) > 0 {
		t.Fatalf("unexpected files %v, %v", files, err)
	}
	if _, err := runCLI(t, "init"); err != nil {
		t.Fatal(err)
	}
	if out, err := runCLI(t, "projects", "--tree"); err != nil || out != "" {
		t.Fatalf("empty tree returned %q, %v", out, err)
	}
}
