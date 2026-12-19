package app

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"gitmate/internal/domain"
	"gitmate/internal/git"
	"gitmate/internal/scheduler"
	"gitmate/internal/workspace"
)

type ScanProgress struct {
	Startup          bool
	Completed, Total int
}

type rowCache struct {
	metadata, repositories, jobs, visibility uint64
	assignments                              map[domain.Key]domain.Assignment
	stale, offline                           map[string]bool
	pending                                  int
	groups                                   []domain.Group
	rows                                     []domain.Row
	version                                  uint64
}

type Snapshot struct {
	RowsVersion uint64
	LocalScan   ScanProgress
	Rows        []domain.Row
	Groups      []domain.Group
	Instances   []domain.InstanceState
	Operations  []domain.Operation
	Categories  []string
	Visibility  workspace.Visibility
	Metrics     map[scheduler.Pool]scheduler.Metrics
	Recovery    []string
}

// Without discovery data the stored prefix and relative path together
// describe the project that the assignment preview and planner must use.
func assignedProject(a domain.Assignment) domain.Project {
	path := a.RelativePath
	if a.NamespaceRoot != "" {
		path = a.NamespaceRoot + "/" + path
	}
	return domain.Project{Key: a.Key, Name: a.Key.String(), NamespacePath: path, Namespace: a.NamespaceRoot}
}

func (a *App) Snapshot() (Snapshot, error) {
	a.snapshotMu.Lock()
	defer a.snapshotMu.Unlock()
	categories, assignments, visibility := a.workspace.Snapshot()
	// Read pending keys first. A scan that completes during the SQLite read
	// may stay Checking for one more frame but cannot briefly show Missing.
	a.scanMu.Lock()
	scan, checking, started := a.localScan, maps.Clone(a.unchecked), a.started
	a.scanMu.Unlock()
	catalog, err := a.store.Catalog(a.ctx)
	if err != nil {
		return Snapshot{}, err
	}
	s := Snapshot{LocalScan: scan, Categories: categories, Visibility: visibility, Operations: catalog.Operations, Metrics: a.scheduler.Metrics()}
	for _, item := range a.recovery {
		s.Recovery = append(s.Recovery, item.Message)
	}
	configured := make(map[string]string)
	for _, inst := range a.cfg.Sources() {
		configured[inst.Name] = inst.Provider
	}
	now := time.Now()
	stale := map[string]bool{}
	offline := map[string]bool{}
	period := a.cfg.Sync.Discovery
	for _, inst := range catalog.Instances {
		if inst.Provider = configured[inst.Name]; inst.Provider != "" {
			inst.Stale = inst.LastSuccess.IsZero() || now.Sub(inst.LastSuccess) >= period.Interval || (inst.Status != "ONLINE" && inst.Status != "SYNCING" && inst.Status != "CACHED")
			stale[inst.Name] = inst.Stale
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
	cache := &a.cachedRows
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
		cache.visibility == visibility.Revision && cache.pending == len(checking) && maps.Equal(cache.assignments, assignments) && maps.Equal(cache.stale, stale) && maps.Equal(cache.offline, offline) {
		s.Rows, s.RowsVersion = cache.rows, cache.version
		return s, nil
	}
	s.RowsVersion = cache.version + 1
	*cache = rowCache{groups: s.Groups, metadata: catalog.Metadata, repositories: catalog.Repositories, jobs: catalog.Jobs, visibility: visibility.Revision, assignments: maps.Clone(assignments), pending: len(checking), stale: stale, offline: offline, version: s.RowsVersion}
	repos := make(map[domain.Key]domain.Repository, len(catalog.Repos))
	for _, r := range catalog.Repos {
		repos[r.Key] = r
	}
	operations := make(map[domain.Key]domain.Operation, len(catalog.ProjectOps))
	for _, op := range catalog.ProjectOps {
		operations[op.Key] = op
	}
	s.Rows = make([]domain.Row, 0, len(catalog.Projects)+len(assignments))
	pendingHidden := maps.Clone(visibility.HiddenProjects)
	add := func(p domain.Project) {
		delete(pendingHidden, p.Key)
		if p.Provider == "" {
			p.Provider = configured[p.Instance]
		}
		row := domain.Row{Project: p, Stale: stale[p.Instance], SourceOffline: offline[p.Instance], Checking: checking[p.Key]}
		if op, ok := operations[p.Key]; ok {
			row.Operation = &op
		}
		if assignment, ok := assignments[p.Key]; ok {
			row.Assignment, row.LocalPath = &assignment, a.workspace.Path(assignment)
			row.Repo = repos[p.Key]
			delete(assignments, p.Key)
		}
		s.Rows = append(s.Rows, row)
	}
	for _, p := range catalog.Projects {
		if configured[p.Instance] != "" || assignments[p.Key].Category != "" || pendingHidden[p.Key] {
			add(p)
		}
	}
	for _, assignment := range assignments {
		add(assignedProject(assignment))
	}
	// Keep hidden entries reversible even if their repository metadata is currently absent.
	for key := range pendingHidden {
		add(domain.Project{Key: key, Name: key.String()})
	}
	cache.rows = s.Rows
	return s, nil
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
		p, err := a.store.Project(a.ctx, key)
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
			return nil, func() {}, errors.New("assign a category to this project")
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
