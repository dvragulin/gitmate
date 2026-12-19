package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadAndLock(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	paths, err := ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := paths.Lock()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if second, err := paths.Lock(); err == nil {
		second()
		t.Fatal("second process acquired the lock")
	}
	cfg, err := Load(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Workers.API != 8 || cfg.Workers.Clone != 3 || cfg.Workers.Fetch != 4 || cfg.Sync.Fetch.Interval != time.Hour ||
		cfg.Sync.Discovery.Interval != 15*time.Minute || cfg.Sync.Discovery.OnStartup || !cfg.Sync.Discovery.Enabled || cfg.Sync.Status.Interval != 30*time.Second {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	spec := "version: 1\nworkspaces:\n  - name: other\n    path: ~/other\nsync:\n  fetch:\n    interval: 35m\n"
	if err := os.WriteFile(paths.Config, []byte(spec), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Sync.Fetch.Interval != 35*time.Minute || !cfg.Sync.Fetch.OnStartup || cfg.Workspaces[0].Path != "~/other" {
		t.Fatalf("partial YAML lost defaults: %+v", cfg)
	}
	data, err := os.ReadFile(paths.Config)
	if err != nil || string(data) != spec {
		t.Fatalf("first run overwrote user settings: %q, %v", data, err)
	}
	info, err := os.Stat(paths.Config)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("config permissions: %v, %v", info, err)
	}
	for _, interval := range []string{"0s", "garbage", "-1h", "5"} {
		if err := os.WriteFile(paths.Config, []byte(strings.Replace(spec, "35m", interval, 1)), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(paths.Config); err == nil {
			t.Errorf("accepted interval %q", interval)
		}
	}
}

func TestDefaultPathsAndValidate(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	p, err := ResolvePaths()
	if err != nil || p.Dir != filepath.Join(home, ".config", "gitmate") {
		t.Fatalf("paths=%+v err=%v", p, err)
	}
	root, err := ExpandRoot("~/repos")
	if err != nil || root != filepath.Join(home, "repos") {
		t.Fatalf("root=%q err=%v", root, err)
	}
	cfg := Defaults()
	cfg.GitLab.Instances = []Instance{{"Example", "https://example.test", "ONE_TOKEN", "ssh"}, {"example", "https://example.test", "TWO_TOKEN", "ssh"}}
	if err := cfg.Validate(); err == nil {
		t.Fatal("duplicate case-folded instance names were accepted")
	}
	cfg.GitLab.Instances = cfg.GitLab.Instances[:1]
	cfg.GitLab.Instances[0].URL = "https://person:token@example.test"
	if err := cfg.Validate(); err == nil || strings.Contains(err.Error(), "person:token") {
		t.Fatalf("unexpected URL validation: %v", err)
	}
}

func TestGitHubSourceDefaultsAndUniqueNames(t *testing.T) {
	cfg := Defaults()
	cfg.GitHub.Instances = []Instance{{Name: "github", TokenEnv: "GITMATE_GITHUB_TOKEN"}}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	got := cfg.Sources()
	if len(got) != 1 || got[0].Provider != GitHubProvider || got[0].URL != "https://api.github.com" || got[0].CloneProtocol != "ssh" {
		t.Fatalf("unexpected GitHub defaults: %+v", got)
	}
	cfg.GitLab.Instances = []Instance{{Name: "GitHub", URL: "https://gitlab.example.test", TokenEnv: "TEST_TOKEN"}}
	if err := cfg.Validate(); err == nil {
		t.Fatal("duplicate source names would share a catalog identity")
	}
}

func TestAPISourcesRequireHTTPSOutsideLoopback(t *testing.T) {
	for _, test := range []struct {
		address string
		wantOK  bool
	}{
		{"https://git.example.test", true},
		{"http://127.0.0.1:8000", true},
		{"http://[::1]:8000", true},
		{"http://git.example.test", false},
		{"http://localhost:8000", false},
	} {
		t.Run(test.address, func(t *testing.T) {
			for _, github := range []bool{false, true} {
				cfg := Defaults()
				source := Instance{Name: "example", URL: test.address, TokenEnv: "TEST_TOKEN"}
				if github {
					cfg.GitHub.Instances = []Instance{source}
				} else {
					cfg.GitLab.Instances = []Instance{source}
				}
				err := cfg.Validate()
				if (err == nil) != test.wantOK {
					t.Errorf("GitHub=%v: Validate() = %v, want success %v", github, err, test.wantOK)
				}
			}
		})
	}
}

func TestWorkspaceValidation(t *testing.T) {
	defaults := Defaults()
	if !defaults.UI.AutoScan || len(defaults.Workspaces) != 1 || !defaults.Workspaces[0].Default {
		t.Fatal("unexpected workspace defaults")
	}
	root := t.TempDir()
	for _, roots := range [][]Workspace{
		{},
		{{Name: "main", Path: root}, {Name: "MAIN", Path: t.TempDir()}},
		{{Name: "main", Path: root}, {Name: "other", Path: filepath.Join(root, "nested")}},
		{{Name: "main", Path: root, Default: true}, {Name: "other", Path: t.TempDir(), Default: true}},
		{{Name: "main", Path: "relative"}},
		{{Name: "main", Path: filepath.Join(root, ".git", "objects")}},
	} {
		cfg := defaults
		cfg.Workspaces = roots
		if err := cfg.Validate(); err == nil {
			t.Fatalf("invalid workspaces accepted: %+v", roots)
		}
	}
}
