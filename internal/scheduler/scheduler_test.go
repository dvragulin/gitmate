package scheduler

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"gitmate/internal/domain"
)

type memoryRecorder struct {
	mu   sync.Mutex
	id   int64
	done chan domain.Operation
}

func (r *memoryRecorder) CreateOp(context.Context, string, domain.Key, string) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.id++
	return r.id, nil
}
func (r *memoryRecorder) StartOp(context.Context, int64) error { return nil }
func (r *memoryRecorder) FinishOp(_ context.Context, id int64, status domain.OpStatus, message string) error {
	r.done <- domain.Operation{ID: id, Status: status, Error: message}
	return nil
}

func TestPriorityDedupExclusionAndCancellation(t *testing.T) {
	r := &memoryRecorder{done: make(chan domain.Operation, 10)}
	s := New(context.Background(), map[Pool]int{Fetch: 1, Clone: 1}, r, slog.New(slog.NewTextHandler(io.Discard, nil)), func(s string) string { return s })
	defer s.Close()
	type work struct {
		name    string
		release chan struct{}
	}
	started := make(chan work, 8)
	locked := domain.Key{Instance: "first", ProjectID: 1}
	unlock, err := s.Hold(locked)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	task := func(name string, pool Pool, key domain.Key, manual bool) Task {
		return Task{Pool: pool, Name: name, Dedup: name, Project: key, Resources: []domain.Key{key}, Manual: manual, Record: true,
			Run: func(ctx context.Context, _ int64) error {
				release := make(chan struct{})
				started <- work{name: name, release: release}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-release:
					return nil
				}
			}}
	}
	submit := func(name string, pool Pool, key domain.Key, manual bool) {
		t.Helper()
		if err := s.Submit(task(name, pool, key, manual)); err != nil {
			t.Fatal(err)
		}
	}
	next := func(name string) work {
		t.Helper()
		select {
		case w := <-started:
			if w.name != name {
				t.Fatalf("started %q before %q", w.name, name)
			}
			return w
		case <-time.After(4 * time.Second):
			t.Fatalf("%q did not start", name)
			return work{}
		}
	}
	// The first job owns the single Fetch worker. The held project is
	// blocked across both pools while unrelated projects can proceed.
	other := domain.Key{Instance: "first", ProjectID: 2}
	submit("active", Fetch, other, false)
	active := next("active")
	submit("blocked", Clone, locked, true)
	submit("background", Fetch, other, false)
	submit("manual", Fetch, other, true)
	if err := s.Submit(task("manual", Fetch, other, true)); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("duplicate submit: %v", err)
	}
	close(active.release)
	manual := next("manual")
	if err := s.CancelID(4); err != nil {
		t.Fatal(err)
	}
	_ = manual
	background := next("background")
	close(background.release)
	unlock()
	close(next("blocked").release)
	status := map[int64]domain.OpStatus{}
	for len(status) < 4 {
		select {
		case op := <-r.done:
			status[op.ID] = op.Status
		case <-time.After(4 * time.Second):
			t.Fatalf("incomplete results: %+v", status)
		}
	}
	if status[4] != domain.Cancelled || status[1] != domain.Success || status[2] != domain.Success || status[3] != domain.Success {
		t.Fatalf("invalid lifecycle: %+v", status)
	}
}

func TestScanMetricsCountOnlyAcceptedJobs(t *testing.T) {
	s := New(context.Background(), map[Pool]int{Status: 1, API: 1}, nil, slog.Default(), func(s string) string { return s })
	defer s.Close()
	started := make(chan string, 3)
	release := make(chan struct{}, 3)
	submit := func(name string) error {
		return s.Submit(Task{Pool: Status, Dedup: name, Run: func(ctx context.Context, _ int64) error {
			started <- name
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-release:
				return nil
			}
		}})
	}
	for _, name := range []string{"a", "b", "c"} {
		if err := submit(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := submit("a"); !errors.Is(err, ErrDuplicate) {
		t.Fatal(err)
	}
	for i, name := range []string{"a", "b", "c"} {
		select {
		case got := <-started:
			if name != got {
				t.Fatal(got)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("worker did not start")
		}
		stats := s.Metrics()
		if got := stats[Status]; got.Active != 1 || got.Pending != 2-i || stats[API].Busy() {
			t.Fatalf("unexpected metrics: %+v", stats)
		}
		release <- struct{}{}
	}
	deadline := time.Now().Add(3 * time.Second)
	for s.Metrics()[Status].Busy() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := s.Metrics()[Status]; got.Busy() {
		t.Fatal(got)
	}
}
