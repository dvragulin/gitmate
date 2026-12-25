package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gitmate/internal/config"
	"gitmate/internal/domain"
	"gitmate/internal/git"
	"gitmate/internal/scheduler"
	"gitmate/internal/storage"
	"gitmate/internal/workspace"
)

type ScanProgress struct {
	Startup          bool
	Completed, Total int
}

type rowCache struct {
	operations   map[domain.Key]domain.Operation
	roots        []config.Workspace
	offlineRoots map[string]bool
	origins      map[string]domain.Key
	links        workspace.Checkouts

	metadata, repositories, jobs, visibility uint64
	assignments                              map[domain.Key]domain.Assignment
	stale, offline, staleStars               map[string]bool
	pending                                  int
	groups                                   []domain.Group
	rows                                     []domain.Row
	version                                  uint64
}

type Snapshot struct {
	ProjectOps   map[domain.Key]domain.Operation
	RowsVersion  uint64
	LocalScan    ScanProgress
	Rows         []domain.Row
	Groups       []domain.Group
	Instances    []domain.InstanceState
	Operations   []domain.Operation
	Workspaces   []config.Workspace
	OfflineRoots map[string]bool
	Visibility   workspace.Visibility
	Metrics      map[scheduler.Pool]scheduler.Metrics
	Recovery     []string
}

// Preserve the server namespace even when a custom path renames the checkout
// and the source is temporarily absent from the catalog.
func assignedProject(a domain.Assignment) domain.Project {
	path := a.RelativePath
	if a.ProjectPath != "" {
		path = a.ProjectPath
	} else if a.NamespaceRoot != "" {
		path = a.NamespaceRoot + "/" + path
	}
	return domain.Project{Key: a.Key, Name: a.Key.String(), NamespacePath: path, Namespace: a.NamespaceRoot}
}

func (a *App) Snapshot() (Snapshot, error) {
	a.snapshotMu.Lock()
	defer a.snapshotMu.Unlock()
	workspaces, assignments, visibility := a.workspace.Snapshot()
	// Read pending keys first. A scan that completes during the SQLite read
	// may stay Checking for one more frame but cannot briefly show Missing.
	a.scanMu.Lock()
	offlineRoots := a.offlineRoots
	scan, checking, started := a.localScan, maps.Clone(a.unchecked), a.started
	a.scanMu.Unlock()
	catalog, err := a.store.Catalog(a.ctx)
	if err != nil {
		return Snapshot{}, err
	}
	s := Snapshot{LocalScan: scan, Workspaces: workspaces, OfflineRoots: offlineRoots, Visibility: visibility, Operations: catalog.Operations, Metrics: a.scheduler.Metrics()}
	for _, item := range a.recovery {
		s.Recovery = append(s.Recovery, item.Message)
	}
	s.populate(a.cfg, catalog, assignments, checking, started, &a.cachedRows)
	return s, nil
}

// ReadSnapshot joins persisted data exactly as the live catalog does, without
// opening a writer, running recovery, or starting scans and scheduled jobs.
func ReadSnapshot(ctx context.Context, paths config.Paths) (Snapshot, error) {
	cfg, err := config.ReadConfig(paths.Config)
	if err != nil {
		return Snapshot{}, err
	}
	roots, assignments, visibility, err := workspace.ReadSnapshot(cfg, paths)
	if err != nil {
		return Snapshot{}, err
	}
	catalog, err := storage.ReadCatalog(ctx, paths.DB)
	if err != nil {
		return Snapshot{}, err
	}
	s := Snapshot{Workspaces: roots, Visibility: visibility, Operations: catalog.Operations}
	s.populate(cfg, catalog, assignments, nil, time.Time{}, &rowCache{})
	return s, nil
}

func (s *Snapshot) populate(cfg config.Config, catalog storage.Catalog, assignments map[domain.Key]domain.Assignment, checking map[domain.Key]bool, started time.Time, cache *rowCache) {
	workspaces, visibility, offlineRoots := s.Workspaces, s.Visibility, s.OfflineRoots
	configured := make(map[string]string)
	for _, inst := range cfg.Sources() {
		configured[inst.Name] = inst.Provider
	}
	now := time.Now()
	stale := map[string]bool{}
	staleStars := map[string]bool{}
	offline := map[string]bool{}
	period := cfg.Sync.Discovery
	for _, inst := range catalog.Instances {
		if inst.Provider = configured[inst.Name]; inst.Provider != "" {
			inst.Stale = inst.LastSuccess.IsZero() || now.Sub(inst.LastSuccess) >= period.Interval || (inst.Status != "ONLINE" && inst.Status != "SYNCING" && inst.Status != "CACHED")
			stale[inst.Name] = inst.Stale
			staleStars[inst.Name] = inst.LastStarred.IsZero() || now.Sub(inst.LastStarred) >= cfg.Sync.Starred.Interval
			offline[inst.Name] = inst.Status == "OFFLINE"
			if period.Enabled {
				anchor := inst.LastSuccess
				if inst.Status == "OFFLINE" || inst.Status == "NO TOKEN" {
					anchor = inst.LastAttempt
				}
				if anchor.IsZero() {
					anchor = started
				}
				if !anchor.IsZero() {
					inst.NextDiscovery = anchor.Add(period.Interval)
				}
			}
			s.Instances = append(s.Instances, inst)
		}
	}
	if cache.version != 0 && cache.metadata == catalog.Metadata {
		s.Groups = cache.groups
	} else {
		for _, group := range catalog.Groups {
			if configured[group.Instance] != "" {
				s.Groups = append(s.Groups, group)
			}
		}
	}
	if cache.version != 0 && cache.metadata == catalog.Metadata && cache.repositories == catalog.Repositories && cache.jobs == catalog.Jobs &&
		slices.Equal(cache.roots, workspaces) && maps.Equal(cache.offlineRoots, offlineRoots) && cache.visibility == visibility.Revision && cache.pending == len(checking) && maps.Equal(cache.assignments, assignments) && maps.Equal(cache.staleStars, staleStars) && maps.Equal(cache.stale, stale) && maps.Equal(cache.offline, offline) {
		s.Rows, s.RowsVersion, s.ProjectOps = cache.rows, cache.version, cache.operations
		s.Visibility = cache.links.Resolve(visibility)
		return
	}
	s.RowsVersion = cache.version + 1
	origins := cache.origins
	if cache.version == 0 || cache.metadata != catalog.Metadata {
		origins = nil
	}
	*cache = rowCache{roots: workspaces, offlineRoots: offlineRoots, groups: s.Groups, metadata: catalog.Metadata, repositories: catalog.Repositories, jobs: catalog.Jobs, visibility: visibility.Revision, assignments: maps.Clone(assignments), pending: len(checking), stale: stale, staleStars: staleStars, offline: offline, version: s.RowsVersion}
	repos := make(map[domain.Key]domain.Repository, len(catalog.Repos))
	for _, r := range catalog.Repos {
		repos[r.Key] = r
	}
	operations := make(map[domain.Key]domain.Operation, len(catalog.ProjectOps))
	for _, op := range catalog.ProjectOps {
		operations[op.Key] = op
	}
	s.ProjectOps, cache.operations = operations, operations
	s.Rows = make([]domain.Row, 0, len(catalog.Projects)+len(assignments))
	pendingHidden := maps.Clone(visibility.HiddenProjects)
	// Join checkouts by origin, never by folder name. If two configured
	// sources claim the same URL, leave their local copies unlinked.
	copies := make(workspace.Checkouts)
	for key, item := range assignments {
		if key.ProjectID >= 0 || item.Origin == "" {
			continue
		}
		if origins == nil {
			origins = map[string]domain.Key{}
			for _, p := range catalog.Projects {
				if configured[p.Instance] == "" {
					continue
				}
				for _, url := range []string{p.SSH, p.HTTP} {
					id := git.OriginKey(url)
					if id == "" {
						continue
					}
					if old, ok := origins[id]; ok && old != p.Key {
						origins[id] = domain.Key{}
					} else {
						origins[id] = p.Key
					}
				}
			}
		}
		if remote := origins[git.OriginKey(item.Origin)]; remote.Instance != "" {
			copies[remote] = append(copies[remote], key)
		}
	}
	cache.origins = origins
	add := func(p domain.Project, key domain.Key, multiple bool) {
		source := p.Instance
		remote := domain.Key{}
		if p.Key != key {
			remote = p.Key
			p.Key = key
		}

		delete(pendingHidden, p.Key)
		if p.Provider == "" && (key.ProjectID > 0 || remote.Instance != "") {
			p.Provider = configured[source]
		}
		row := domain.Row{Project: p, RemoteKey: remote, Multiple: multiple, Stale: stale[source], SourceOffline: offline[source], Checking: checking[p.Key]}
		if p.Starred {
			row.Stale = staleStars[source]
		}
		if op, ok := operations[p.Key]; ok {
			row.Operation = &op
		}
		if assignment, ok := assignments[p.Key]; ok {
			row.Assignment, row.LocalPath = &assignment, workspace.CheckoutPath(assignment)
			row.Repo = repos[p.Key]
			row.WorkspaceOffline = offlineRoots[assignment.WorkspacePath]
			if key.ProjectID < 0 && row.Repo.Key.ProjectID == 0 {
				row.Checking = true
			}
			if key.ProjectID < 0 && remote.Instance == "" {
				row.Stale = false
				row.SourceOffline = false
			}
			delete(assignments, p.Key)
		}
		s.Rows = append(s.Rows, row)
	}
	for _, p := range catalog.Projects {
		if configured[p.Instance] != "" || assignments[p.Key].Workspace != "" || pendingHidden[p.Key] {
			keys := copies[p.Key]
			// Retain metadata for local checkouts when an external star is
			// removed. Without a local copy it no longer belongs in any list.
			if p.StarOnly && !p.Starred && len(keys) == 0 && assignments[p.Key].Workspace == "" && !pendingHidden[p.Key] {
				continue
			}
			if len(keys) == 0 {
				add(p, p.Key, false)
				continue
			}
			// A hidden server ID is a preference, not another checkout.
			delete(pendingHidden, p.Key)
			if _, has := assignments[p.Key]; has {
				// The server ID identifies its own assigned checkout in this case.
				delete(copies, p.Key)
				keys = append(keys, p.Key)
			}
			slices.SortFunc(keys, func(x, y domain.Key) int {
				return strings.Compare(workspace.CheckoutPath(assignments[x]), workspace.CheckoutPath(assignments[y]))
			})
			for _, k := range keys {
				add(p, k, len(keys) > 1)
			}
		}
	}
	for _, assignment := range assignments {
		p := assignedProject(assignment)
		if p.ProjectID < 0 {
			p.Name = filepath.Base(p.NamespacePath)
			p.Path = p.Name
			p.Available = true
		}
		add(p, p.Key, false)
	}
	// Keep hidden entries reversible even if their repository metadata is currently absent.
	for key := range pendingHidden {
		if key.ProjectID > 0 {
			add(domain.Project{Key: key, Name: key.String()}, key, false)
		}
	}
	cache.rows, cache.links = s.Rows, copies
	s.Visibility = copies.Resolve(visibility)
}

func (a *App) AllLocal(snapshot Snapshot) []domain.Key {
	var keys []domain.Key
	for _, r := range snapshot.Rows {
		if r.Repo.Present {
			keys = append(keys, r.Project.Key)
		}
	}
	return keys
}

func (a *App) External(name string, key domain.Key) (*exec.Cmd, func(), error) {
	finish := func() {}
	release, err := a.scheduler.Hold(key)
	if err != nil {
		return nil, finish, err
	}
	finish = release
	var path, address string
	if name == "browser" {
		p, err := a.project(a.ctx, key)
		if err != nil {
			finish()
			return nil, func() {}, err
		}
		if !git.HTTPURL(p.Web) {
			finish()
			return nil, func() {}, errors.New("project has no valid repository web URL")
		}
		address = p.Web
	} else if name == "clipboard" {
		assignment, ok := a.workspace.Get(key)
		if !ok {
			finish()
			return nil, func() {}, errors.New("assign a workspace to this project")
		}
		path = a.workspace.Path(assignment)
	} else {
		path, _, err = a.local(a.ctx, key)
		if err != nil {
			finish()
			return nil, func() {}, err
		}
	}
	cmd, err := a.externalCommand(name, path, address)
	if err != nil {
		finish()
		return nil, func() {}, err
	}
	if name == "lazygit" {
		finish = func() { release(); a.refresh(key) }
	}
	return cmd, finish, nil
}

// ToolAvailable resolves the launcher without executing it or opening a checkout.
func (a *App) ToolAvailable(name string) bool {
	_, err := a.externalCommand(name, "", "")
	return err == nil
}

func (a *App) externalCommand(name, path, address string) (*exec.Cmd, error) {
	a.toolsMu.RLock()
	external := a.tools
	a.toolsMu.RUnlock()
	return external.Command(a.ctx, name, path, address)
}

const GitMateURL = "https://github.com/dvragulin/gitmate"

// OpenGitMate opens the application repository without locking a catalog project.
func (a *App) OpenGitMate() error {
	cmd, err := a.externalCommand("browser", "", GitMateURL)
	if err != nil {
		return err
	}
	return a.runTool("browser", cmd)
}

func (a *App) RunExternal(name string, key domain.Key) error {
	cmd, done, err := a.External(name, key)
	if err != nil {
		return err
	}
	defer done()
	return a.runTool(name, cmd)
}

func (a *App) runTool(name string, cmd *exec.Cmd) error {
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %v %s", name, err, a.redact(strings.TrimSpace(string(out))))
	}
	return nil
}

func (a *App) Logs() ([]string, error) {
	f, err := os.Open(a.paths.Log)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil && info.Size() > 256*1024 {
		if _, err := f.Seek(-256*1024, io.SeekEnd); err != nil {
			return nil, err
		}
	}
	reader := bufio.NewScanner(f)
	reader.Buffer(make([]byte, 4096), 256*1024)
	var lines []string
	for reader.Scan() {
		var event struct {
			Time                                              time.Time `json:"time"`
			Level, Msg, Kind, Project, Status, Error, Message string
		}
		if err := json.Unmarshal(reader.Bytes(), &event); err != nil {
			continue
		}
		line := fmt.Sprintf("%s %-5s %s", event.Time.Local().Format("15:04:05"), event.Level, event.Msg)
		for _, text := range []string{event.Kind, event.Project, event.Status, event.Error, event.Message} {
			if text != "" {
				line += "  " + text
			}
		}
		lines = append(lines, a.redact(line))
	}
	if len(lines) > 200 {
		lines = lines[len(lines)-200:]
	}
	slices.Reverse(lines)
	return lines, reader.Err()
}
