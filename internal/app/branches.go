package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"gitmate/internal/domain"
	"gitmate/internal/git"
	"gitmate/internal/scheduler"
)

type BranchReview struct {
	Key                    domain.Key
	Path, Default, Problem string
	Refs                   git.Branches
}

type BranchJob struct {
	Key           domain.Key
	Path, Default string
	Action        git.BranchAction
}

// Inspect in a bounded pool, preserving selection order for Preview.
func (a *App) ReviewBranches(ctx context.Context, keys []domain.Key, kind string) []BranchReview {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(a.ctx, cancel)
	defer stop()
	reviews := make([]BranchReview, len(keys))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(len(keys), max(1, min(4, a.cfg.Workers.Fetch))) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				r := &reviews[i]
				r.Key = keys[i]
				if err := a.inspectBranches(ctx, r, kind); err != nil {
					r.Problem = a.redact(err.Error())
				}
			}
		}()
	}
	for i := range keys {
		select {
		case jobs <- i:
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return nil
		}
	}
	close(jobs)
	wg.Wait()
	return reviews
}

func (a *App) inspectBranches(ctx context.Context, r *BranchReview, kind string) error {
	path, _, err := a.local(ctx, r.Key)
	if err != nil {
		return err
	}
	p, err := a.store.Project(ctx, r.Key)
	if err != nil {
		return err
	}
	r.Path, r.Default = path, p.DefaultBranch
	r.Refs, err = a.git.Branches(ctx, path, r.Default, kind)
	return err
}

func (a *App) RunBranches(jobs []BranchJob) error {
	check := a.fetchGate()
	var failures []error
	for _, job := range jobs {
		key, action := job.Key, job.Action
		if action.Fetch || action.Kind == "sync" {
			if err := check(key.Instance); err != nil {
				failures = append(failures, fmt.Errorf("%s: %w", key, err))
				continue
			}
		}
		err := a.queueRepo(scheduler.Fetch, action.Kind, key, true, true, func(ctx context.Context, id int64) (err error) {
			defer func() {
				save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
				defer cancel()
				err = errors.Join(err, a.refreshNow(save, key))
			}()
			path, _, err := a.local(ctx, key)
			if err != nil {
				return err
			}
			p, err := a.store.Project(ctx, key)
			if err != nil {
				return err
			}
			if path != job.Path || p.DefaultBranch != job.Default {
				return errors.New("project changed, review again")
			}
			if action.Fetch || action.Kind == "sync" {
				if err := a.fetchNow(ctx, key, path, id); err != nil {
					return err
				}
			}
			manager := a.progressManager(ctx, id)
			manager.Progress("Checking branches")
			return manager.ApplyBranch(ctx, path, p.DefaultBranch, action)
		})
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", key, err))
		}
	}
	return errors.Join(failures...)
}

func (a *App) CopyPaths(keys []domain.Key) error {
	var paths []string
	for _, key := range uniqueKeys(keys) {
		assignment, ok := a.workspace.Get(key)
		if !ok {
			return errors.New("assignment changed")
		}
		paths = append(paths, a.workspace.Path(assignment))
	}
	if len(paths) == 0 {
		return errors.New("no local paths")
	}
	a.toolsMu.RLock()
	external := a.tools
	a.toolsMu.RUnlock()
	cmd, err := external.Command(a.ctx, "clipboard", strings.Join(paths, "\n"), "")
	if err != nil {
		return err
	}
	return cmd.Run()
}
