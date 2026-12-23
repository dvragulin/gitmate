package app

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"gitmate/internal/domain"
	"gitmate/internal/git"
	"gitmate/internal/scheduler"
	"gitmate/internal/workspace"
)

type CheckoutDeletion struct {
	workspace.DeleteTarget
	Status      domain.GitStatus
	Submodules  []git.DeletionSubmodule
	fingerprint [32]byte
}

func (plan CheckoutDeletion) matches(current CheckoutDeletion) bool {
	return plan.DeleteTarget == current.DeleteTarget && plan.Status == current.Status &&
		plan.fingerprint == current.fingerprint && slices.Equal(plan.Submodules, current.Submodules)
}

func (a *App) inspectDeletion(ctx context.Context, k domain.Key) (CheckoutDeletion, error) {
	target, err := a.workspace.DeleteTarget(k)
	if err != nil {
		return CheckoutDeletion{}, err
	}
	if target.Missing() {
		return CheckoutDeletion{DeleteTarget: target}, nil
	}
	expected, err := a.expected(ctx, target.Assignment)
	if err != nil {
		return CheckoutDeletion{}, err
	}
	modules, err := a.git.VerifyDeletable(ctx, target.Path, expected)
	if err != nil {
		return CheckoutDeletion{}, err
	}
	status, fingerprint, err := a.git.ReviewStatus(ctx, target.Path)
	return CheckoutDeletion{DeleteTarget: target, Status: status, Submodules: modules, fingerprint: fingerprint}, err
}

func (a *App) PlanDelete(ctx context.Context, keys []domain.Key, progress func(int)) ([]CheckoutDeletion, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(a.ctx, cancel)
	defer stop()
	keys = uniqueKeys(keys)
	plans := make([]CheckoutDeletion, len(keys))
	// Verify independent folders concurrently but preserve the exact review
	// order. Only the read-only review runs in parallel, never deletion.
	var wg sync.WaitGroup
	var mu sync.Mutex
	var first error
	next, done := 0, 0
	for range min(4, len(keys)) {
		wg.Go(func() {
			for {
				mu.Lock()
				if next >= len(keys) || ctx.Err() != nil {
					mu.Unlock()
					return
				}
				i := next
				next++
				mu.Unlock()
				plan, err := a.inspectDeletion(ctx, keys[i])
				mu.Lock()
				if err != nil {
					if first == nil {
						label := keys[i].String()
						if item, ok := a.workspace.Get(keys[i]); ok {
							label = item.RelativePath
						}
						first = fmt.Errorf("%s: %w", label, err)
						cancel()
					}
					mu.Unlock()
					return
				}
				plans[i] = plan
				done++
				if progress != nil {
					progress(done)
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if first != nil {
		return nil, first
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return plans, nil
}

// A managed checkout may outlive catalog.db. Preserve its known server ID
// before removing the assignment, without inventing projects for scanned paths.
func (a *App) preserveRemote(ctx context.Context, item domain.Assignment) error {
	if item.ProjectID <= 0 {
		return nil
	}
	if current, ok := a.workspace.Get(item.Key); !ok || current != item {
		return errors.New("checkout changed since confirmation")
	}
	if _, ok := a.instance(item.Instance); !ok {
		return nil
	}
	p := assignedProject(item)
	p.Name = path.Base(p.NamespacePath)
	p.Path = p.Name
	switch {
	case git.ValidateURL(item.Origin, "ssh") == nil:
		p.SSH = item.Origin
	case git.ValidateURL(item.Origin, "https") == nil:
		p.HTTP = item.Origin
	}
	return a.store.PreserveProject(ctx, p)
}

// DeleteCheckouts accepts only the targets previously shown in the confirmation.
// Queue separately so a failure and its path are visible per project in Progress.
func (a *App) DeleteCheckouts(plans []CheckoutDeletion) error {
	var failures []error
	for _, plan := range plans {
		key := plan.Assignment.Key
		kind := "delete"
		if plan.Missing() {
			kind = "forget"
		}
		err := a.queueRepo(scheduler.Workspace, kind, key, true, true, func(ctx context.Context, id int64) error {
			if err := a.preserveRemote(ctx, plan.Assignment); err != nil {
				return err
			}
			markers := make(map[string]bool, len(plan.Submodules))
			for _, sub := range plan.Submodules {
				markers[filepath.Join(sub.Path, ".git")] = true
			}
			err := a.workspace.DeleteCheckout(ctx, plan.DeleteTarget, id, markers, func() error {
				current, err := a.inspectDeletion(ctx, key)
				if err != nil {
					return err
				}
				if !plan.matches(current) {
					return fmt.Errorf("checkout changed, review deletion again: %s", plan.Path)
				}
				return nil
			})
			if err != nil {
				a.refresh(key)
				return err
			}
			defer a.notifyAssignmentChange()
			save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			return a.store.DeleteRepo(save, key)
		})
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", key, err))
		}
	}
	return errors.Join(failures...)
}
