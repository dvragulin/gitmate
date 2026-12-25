package storage

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"gitmate/internal/config"
	"gitmate/internal/domain"
	_ "modernc.org/sqlite"
)

//go:embed 001_initial.sql
var initialSchema string

//go:embed 002_starred.sql
var starredSchema string

// Single writer process (guarded by the application lock). Cache immutable
// slices separately so progress writes never invalidate project metadata.
type Store struct {
	db                           *sql.DB
	metadata, repositories, jobs atomic.Uint64
	cacheMu                      sync.Mutex
	cache                        Catalog
}

func Open(ctx context.Context, path string) (*Store, error) {
	if err := config.PrivateFile(path); err != nil {
		return nil, err
	}
	uri := url.URL{Scheme: "file", Path: path}
	db, err := sql.Open("sqlite", uri.String()+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := config.PrivateFile(path); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// ReadCatalog takes one SQLite snapshot, including committed WAL changes,
// without running migrations or taking the application lock.
func ReadCatalog(ctx context.Context, path string) (Catalog, error) {
	if _, err := config.RegularFile(path); err != nil {
		return Catalog{}, err
	}
	uri := url.URL{Scheme: "file", Path: path}
	db, err := sql.Open("sqlite", uri.String()+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return Catalog{}, err
	}
	s := Store{db: db}
	catalog, err := s.Catalog(ctx)
	return catalog, errors.Join(err, db.Close())
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	switch version {
	case 0:
		if _, err := tx.ExecContext(ctx, initialSchema); err != nil {
			return err
		}
		fallthrough
	case 1:
		if _, err := tx.ExecContext(ctx, starredSchema); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "PRAGMA user_version=2"); err != nil {
			return err
		}
	case 2:
	default:
		return fmt.Errorf("unsupported SQLite catalog version %d", version)
	}
	return tx.Commit()
}

func millis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func instant(value int64) time.Time {
	if value == 0 {
		return time.Time{}
	}
	return time.UnixMilli(value)
}

func (s *Store) Register(ctx context.Context, instances []config.Source) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, inst := range instances {
		if _, err := tx.ExecContext(ctx, `INSERT INTO instances(name,url) VALUES(?,?)
			ON CONFLICT(name) DO UPDATE SET url=excluded.url`, inst.Name, inst.URL); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO sync_state(instance,status) VALUES(?,'CACHED')`,
			inst.Name); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE sync_state SET status='CACHED' WHERE status IN ('ONLINE','SYNCING')"); err != nil {
		return err
	}
	return tx.Commit()
}

// DiscoveryAnchor uses the last successful refresh, or the most recent failure
// for retry pacing. A cancelled refresh must not postpone a stale catalog.
func (s *Store) DiscoveryAnchor(ctx context.Context, instance string) (time.Time, error) {
	var ms int64
	err := s.db.QueryRowContext(ctx, `SELECT CASE
        WHEN status IN ('OFFLINE', 'NO TOKEN') THEN max(last_success, last_attempt)
        ELSE last_success END FROM sync_state WHERE instance=?`, instance).Scan(&ms)
	return instant(ms), err
}

func (s *Store) DiscoveryState(ctx context.Context, instance, status, message string) error {
	// A retry in progress or cancelled is not evidence that the source is back.
	// ApplyDiscovery clears OFFLINE atomically with the new catalog.
	_, err := s.db.ExecContext(ctx, "UPDATE sync_state SET status=?,error=?,last_attempt=? WHERE instance=? AND NOT (status='OFFLINE' AND ? IN ('SYNCING','CACHED'))",
		status, message, millis(time.Now()), instance, status)
	return err
}

// ApplyStarred replaces a single source's membership only after every page
// has loaded. A failed request never invalidates the ordinary catalog.
func (s *Store) ApplyStarred(ctx context.Context, instance string, projects []domain.Project) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "UPDATE projects SET starred=0 WHERE instance=? AND starred=1", instance); err != nil {
		return err
	}
	if err = saveProjects(ctx, tx, instance, projects, true); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE sync_state SET last_starred=? WHERE instance=?", millis(time.Now()), instance); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.metadata.Add(1)
	return nil
}

func saveProjects(ctx context.Context, tx *sql.Tx, instance string, projects []domain.Project, starred bool) error {
	// Discovery owns availability. A starred-only repository becomes a
	// regular one if it is later returned by Discovery, never the reverse.
	const upsert = `INSERT INTO projects(instance,project_id,name,namespace_path,archived,available,data,starred,star_only)
        VALUES(?,?,?,?,?,1,?,?,?) ON CONFLICT(instance,project_id) DO UPDATE SET
        name=excluded.name, namespace_path=excluded.namespace_path, archived=excluded.archived, data=excluded.data, `
	query := upsert + "available=1, star_only=0"
	if starred {
		query = upsert + "starred=1"
	}
	for _, p := range projects {
		if p.Instance != instance || p.ProjectID <= 0 {
			return errors.New("invalid project identity")
		}
		data, err := json.Marshal(p)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, query, instance, p.ProjectID, p.Name, p.NamespacePath, p.Archived, data, starred, starred); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ApplyDiscovery(ctx context.Context, instance string, projects []domain.Project, groups []domain.Group) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "UPDATE projects SET available=0 WHERE instance=? AND available=1 AND star_only=0", instance); err != nil {
		return err
	}
	if err := saveProjects(ctx, tx, instance, projects, false); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM groups WHERE instance=?", instance); err != nil {
		return err
	}
	for _, group := range groups {
		data, err := json.Marshal(group)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO groups(instance,group_id,full_path,data) VALUES(?,?,?,?)",
			instance, group.ID, group.FullPath, data); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, "UPDATE sync_state SET status='ONLINE',error='',last_success=? WHERE instance=?",
		millis(time.Now()), instance)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.metadata.Add(1)
	return nil
}

func (s *Store) Project(ctx context.Context, key domain.Key) (domain.Project, error) {
	p := domain.Project{Key: key}
	var data []byte
	err := s.db.QueryRowContext(ctx, "SELECT available OR starred,starred,star_only,data FROM projects WHERE instance=? AND project_id=?",
		key.Instance, key.ProjectID).Scan(&p.Available, &p.Starred, &p.StarOnly, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	err = decodeProject(data, &p)
	return p, err
}

func decodeProject(data []byte, p *domain.Project) error {
	available := p.Available
	err := json.Unmarshal(data, p)
	p.Available = available
	return err
}

func (s *Store) Repo(ctx context.Context, key domain.Key) (domain.Repository, error) {
	r := domain.Repository{Key: key}
	var data []byte
	err := s.db.QueryRowContext(ctx, "SELECT present,data FROM repositories WHERE instance=? AND project_id=?",
		key.Instance, key.ProjectID).Scan(&r.Present, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	err = decodeRepo(data, &r)
	return r, err
}

func decodeRepo(data []byte, r *domain.Repository) error {
	present := r.Present
	err := json.Unmarshal(data, r)
	r.Present = present
	if !present {
		r.Git = domain.GitStatus{}
	}
	return err
}

// Drop cache entries left by an interrupted deletion after YAML recovery.
func (s *Store) ReconcileRepos(ctx context.Context, assignments map[domain.Key]domain.Assignment) error {
	keys, err := collect(ctx, s.db, "SELECT instance,project_id FROM repositories", func(rows *sql.Rows) (domain.Key, error) {
		var k domain.Key
		err := rows.Scan(&k.Instance, &k.ProjectID)
		return k, err
	})
	if err != nil {
		return err
	}
	for _, k := range keys {
		if _, ok := assignments[k]; !ok {
			if err := s.DeleteRepo(ctx, k); err != nil {
				return err
			}
		}
	}
	return nil
}

// PreserveProject keeps an assignment's server identity when the discovery
// cache is empty. Only Discovery may confirm availability or replace metadata.
func (s *Store) PreserveProject(ctx context.Context, p domain.Project) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO projects(instance,project_id,name,namespace_path,archived,available,data)
		VALUES(?,?,?,?,0,0,?) ON CONFLICT(instance,project_id) DO NOTHING`,
		p.Instance, p.ProjectID, p.Name, p.NamespacePath, data)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 0 {
		s.metadata.Add(1)
	}
	return nil
}

func (s *Store) DeleteRepo(ctx context.Context, key domain.Key) error {
	defer s.repositories.Add(1)
	_, err := s.db.ExecContext(ctx, "DELETE FROM repositories WHERE instance=? AND project_id=?", key.Instance, key.ProjectID)
	return err
}

func (s *Store) SaveRepo(ctx context.Context, r domain.Repository) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO repositories(instance,project_id,present,next_fetch,data) VALUES(?,?,?,?,?)
		ON CONFLICT(instance,project_id) DO UPDATE SET present=excluded.present,next_fetch=excluded.next_fetch,data=excluded.data WHERE data<>excluded.data OR present<>excluded.present`,
		r.Instance, r.ProjectID, r.Present, millis(r.NextFetch), data)
	if err == nil {
		if n, e := result.RowsAffected(); e != nil || n != 0 {
			s.repositories.Add(1)
		}
	}
	return err
}

func (s *Store) FetchPaused(ctx context.Context, instance string) (bool, error) {
	var paused bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sync_state WHERE instance=? AND status='OFFLINE')", instance).Scan(&paused)
	return paused, err
}

func (s *Store) Due(ctx context.Context, at time.Time) ([]domain.Key, error) {
	return collect(ctx, s.db, "SELECT instance,project_id FROM repositories WHERE present=1 AND next_fetch>=0 AND next_fetch<=? AND instance NOT IN (SELECT instance FROM sync_state WHERE status='OFFLINE') ORDER BY next_fetch",
		func(row *sql.Rows) (domain.Key, error) {
			var key domain.Key
			err := row.Scan(&key.Instance, &key.ProjectID)
			return key, err
		}, millis(at))
}

func (s *Store) CreateOp(ctx context.Context, kind string, key domain.Key, progress string) (int64, error) {
	defer s.jobs.Add(1)
	result, err := s.db.ExecContext(ctx, "INSERT INTO operations(instance,project_id,kind,status,created,progress) VALUES(?,?,?,'PENDING',?,?)",
		key.Instance, key.ProjectID, kind, millis(time.Now()), progress)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func (s *Store) StartOp(ctx context.Context, id int64) error {
	defer s.jobs.Add(1)
	_, err := s.db.ExecContext(ctx, `UPDATE operations SET status='RUNNING',started=?,attempts=attempts+1,
		progress=CASE kind WHEN 'discovery' THEN 'Reading repository API'
		WHEN 'fetch' THEN 'Checking and updating origin refs'
		WHEN 'clone' THEN 'Checking path and cloning'
		WHEN 'pull' THEN 'Checking branch and fast-forwarding'
		WHEN 'delete' THEN 'Checking and deleting local folder'
		WHEN 'forget' THEN 'Removing local records'
		WHEN 'sync' THEN 'Checking branches'
		WHEN 'clean' THEN 'Checking branches'
		WHEN 'prune' THEN 'Checking branches'
		WHEN 'default' THEN 'Checking branches'
		WHEN 'switch' THEN 'Checking branches'
		WHEN 'upstream' THEN 'Checking branches'
		ELSE 'Checking and saving paths' END WHERE id=?`, millis(time.Now()), id)
	return err
}

func (s *Store) SetOpProgress(ctx context.Context, id int64, progress string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE operations SET progress=? WHERE id=? AND status='RUNNING'", progress, id)
	return err
}

func (s *Store) FinishOp(ctx context.Context, id int64, status domain.OpStatus, message string) error {
	defer s.jobs.Add(1)
	_, err := s.db.ExecContext(ctx, "UPDATE operations SET status=?,finished=?,error=?,progress='' WHERE id=?",
		status, millis(time.Now()), message, id)
	return err
}

func (s *Store) InterruptOps(ctx context.Context) error {
	defer s.jobs.Add(1)
	_, err := s.db.ExecContext(ctx, `UPDATE operations SET status='INTERRUPTED',finished=?,
		error='GitMate was interrupted',progress='' WHERE status IN ('RUNNING','PENDING')`, millis(time.Now()))
	return err
}

type Catalog struct {
	Metadata, Repositories, Jobs uint64
	valid                        bool
	Projects                     []domain.Project
	Groups                       []domain.Group
	Repos                        []domain.Repository
	Instances                    []domain.InstanceState
	Operations                   []domain.Operation
	ProjectOps                   []domain.Operation
}

func (s *Store) Catalog(ctx context.Context) (Catalog, error) {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	c := s.cache
	// Sample generations before taking the SQLite snapshot. A concurrent commit
	// may cause a redundant refresh but can never make an old slice look new.
	meta, repos, jobs := s.metadata.Load(), s.repositories.Load(), s.jobs.Load()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return c, err
	}
	defer tx.Rollback()
	if !c.valid || c.Metadata != meta {
		c.Metadata = meta
		c.Projects, err = collect(ctx, tx, "SELECT available OR starred,starred,star_only,data FROM projects ORDER BY namespace_path COLLATE NOCASE,instance,project_id",
			func(row *sql.Rows) (domain.Project, error) {
				var p domain.Project
				var data []byte
				if err := row.Scan(&p.Available, &p.Starred, &p.StarOnly, &data); err != nil {
					return p, err
				}
				err := decodeProject(data, &p)
				return p, err
			})
		if err != nil {
			return c, err
		}
		c.Groups, err = collect(ctx, tx, "SELECT data FROM groups ORDER BY instance,full_path COLLATE NOCASE",
			func(row *sql.Rows) (domain.Group, error) {
				var g domain.Group
				var data []byte
				if err := row.Scan(&data); err != nil {
					return g, err
				}
				err := json.Unmarshal(data, &g)
				return g, err
			})
		if err != nil {
			return c, err
		}
	}
	if !c.valid || c.Repositories != repos {
		c.Repositories = repos
		c.Repos, err = collect(ctx, tx, "SELECT present,data FROM repositories",
			func(row *sql.Rows) (domain.Repository, error) {
				var r domain.Repository
				var data []byte
				if err := row.Scan(&r.Present, &data); err != nil {
					return r, err
				}
				err := decodeRepo(data, &r)
				return r, err
			})
		if err != nil {
			return c, err
		}
	}
	c.Instances, err = collect(ctx, tx, `SELECT i.name,i.url,s.status,s.error,s.last_attempt,s.last_success,s.last_starred
		FROM instances i JOIN sync_state s ON i.name=s.instance ORDER BY i.name`,
		func(row *sql.Rows) (domain.InstanceState, error) {
			var i domain.InstanceState
			var attempt, success, stars int64
			err := row.Scan(&i.Name, &i.URL, &i.Status, &i.Error, &attempt, &success, &stars)
			i.LastStarred = instant(stars)
			i.LastAttempt, i.LastSuccess = instant(attempt), instant(success)
			return i, err
		})
	if err != nil {
		return c, err
	}
	const fields = "id,instance,project_id,kind,status,created,started,finished,attempts,error,progress"
	c.Operations, err = collect(ctx, tx, "SELECT "+fields+
		" FROM operations WHERE status IN ('RUNNING','PENDING') UNION ALL SELECT "+fields+
		" FROM (SELECT * FROM operations WHERE status NOT IN ('RUNNING','PENDING') ORDER BY id DESC LIMIT 200) ORDER BY id DESC", scanOp)
	if err != nil {
		return c, err
	}
	if !c.valid || c.Jobs != jobs {
		c.Jobs = jobs
		c.ProjectOps, err = collect(ctx, tx, "SELECT "+fields+` FROM operations WHERE id IN (
		SELECT coalesce(max(CASE WHEN status IN ('RUNNING','PENDING') THEN id END),max(id))
		FROM operations WHERE project_id<>0 GROUP BY instance,project_id)`, scanOp)
		if err != nil {
			return Catalog{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Catalog{}, err
	}
	c.valid = true
	s.cache = c
	return c, nil
}

func scanOp(row *sql.Rows) (domain.Operation, error) {
	var op domain.Operation
	var created, started, finished int64
	err := row.Scan(&op.ID, &op.Instance, &op.ProjectID, &op.Kind, &op.Status, &created, &started, &finished, &op.Attempts, &op.Error, &op.Progress)
	op.Created, op.Started, op.Finished = instant(created), instant(started), instant(finished)
	return op, err
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func collect[T any](ctx context.Context, db queryer, query string, scan func(*sql.Rows) (T, error), args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, rows.Err()
}
