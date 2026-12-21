package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gitmate/internal/config"
	"gitmate/internal/discovery"
	"gitmate/internal/domain"
	"gitmate/internal/git"
	"gitmate/internal/logging"
	"gitmate/internal/scheduler"
	"gitmate/internal/storage"
	"gitmate/internal/tools"
	"gitmate/internal/workspace"
)

type App struct {
	ctx        context.Context
	cancel     context.CancelFunc
	background sync.WaitGroup
	cfg        config.Config
	paths      config.Paths
	store      *storage.Store
	workspace  *workspace.Workspace
	scheduler  *scheduler.Scheduler
	git        git.Manager
	toolsMu    sync.RWMutex
	tools      tools.Tools
	log        *slog.Logger
	logClose   func() error
	unlock     func()
	redact     func(string) string
	recovery   []workspace.Recovery

	assignmentChanges chan struct{}
	snapshotMu        sync.Mutex
	cachedRows        rowCache
	offlineRoots      map[string]bool
	autoScan          atomic.Bool
	scanMu            sync.Mutex
	unchecked         map[domain.Key]bool
	started           time.Time
	localScan         ScanProgress
}

func Open(ctx context.Context, paths config.Paths) (*App, error) {
	unlock, err := paths.Lock()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	a := &App{ctx: ctx, cancel: cancel, paths: paths, unlock: unlock, assignmentChanges: make(chan struct{}, 1)}
	ok := false
	defer func() {
		if !ok {
			_ = a.Close()
		}
	}()
	cfg, err := config.Load(paths.Config)
	if err != nil {
		return nil, err
	}
	a.cfg = cfg
	a.autoScan.Store(cfg.UI.AutoScan)
	sources := cfg.Sources()
	a.redact = logging.Redactor(sources)
	a.log, a.logClose, err = logging.Open(paths.Log, cfg.Logging)
	if err != nil {
		return nil, err
	}
	a.workspace, err = workspace.Open(cfg, paths)
	if err != nil {
		return nil, err
	}
	// Create the database with private permissions before SQLite creates WAL files.
	if err := config.PrivateFile(paths.DB); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(paths.DB, os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	a.store, err = storage.Open(ctx, paths.DB)
	if err != nil {
		return nil, err
	}
	if err := a.store.Register(ctx, sources); err != nil {
		return nil, err
	}
	if err := a.store.InterruptOps(ctx); err != nil {
		return nil, err
	}
	a.recovery = a.workspace.Recover()
	_, assignments, _ := a.workspace.Snapshot()
	if err := a.store.ReconcileRepos(ctx, assignments); err != nil {
		return nil, err
	}
	for _, result := range a.recovery {
		a.log.Info("recovery", "operation", result.OperationID, "message", a.redact(result.Message))
		if result.OperationID > 0 && result.Completed {
			if err := a.store.FinishOp(ctx, result.OperationID, domain.Success, ""); err != nil {
				return nil, err
			}
		}
	}
	var envs []string
	for _, inst := range sources {
		envs = append(envs, inst.TokenEnv)
	}
	a.git = git.Manager{TokenEnvs: envs, Redact: a.redact}
	a.tools = tools.Tools{Config: cfg.Tools, TokenEnvs: envs}
	a.scheduler = scheduler.New(ctx, map[scheduler.Pool]int{
		scheduler.API: cfg.Workers.API, scheduler.Clone: cfg.Workers.Clone, scheduler.Fetch: cfg.Workers.Fetch,
		scheduler.Status: min(4, cfg.Workers.Fetch), scheduler.Workspace: 1,
	}, a.store, a.log, a.redact)
	ok = true
	return a, nil
}

func (a *App) Close() error {
	a.cancel()
	if a.scheduler != nil {
		a.scheduler.Close()
	}
	a.background.Wait()
	var err error
	if a.store != nil {
		err = a.store.Close()
	}
	if a.logClose != nil {
		err = errors.Join(err, a.logClose())
	}
	a.unlock()
	return err
}

func (a *App) Start() {
	a.scanMu.Lock()
	a.started = time.Now()
	a.scanMu.Unlock()
	a.checkRoots()
	a.startLocalScan(true)
	if a.autoScan.Load() {
		_ = a.ScanWorkspace("")
	}
	if a.cfg.Sync.Discovery.Enabled {
		for _, source := range a.cfg.Sources() {
			a.background.Add(1)
			go a.scheduleDiscovery(source)
		}
	}
	if c := a.cfg.Sync.Starred; c.Enabled {
		syncStars := func() {
			if err := a.refreshStars(false); err != nil && a.ctx.Err() == nil {
				a.log.Warn("cannot schedule starred sync", "error", a.redact(err.Error()))
			}
		}
		if c.OnStartup {
			syncStars()
		}
		a.repeat(c.Interval, syncStars)
	}
	if c := a.cfg.Sync.Status; c.Enabled {
		a.repeat(c.Interval, func() { a.checkRoots(); a.refreshAll() })
	} else if c := a.cfg.Sync.Fetch; c.Enabled {
		a.repeat(c.Interval, func() { a.checkRoots(); a.refreshAll() })
	}
	if c := a.cfg.Sync.Fetch; c.Enabled {
		start := time.Now()
		if !c.OnStartup {
			start = start.Add(c.Interval)
		}
		a.repeat(min(c.Interval, time.Second), func() {
			if !time.Now().Before(start) {
				a.fetchDue()
			}
		})
	}
}

func (a *App) repeat(interval time.Duration, run func()) {
	a.background.Add(1)
	go func() {
		defer a.background.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-a.ctx.Done():
				return
			case <-ticker.C:
				run()
			}
		}
	}()
}

// A manual refresh can move the deadline forward while the timer sleeps.
// Recheck the stored timestamp on wake, without polling the entire catalog.
func (a *App) scheduleDiscovery(source config.Source) {
	defer a.background.Done()
	period := a.cfg.Sync.Discovery
	for startup := true; a.ctx.Err() == nil; startup = false {
		anchor, err := a.store.DiscoveryAnchor(a.ctx, source.Name)
		delay := period.Interval
		if err == nil {
			if !anchor.IsZero() {
				delay = time.Until(anchor.Add(period.Interval))
			}
			if (startup && period.OnStartup) || (!startup && anchor.IsZero()) || delay <= 0 {
				err = a.discover([]config.Source{source}, false)
				// Never spin on a failed submission or a refresh still in flight.
				delay = period.Interval
			}
		}
		if err != nil && a.ctx.Err() == nil {
			a.log.Warn("cannot schedule discovery", "instance", source.Name, "error", a.redact(err.Error()))
		}
		timer := time.NewTimer(delay)
		select {
		case <-a.ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (a *App) Discover(manual bool) error {
	err := a.discover(a.cfg.Sources(), manual)
	if manual {
		return errors.Join(err, a.refreshStars(true))
	}
	return err
}

// Separate tasks keep a missing Starring permission from taking the source
// offline or invalidating the last complete set of stars.
func (a *App) refreshStars(manual bool) error {
	var failures []error
	for _, source := range a.cfg.Sources() {
		err := a.scheduler.Submit(scheduler.Task{
			Pool: scheduler.API, Name: "starred", Dedup: "starred:" + source.Name,
			Project: domain.Key{Instance: source.Name}, Manual: manual, Record: true,
			Progress: "Waiting for an API worker",
			Run: func(ctx context.Context, id int64) error {
				var last time.Time
				projects, err := discovery.Starred(ctx, source, func(resource string, page, loaded int) {
					if page == 1 || time.Since(last) >= time.Second {
						_ = a.store.SetOpProgress(ctx, id, fmt.Sprintf("Page %d · %s · %d loaded", page, resource, loaded))
						last = time.Now()
					}
				})
				if err != nil {
					return err
				}
				for i := range projects {
					projects[i].Provider = source.Provider
				}
				return a.store.ApplyStarred(ctx, source.Name, projects)
			},
		})
		if err != nil && !errors.Is(err, scheduler.ErrDuplicate) {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (a *App) discover(sources []config.Source, manual bool) error {
	var failures []error
	for _, inst := range sources {
		load := discovery.Catalog
		if inst.Provider == config.GitHubProvider {
			load = discovery.GitHubCatalog
		}
		key := domain.Key{Instance: inst.Name}
		err := a.scheduler.Submit(scheduler.Task{
			Pool: scheduler.API, Name: "discovery", Dedup: "discovery:" + inst.Name, Project: key, Manual: manual, Record: true,
			Progress: "Waiting for an API worker",
			Run: func(ctx context.Context, id int64) error {
				if err := a.store.DiscoveryState(ctx, inst.Name, "SYNCING", ""); err != nil {
					return err
				}
				var lastProgress time.Time
				updateProgress := func(message string) {
					if err := a.store.SetOpProgress(ctx, id, message); err != nil && ctx.Err() == nil {
						a.log.Debug("failed to save discovery progress", "instance", inst.Name, "error", a.redact(err.Error()))
					}
					lastProgress = time.Now()
				}
				projects, groups, err := load(ctx, inst.Instance, func(resource string, page, loaded int) {
					if page == 1 || time.Since(lastProgress) >= time.Second {
						updateProgress(fmt.Sprintf("Page %d · %s · %d loaded", page, resource, loaded))
					}
				})
				if err == nil {
					for i := range projects {
						projects[i].Provider = inst.Provider
					}
					updateProgress(fmt.Sprintf("Saving %d projects and %d groups", len(projects), len(groups)))
					err = a.store.ApplyDiscovery(ctx, inst.Name, projects, groups)
				}
				if err != nil {
					status := "OFFLINE"
					switch {
					case ctx.Err() != nil:
						status = "CACHED"
					case strings.TrimSpace(os.Getenv(inst.TokenEnv)) == "":
						status = "NO TOKEN"
					}
					save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
					defer cancel()
					return errors.Join(err, a.store.DiscoveryState(save, inst.Name, status, a.redact(err.Error())))
				}
				a.refreshAll()
				return nil
			},
		})
		if err != nil && !errors.Is(err, scheduler.ErrDuplicate) {
			failures = append(failures, err)
		}
	}
	if manual && len(sources) == 0 {
		return fmt.Errorf("add a GitLab or GitHub source in %s", a.paths.Config)
	}
	return errors.Join(failures...)
}

func (a *App) Cancel(id int64) error { return a.scheduler.CancelID(id) }

func (a *App) expected(ctx context.Context, assignment domain.Assignment) ([]string, error) {
	if assignment.LocalOnly && assignment.ProjectID < 0 {
		return nil, nil
	}
	if assignment.Origin != "" {
		return []string{assignment.Origin}, nil
	}
	project, err := a.store.Project(ctx, assignment.Key)
	if err != nil {
		return nil, err
	}
	if project.SSH == "" && project.HTTP == "" {
		return nil, errors.New("the catalog is required to verify origin")
	}
	return []string{project.SSH, project.HTTP}, nil
}

func (a *App) local(ctx context.Context, key domain.Key) (string, domain.Assignment, error) {
	assignment, ok := a.workspace.Get(key)
	if !ok {
		return "", assignment, errors.New("assign a workspace to this project")
	}
	present, err := a.workspace.Present(assignment)
	if err != nil {
		return "", assignment, err
	}
	if !present {
		return "", assignment, fmt.Errorf("local checkout is missing: %s", a.workspace.Path(assignment))
	}
	path := a.workspace.Path(assignment)
	expected, err := a.expected(ctx, assignment)
	if err != nil {
		return "", assignment, err
	}
	return path, assignment, a.git.Verify(ctx, path, expected)
}

func (a *App) queueRepo(pool scheduler.Pool, kind string, k domain.Key, manual, record bool, run func(context.Context, int64) error) error {
	return a.scheduler.Submit(scheduler.Task{Pool: pool, Name: kind, Dedup: kind + ":" + k.String(), Project: k, Resources: []domain.Key{k},
		Manual: manual, Record: record, Progress: "Waiting for a worker", Run: run})
}

func (a *App) refreshAll() { a.startLocalScan(false) }

// A periodic tick or a completed discovery can arrive before the last
// checkout has been checked. Keep a single pass over a fixed set of paths.
// Individual status updates after a move or a Git operation are independent.
func (a *App) startLocalScan(startup bool) {
	a.scanMu.Lock()
	if a.localScan.Total != 0 {
		a.scanMu.Unlock()
		return
	}
	_, assignments, _ := a.workspace.Snapshot()
	if startup {
		a.unchecked = make(map[domain.Key]bool, len(assignments))
		for k := range assignments {
			a.unchecked[k] = true
		}
	}
	a.localScan = ScanProgress{Startup: startup && len(assignments) > 0, Total: len(assignments)}
	a.scanMu.Unlock()

	for key := range assignments {
		err := a.queueRepo(scheduler.Status, "scan", key, false, false, func(ctx context.Context, _ int64) error {
			defer a.finishScanPath(key)
			return a.refreshNow(ctx, key)
		})
		if err != nil {
			// A rejected job will never call its completion handler.
			a.finishScanPath(key)
		}
	}
}

func (a *App) finishScanPath(key domain.Key) {
	a.scanMu.Lock()
	defer a.scanMu.Unlock()
	delete(a.unchecked, key)
	a.localScan.Completed++
	if a.localScan.Completed == a.localScan.Total {
		a.localScan = ScanProgress{}
	}
}

func (a *App) refresh(key domain.Key) {
	_ = a.queueRepo(scheduler.Status, "status", key, false, false, func(ctx context.Context, _ int64) error {
		return a.refreshNow(ctx, key)
	})
}

func (a *App) refreshNow(ctx context.Context, key domain.Key) error {
	repo, err := a.store.Repo(ctx, key)
	if err != nil {
		return err
	}
	assignment, ok := a.workspace.Get(key)
	if !ok {
		return nil
	}
	repo.Present, repo.StatusError, repo.Git = false, "", domain.GitStatus{}
	if repo.FetchStatus == "FETCHING" {
		repo.FetchStatus = "INTERRUPTED"
	}
	present, err := a.workspace.Present(assignment)
	if err == nil && present {
		_, _, err = a.local(ctx, key)
		if err == nil {
			repo.Present = true
			repo.Git, err = a.git.Status(ctx, a.workspace.Path(assignment))
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		repo.StatusError = a.redact(err.Error())
	}
	return a.store.SaveRepo(ctx, repo)
}

func (a *App) instance(name string) (config.Instance, bool) {
	for _, inst := range a.cfg.Sources() {
		if inst.Name == name {
			return inst.Instance, true
		}
	}
	return config.Instance{}, false
}

func uniqueKeys(keys []domain.Key) []domain.Key {
	seen := make(map[domain.Key]bool, len(keys))
	var result []domain.Key
	for _, key := range keys {
		if !seen[key] {
			seen[key] = true
			result = append(result, key)
		}
	}
	return result
}

func (a *App) submitKeys(keys []domain.Key, submit func(domain.Key) error) error {
	var failures []error
	for _, key := range uniqueKeys(keys) {
		if err := submit(key); err != nil && !errors.Is(err, scheduler.ErrDuplicate) {
			failures = append(failures, fmt.Errorf("%s: %w", key, err))
		}
	}
	return errors.Join(failures...)
}

func (a *App) Clone(keys []domain.Key) error {
	return a.submitKeys(keys, func(key domain.Key) error {
		if key.ProjectID < 0 {
			return errors.New("use the server project to clone a new checkout")
		}
		if _, ok := a.workspace.Get(key); !ok {
			return errors.New("assign a workspace to this project")
		}
		return a.queueRepo(scheduler.Clone, "clone", key, true, true, func(ctx context.Context, id int64) (err error) {
			p, err := a.store.Project(ctx, key)
			if err != nil {
				return err
			}
			assignment, _ := a.workspace.Get(key)
			instance, ok := a.instance(key.Instance)
			remote := p.HTTP
			protocol := instance.CloneProtocol
			if protocol == "ssh" {
				remote = p.SSH
			}
			if remote == "" && assignment.Managed {
				remote = assignment.Origin
			}
			if !ok && remote == "" {
				return errors.New("the project's source is not configured")
			}
			if err := git.ValidateURL(remote, protocol); err != nil {
				return err
			}
			clone, err := a.workspace.PrepareClone(key, id, remote)
			if err != nil {
				return err
			}
			defer func() { err = errors.Join(err, a.workspace.AbandonClone(clone)) }()
			if err := a.progressManager(ctx, id).Clone(ctx, remote, clone.Source()); err != nil {
				return err
			}
			if err := a.git.Verify(ctx, clone.Source(), []string{remote}); err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := a.workspace.PublishClone(clone); err != nil {
				return err
			}
			a.checkRoots()
			save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			repo := domain.Repository{Key: key, Present: true, NextFetch: time.Now().Add(a.cfg.Sync.Fetch.Interval)}
			if err := a.store.SaveRepo(save, repo); err != nil {
				return err
			}
			return a.refreshNow(save, key)
		})
	})
}

var errFetchPaused = errors.New("connection error: Fetch paused until Discovery succeeds")

// Check each source once per submission, even for large selections.
func (a *App) fetchGate() func(string) error {
	checked := make(map[string]error)
	return func(source string) error {
		if err, ok := checked[source]; ok {
			return err
		}
		paused, err := a.store.FetchPaused(a.ctx, source)
		if paused {
			err = errFetchPaused
		}
		checked[source] = err
		return err
	}
}

func (a *App) Fetch(keys []domain.Key, manual bool) error {
	check := a.fetchGate()
	return a.submitKeys(keys, func(key domain.Key) error {
		assignment, ok := a.workspace.Get(key)
		if !ok {
			if manual {
				return errors.New("assign a workspace to this project")
			}
			return nil
		}
		if assignment.LocalOnly || strings.HasPrefix(assignment.Origin, "digest/") {
			if manual {
				return errors.New("no supported Git origin")
			}
			return nil
		}
		source := a.source(key)
		if !manual && (!assignment.Managed || source == "") {
			return nil
		}
		if err := check(source); err != nil {
			if !manual && errors.Is(err, errFetchPaused) {
				return nil
			}
			return err
		}
		return a.queueRepo(scheduler.Fetch, "fetch", key, manual, true, func(ctx context.Context, id int64) error {
			path, _, err := a.local(ctx, key)
			if err != nil {
				_ = a.refreshNow(ctx, key)
				return err
			}
			err = a.fetchNow(ctx, key, path, id)
			if ctx.Err() == nil {
				err = errors.Join(err, a.refreshNow(ctx, key))
			}
			return err
		})
	})
}

func (a *App) fetchNow(ctx context.Context, key domain.Key, path string, id int64) error {
	// Discovery may have failed while this job was waiting for a worker.
	paused, err := a.store.FetchPaused(ctx, a.source(key))
	if err != nil {
		return err
	}
	if paused {
		return fmt.Errorf("%w: %w", errFetchPaused, context.Canceled)
	}
	repo, err := a.store.Repo(ctx, key)
	if err != nil {
		return err
	}
	repo.LastFetchAttempt, repo.FetchStatus = time.Now(), "FETCHING"
	if err := a.store.SaveRepo(ctx, repo); err != nil {
		return err
	}
	err = a.progressManager(ctx, id).Fetch(ctx, path)
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	updateFetch(&repo, err, time.Now(), a.cfg.Sync.Fetch.Interval, a.redact)
	saveErr := a.store.SaveRepo(save, repo)
	return errors.Join(err, saveErr)
}

func updateFetch(repo *domain.Repository, err error, now time.Time, interval time.Duration, redact func(string) string) {
	switch {
	case err == nil:
		repo.LastFetch, repo.NextFetch = now, now.Add(interval)
		repo.FetchStatus, repo.FetchError, repo.Failures = "SUCCESS", "", 0
	case errors.Is(err, context.Canceled):
		repo.FetchStatus = "CANCELLED"
		repo.NextFetch = now.Add(interval)
	default:
		repo.Failures++
		repo.FetchStatus, repo.FetchError = "FAILED", redact(err.Error())
		var command *git.CommandError
		if errors.As(err, &command) && command.Auth {
			repo.FetchStatus, repo.NextFetch = "AUTH REQUIRED", time.UnixMilli(-1)
		} else {
			delays := []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour}
			repo.NextFetch = now.Add(delays[min(repo.Failures, len(delays))-1])
		}
	}
}

func (a *App) fetchDue() {
	due, err := a.store.Due(a.ctx, time.Now())
	if err == nil {
		a.scanMu.Lock()
		due = slices.DeleteFunc(due, func(k domain.Key) bool { return a.unchecked[k] })
		a.scanMu.Unlock()
		err = a.Fetch(due, false)
	}
	if err != nil && a.ctx.Err() == nil {
		a.log.Error("fetch scheduling", "error", a.redact(err.Error()))
	}
}

func (a *App) Pull(keys []domain.Key) error {
	return a.submitKeys(keys, func(key domain.Key) error {
		return a.queueRepo(scheduler.Fetch, "pull", key, true, true, func(ctx context.Context, id int64) error {
			path, _, err := a.local(ctx, key)
			if err != nil {
				return err
			}
			err = a.progressManager(ctx, id).Pull(ctx, path)
			return errors.Join(err, a.refreshNow(ctx, key))
		})
	})
}

func (a *App) Workspaces() []config.Workspace { return a.workspace.Roots() }

func (a *App) WorkspaceRoot() string { return a.workspace.Root() }

func (a *App) UI() config.UI { return a.cfg.UI }

func (a *App) checkoutLinks() workspace.Checkouts {
	a.snapshotMu.Lock()
	defer a.snapshotMu.Unlock()
	return a.cachedRows.links
}

func (a *App) SetProjectsHidden(keys []domain.Key, hidden bool) (workspace.Visibility, error) {
	links := a.checkoutLinks()
	state, err := a.workspace.SetHidden(keys, hidden, links)
	return links.Resolve(state), err
}

func (a *App) SetHideArchived(hidden bool) (workspace.Visibility, error) {
	state, err := a.workspace.SetHideArchived(hidden)
	return a.checkoutLinks().Resolve(state), err
}

func (a *App) PlanAssign(keys []domain.Key, space, namespace string, keep bool) (workspace.Plan, error) {
	snapshot, err := a.Snapshot()
	if err != nil {
		return workspace.Plan{}, err
	}
	wanted := make(map[domain.Key]domain.Project, len(keys))
	for _, key := range keys {
		wanted[key] = domain.Project{Key: key}
	}
	for _, r := range snapshot.Rows {
		if _, ok := wanted[r.Key]; ok {
			wanted[r.Key] = r.Project
		}
	}
	projects := make([]domain.Project, 0, len(wanted))
	for _, key := range uniqueKeys(keys) {
		p := wanted[key]
		if p.NamespacePath == "" {
			return workspace.Plan{}, fmt.Errorf("project %s is no longer available", key)
		}
		projects = append(projects, p)
	}
	return a.workspace.Assign(projects, space, namespace, keep)
}

func (a *App) EditWorkspace(name, next, path string) error {
	expanded, err := config.ExpandRoot(path)
	if err != nil {
		return err
	}
	samePath := slices.ContainsFunc(a.workspace.Roots(), func(r config.Workspace) bool { return r.Name == name && r.Path == expanded })
	if err := a.workspace.EditWorkspace(name, next, path); err != nil {
		return err
	}
	if samePath {
		return nil
	}
	return a.rootsChanged(next)
}

func (a *App) DefaultWorkspace(name string) error { return a.workspace.DefaultWorkspace(name) }

func (a *App) CreateWorkspace(name, path string) error {
	if err := a.workspace.CreateWorkspace(name, path); err != nil {
		return err
	}
	return a.rootsChanged(name)
}

func (a *App) DeleteWorkspace(name string) error {
	if err := a.workspace.DeleteWorkspace(name); err != nil {
		return err
	}
	return a.rootsChanged("")
}

func (a *App) rootsChanged(name string) error {
	a.checkRoots()
	_, items, _ := a.workspace.Snapshot()
	if err := a.store.ReconcileRepos(a.ctx, items); err != nil {
		return err
	}
	if name != "" && a.autoScan.Load() {
		return a.ScanWorkspace(name)
	}
	return nil
}

// A single pending notification covers any number of changes.
func (a *App) notifyAssignmentChange() {
	select {
	case a.assignmentChanges <- struct{}{}:
	default:
	}
}

// WaitForAssignment wakes the catalog after the workspace writer has
// reconciled the actual paths, including partially completed moves.
func (a *App) WaitForAssignment() bool {
	select {
	case <-a.ctx.Done():
		return false
	case <-a.assignmentChanges:
		return true
	}
}

func (a *App) Commit(plan workspace.Plan, cloneAfter []domain.Key) error {
	var keys []domain.Key
	var names []string
	for _, c := range plan.Changes {
		keys = append(keys, c.After.Key)
		names = append(names, c.After.Key.String())
	}
	project := domain.Key{}
	if len(keys) == 1 {
		project = keys[0]
	}
	slices.Sort(names)
	return a.scheduler.Submit(scheduler.Task{Pool: scheduler.Workspace, Name: plan.Kind,
		Dedup:   plan.Kind + ":" + plan.Workspace + ":" + strings.Join(names, ","),
		Project: project, Resources: keys, Manual: true, Record: true, Progress: "Checking and saving paths",
		Run: func(ctx context.Context, id int64) error {
			plan.OperationID = id
			err := a.workspace.Commit(ctx, plan, func(path string, assignment domain.Assignment, moving bool) error {
				expected, err := a.expected(ctx, assignment)
				if err != nil {
					return err
				}
				if moving {
					return a.git.VerifyMovable(ctx, path, expected)
				}
				return a.git.Verify(ctx, path, expected)
			})
			a.checkRoots()
			a.notifyAssignmentChange()
			for _, key := range keys {
				a.refresh(key)
			}
			if err == nil && len(cloneAfter) > 0 {
				return a.Clone(cloneAfter)
			}
			return err
		}})
}

func (a *App) Preview(parent context.Context, key domain.Key, tab string) (string, error) {
	release, err := a.scheduler.Hold(key)
	if err != nil {
		return "", err
	}
	defer release()
	ctx, cancel := context.WithTimeout(parent, 4*time.Second)
	stop := context.AfterFunc(a.ctx, cancel)
	defer stop()
	defer cancel()
	path, _, err := a.local(ctx, key)
	if err != nil {
		return "", err
	}
	return a.git.Preview(ctx, path, tab)
}

func (a *App) progressManager(ctx context.Context, id int64) git.Manager {
	manager := a.git
	manager.Progress = func(progress string) {
		if err := a.store.SetOpProgress(ctx, id, progress); err != nil && ctx.Err() == nil {
			a.log.Debug("failed to save git progress", "error", a.redact(err.Error()))
		}
	}
	return manager
}

func (a *App) Launchers() config.Launchers {
	a.toolsMu.RLock()
	defer a.toolsMu.RUnlock()
	return a.tools.Config.Launchers()
}

func (a *App) SaveUI(expected, next config.UI, before, after config.Launchers) error {
	if err := a.workspace.SaveUI(expected, next, before, after); err != nil {
		return err
	}
	a.toolsMu.Lock()
	defer a.toolsMu.Unlock()
	a.tools.Config.Terminal, a.tools.Config.Editor = after.Terminal, after.Editor
	if !a.autoScan.Swap(next.AutoScan) && next.AutoScan {
		_ = a.ScanWorkspace("")
	}
	return nil
}
