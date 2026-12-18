package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"gitmate/internal/domain"
)

type Pool string

const (
	API       Pool = "API"
	Clone     Pool = "Clone"
	Fetch     Pool = "Fetch"
	Status    Pool = "Status"
	Workspace Pool = "Workspace"
)

var ErrDuplicate = errors.New("operation is already queued")
var ErrBusy = errors.New("another operation is running for this repository")

type Recorder interface {
	CreateOp(context.Context, string, domain.Key, string) (int64, error)
	StartOp(context.Context, int64) error
	FinishOp(context.Context, int64, domain.OpStatus, string) error
}

type Task struct {
	Pool                  Pool
	Name, Dedup, Progress string
	Project               domain.Key
	Resources             []domain.Key
	Manual                bool
	Record                bool
	Run                   func(context.Context, int64) error
}

type job struct {
	task   Task
	id     int64
	ctx    context.Context
	cancel context.CancelFunc
}

type Metrics struct{ Active, Limit, Pending int }

func (m Metrics) Busy() bool { return m.Active+m.Pending > 0 }

type Scheduler struct {
	ctx    context.Context
	cancel context.CancelFunc
	log    *slog.Logger
	redact func(string) string
	store  Recorder

	mu     sync.Mutex
	cond   *sync.Cond
	jobs   map[string]*job
	queues map[Pool][]*job
	limits map[Pool]int
	active map[Pool]int
	busy   map[domain.Key]bool
	wg     sync.WaitGroup
}

func New(ctx context.Context, limits map[Pool]int, store Recorder, log *slog.Logger, redact func(string) string) *Scheduler {
	ctx, cancel := context.WithCancel(ctx)
	s := &Scheduler{ctx: ctx, cancel: cancel, log: log, store: store, redact: redact,
		jobs: make(map[string]*job), queues: make(map[Pool][]*job), limits: limits, active: make(map[Pool]int),
		busy: make(map[domain.Key]bool)}
	s.cond = sync.NewCond(&s.mu)
	for pool, limit := range limits {
		for range limit {
			s.wg.Add(1)
			go s.worker(pool)
		}
	}
	return s
}

func (s *Scheduler) Submit(task Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ctx.Err(); err != nil {
		return err
	}
	if s.limits[task.Pool] < 1 {
		return fmt.Errorf("worker pool %s is not configured", task.Pool)
	}
	if existing, ok := s.jobs[task.Dedup]; ok {
		if task.Manual {
			existing.task.Manual = true
			s.cond.Broadcast()
		}
		return ErrDuplicate
	}
	var id int64
	if task.Record {
		var err error
		id, err = s.store.CreateOp(s.ctx, task.Name, task.Project, task.Progress)
		if err != nil {
			return err
		}
	}
	ctx, cancel := context.WithCancel(s.ctx)
	j := &job{task: task, id: id, ctx: ctx, cancel: cancel}
	s.jobs[task.Dedup] = j
	s.queues[task.Pool] = append(s.queues[task.Pool], j)
	s.cond.Broadcast()
	return nil
}

func (s *Scheduler) Metrics() map[Pool]Metrics {
	s.mu.Lock()
	defer s.mu.Unlock()
	metrics := make(map[Pool]Metrics, len(s.limits))
	for pool, limit := range s.limits {
		metrics[pool] = Metrics{Active: s.active[pool], Limit: limit, Pending: len(s.queues[pool])}
	}
	return metrics
}

func (s *Scheduler) Hold(key domain.Key) (func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ctx.Err(); err != nil {
		return nil, err
	}
	if s.busy[key] {
		return nil, ErrBusy
	}
	s.busy[key] = true
	return sync.OnceFunc(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.busy, key)
		s.cond.Broadcast()
	}), nil
}

func (s *Scheduler) CancelID(id int64) error {
	if id <= 0 {
		return errors.New("select an operation")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.jobs {
		if j.id == id {
			j.cancel()
			s.cond.Broadcast()
			return nil
		}
	}
	return errors.New("operation has already finished")
}

func (s *Scheduler) Close() {
	s.cancel()
	s.mu.Lock()
	s.cond.Broadcast()
	s.mu.Unlock()
	s.wg.Wait()
}

func (s *Scheduler) worker(pool Pool) {
	defer s.wg.Done()
	for {
		s.mu.Lock()
		j := s.take(pool)
		for j == nil && s.ctx.Err() == nil {
			s.cond.Wait()
			j = s.take(pool)
		}
		if j == nil {
			s.mu.Unlock()
			return
		}
		cancelled := j.ctx.Err() != nil
		if !cancelled {
			for _, key := range j.task.Resources {
				s.busy[key] = true
			}
			s.active[pool]++
		}
		s.mu.Unlock()
		s.execute(j, cancelled)
		j.cancel()
		s.mu.Lock()
		if !cancelled {
			for _, key := range j.task.Resources {
				delete(s.busy, key)
			}
			s.active[pool]--
		}
		delete(s.jobs, j.task.Dedup)
		s.cond.Broadcast()
		s.mu.Unlock()
	}
}

func (s *Scheduler) take(pool Pool) *job {
	queue := s.queues[pool]
	index := -1
	for i, j := range queue {
		if j.ctx.Err() != nil {
			index = i
			break
		}
		blocked := false
		for _, key := range j.task.Resources {
			if s.busy[key] {
				blocked = true
				break
			}
		}
		if blocked {
			continue
		}
		if j.task.Manual || index < 0 {
			index = i
		}
		if j.task.Manual {
			break
		}
	}
	if index < 0 {
		return nil
	}
	j := queue[index]
	copy(queue[index:], queue[index+1:])
	queue[len(queue)-1] = nil
	s.queues[pool] = queue[:len(queue)-1]
	return j
}

func (s *Scheduler) execute(j *job, cancelled bool) {
	var err error
	if cancelled {
		err = j.ctx.Err()
	} else {
		if j.id > 0 {
			err = s.store.StartOp(j.ctx, j.id)
		}
		if err == nil {
			err = j.task.Run(j.ctx, j.id)
		}
	}
	status, message := domain.Success, ""
	if err != nil {
		status, message = domain.Failed, s.redact(err.Error())
		if errors.Is(err, context.Canceled) {
			status = domain.Cancelled
		}
	}
	if j.id > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := s.store.FinishOp(ctx, j.id, status, message); err != nil {
			s.log.Error("failed to save operation result", "id", j.id, "error", s.redact(err.Error()))
		}
		s.log.Info("operation", "id", j.id, "kind", j.task.Name, "project", j.task.Project.String(), "status", status, "error", message)
	} else if err != nil && status != domain.Cancelled {
		s.log.Debug("background operation", "kind", j.task.Name, "project", j.task.Project.String(), "error", message)
	}
}
