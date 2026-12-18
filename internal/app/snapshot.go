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

type Snapshot struct {
	LocalScan  ScanProgress
	Rows       []domain.Row
	Groups     []domain.Group
	Instances  []domain.InstanceState
	Operations []domain.Operation
	Categories []string
	Visibility workspace.Visibility
	Metrics    map[scheduler.Pool]scheduler.Metrics
	Recovery   []string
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
	categories, assignments, visibility := a.workspace.Snapshot()
	catalog, err := a.store.Catalog(a.ctx)
	if err != nil {
		return Snapshot{}, err
	}
	s := Snapshot{Categories: categories, Visibility: visibility, Operations: catalog.Operations, Metrics: a.scheduler.Metrics()}
	a.scanMu.Lock()
	s.LocalScan = a.localScan
	a.scanMu.Unlock()
	for _, item := range a.recovery {
		s.Recovery = append(s.Recovery, item.Message)
	}
	configured := make(map[string]string)
	for _, inst := range a.cfg.Sources() {
		configured[inst.Name] = inst.Provider
	}
	instances := make(map[string]domain.InstanceState)
	for _, inst := range catalog.Instances {
		if inst.Provider = configured[inst.Name]; inst.Provider != "" {
			s.Instances = append(s.Instances, inst)
			instances[inst.Name] = inst
		}
	}
	for _, group := range catalog.Groups {
		if configured[group.Instance] != "" {
			s.Groups = append(s.Groups, group)
		}
	}
	repos := make(map[domain.Key]domain.Repository, len(catalog.Repos))
	for _, r := range catalog.Repos {
		repos[r.Key] = r
	}
	operations := make(map[domain.Key]domain.Operation, len(catalog.ProjectOps))
	for _, op := range catalog.ProjectOps {
		operations[op.Key] = op
	}
	now := time.Now()
	s.Rows = make([]domain.Row, 0, len(catalog.Projects)+len(assignments))
	pendingHidden := maps.Clone(visibility.HiddenProjects)
	add := func(p domain.Project) {
		delete(pendingHidden, p.Key)
		if p.Provider == "" {
			p.Provider = configured[p.Instance]
		}
		state := instances[p.Instance]
		stale := state.LastSuccess.IsZero() || now.Sub(state.LastSuccess) >= a.cfg.Sync.Discovery.Interval ||
			(state.Status != "ONLINE" && state.Status != "SYNCING" && state.Status != "CACHED")
		row := domain.Row{Project: p, Stale: stale}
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

func (a *App) externalCommand(name, path, address string) (*exec.Cmd, error) {
	a.toolsMu.RLock()
	external := a.tools
	a.toolsMu.RUnlock()
	return external.Command(a.ctx, name, path, address)
}

const GitmateURL = "https://github.com/dvragulin/gitmate"

// OpenGitmate opens the application repository without locking a catalog project.
func (a *App) OpenGitmate() error {
	cmd, err := a.externalCommand("browser", "", GitmateURL)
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
