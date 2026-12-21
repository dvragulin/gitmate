package tui

import (
	"path"
	"time"

	"gitmate/internal/app"
	"gitmate/internal/config"
	"gitmate/internal/domain"
)

// Demo uses the normal UI with an in-memory catalog and no application backend.
func Demo(version, language string) Session {
	now := time.Now()
	state := app.Snapshot{RowsVersion: 1, Workspaces: []config.Workspace{{Name: "work", Path: "/workspace/GIT/work", Default: true}, {Name: "personal", Path: "/workspace/GIT/personal"}}, Instances: []domain.InstanceState{
		{Name: "acme", Provider: config.GitLabProvider, Status: "ONLINE", LastSuccess: now.Add(-4 * time.Minute), NextDiscovery: now.Add(11 * time.Minute)},
		{Name: "demo", Provider: config.GitHubProvider, Status: "ONLINE", LastSuccess: now.Add(-12 * time.Minute), NextDiscovery: now.Add(3 * time.Minute)},
	}}
	paths := []string{
		"platform/services/billing", "platform/services/catalog", "platform/services/gateway",
		"platform/services/identity", "platform/services/notifications", "platform/services/orders",
		"platform/tools/cli", "platform/tools/metrics", "platform/tools/release",
		"platform/web/dashboard", "platform/web/design-system", "platform/web/docs", "platform/web/store",
		"team/examples", "team/playground", "team/sdk", "team/templates",
	}
	for i, full := range paths {
		source, provider, space := "acme", config.GitLabProvider, "work"
		if path.Dir(full) == "team" {
			source, provider, space = "demo", config.GitHubProvider, "personal"
		}
		key := domain.Key{Instance: source, ProjectID: int64(i + 1)}
		name := path.Base(full)
		r := domain.Row{Project: domain.Project{
			Key: key, Name: name, Path: name, Namespace: path.Dir(full), NamespacePath: full,
			Starred:  name == "metrics" || name == "playground" || name == "templates",
			StarOnly: name == "playground",
			Provider: provider, DefaultBranch: "main", Available: true, Visibility: "private",
			Description: "Example repository for the " + name + " project.",
			Web:         "https://example.org/" + full, LastActivity: now.Add(-time.Duration(i+1) * time.Hour),
		}}
		if i%3 != 2 {
			r.Assignment = &domain.Assignment{Key: key, Workspace: space, RelativePath: full, Managed: true}
			r.LocalPath = path.Join("/workspace/GIT", space, full)
			r.Repo = domain.Repository{Key: key, Present: true, LastFetch: now.Add(-10 * time.Minute), Git: domain.GitStatus{Branch: "main", Upstream: "origin/main"}}
			switch i {
			case 1, 9:
				r.Repo.Git.Behind = 3
			case 3:
				r.Repo.Git.Branch = "feature/login"
				r.Repo.Git.Upstream = "origin/feature/login"
				r.Repo.Git.Ahead = 2
			case 6:
				r.Repo.Git.Dirty = true
				r.Repo.Git.Changed = 2
			case 10:
				r.Repo.Git.Upstream = ""
			}
		}
		state.Rows = append(state.Rows, r)
	}
	for i, k := range []int{4, 0, 1, 7, 9} {
		op := domain.Operation{ID: int64(5 - i), Key: state.Rows[k].Key, Kind: "fetch", Status: domain.Success, Started: now.Add(-time.Duration(i+1) * time.Minute), Finished: now.Add(-time.Duration(i) * time.Minute)}
		if i == 0 {
			op.Status = domain.Running
			op.Progress = "Receiving objects: 68%"
			op.Finished = time.Time{}
		}
		if i == 1 {
			op.Kind = "pull"
		}
		if i == 3 {
			op.Status = domain.Failed
			op.Error = "Example network timeout"
		}
		state.Operations = append(state.Operations, op)
		state.Rows[k].Operation = &op
	}
	ui := config.Defaults().UI
	ui.Language, ui.Icons, ui.Reactive = language, "unicode", false
	m := NewWithSettings(nil, state, Settings{ui: ui, palette: defaultPalette(), theme: "default", Version: version + " · demo"}).(*model)
	m.demo, m.workspace = true, "/workspace/GIT"
	m.firstProject()
	return m
}

func (m *model) readOnly() { m.notify(m.tr("Demo is read-only"), false) }
