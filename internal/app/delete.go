package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gitmate/internal/domain"
	"gitmate/internal/scheduler"
	"gitmate/internal/workspace"
)

type CheckoutDeletion struct {
	workspace.DeleteTarget
	Status      domain.GitStatus
	fingerprint [32]byte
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
	if err := a.git.VerifyMovable(ctx, target.Path, expected); err != nil {
		return CheckoutDeletion{}, err
	}
	status, fingerprint, err := a.git.ReviewStatus(ctx, target.Path)
	return CheckoutDeletion{target, status, fingerprint}, err
}

func (a *App) PlanDelete(ctx context.Context, keys []domain.Key) ([]CheckoutDeletion, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(a.ctx, cancel)
	defer stop()
	var plans []CheckoutDeletion
	for _, key := range uniqueKeys(keys) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		plan, err := a.inspectDeletion(ctx, key)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		plans = append(plans, plan)
	}
	return plans, nil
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
			err := a.workspace.DeleteCheckout(ctx, plan.DeleteTarget, id, func() error {
				current, err := a.inspectDeletion(ctx, key)
				if err != nil {
					return err
				}
				if current != plan {
					return fmt.Errorf("checkout changed, review deletion again: %s", plan.Path)
				}
				return nil
			})
			if err != nil {
				a.refresh(key)
				return err
			}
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
