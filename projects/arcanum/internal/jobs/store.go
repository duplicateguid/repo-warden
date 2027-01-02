// Package jobs runs background jobs, each in a process of its own that a restart
// of the daemon leaves alone, and keeps their records, one JSON file each.
//
// A job's file is the truth about it, and the daemon and the process that runs
// the job both write it. So a file is only ever replaced whole, and every change
// is made by Store.Update, which holds a lock that other processes see. The job
// may have ended by then: a change of its state has to check that first.
//
// Entry points: NewManager is the daemon's side, which starts, cancels and
// watches jobs. NewRunner is that of `arc job run`, which does the work of one.
// Both use a Store.
package jobs

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"udit.ca/arcanum/internal/atomicfile"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/safepath"
)

const (
	fileExt  = ".json"
	filePerm = 0o600
	dirPerm  = 0o700
)

var (
	// ErrNotFound says that there is no job with the id asked for.
	ErrNotFound = errors.New("no such job")
	// ErrFinished says that a job has ended already.
	ErrFinished = errors.New("the job has ended")
	// ErrUnfinished says that a job has not ended yet.
	ErrUnfinished = errors.New("the job has not ended")
)

// Store reads and writes the job files of one directory. It holds no state, so
// any number of stores, in any number of processes, may share a directory.
type Store struct {
	dir string
	now func() time.Time
}

// NewStore returns the Store of the jobs under the configuration directory.
func NewStore() *Store {
	return NewStoreWithDir(config.JobsDir())
}

// NewStoreWithDir returns a Store of the job files in dir.
func NewStoreWithDir(dir string) *Store {
	return &Store{dir: dir, now: time.Now}
}

// Create saves rec as a new job and returns it as saved: with a new id, the
// time it was made, and queued if it names no state. An id in rec is ignored.
func (s *Store) Create(rec Record) (*Record, error) {
	return s.createIf(rec, func([]*Record) error { return nil })
}

// createIf is Create if admit, which is given every job there is, does not fail.
// No job is made in between.
func (s *Store) createIf(rec Record, admit func([]*Record) error) (*Record, error) {
	rec.ID = newID()
	rec.CreatedAt = s.now().UTC()
	if rec.State == "" {
		rec.State = StateQueued
	}
	path, err := s.path(rec.ID)
	if err != nil {
		return nil, err
	}
	err = s.locked(func() error {
		// List takes no lock.
		existing, err := s.List(Filter{})
		if err != nil {
			return err
		}
		if err := admit(existing); err != nil {
			return err
		}
		return write(path, &rec)
	})
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

// Get returns the job with the given id. It fails with ErrNotFound if there is
// none, and with safepath.ErrInvalidName for an id that could not be one.
func (s *Store) Get(id string) (*Record, error) {
	path, err := s.path(id)
	if err != nil {
		return nil, err
	}
	// No lock: a file is replaced whole, so it is never seen half written.
	return read(path, id)
}

// Update reads a job, has change edit it, and saves it, with no other write in
// between from this process or another. It returns the job as saved. Nothing is
// written if change fails. The id stays what it was.
//
// change sees the job as it is now, which may not be what the caller read
// before: it has to check there that the edit still applies, such as that the
// job has not finished. It must not call the Store, which would wait forever.
func (s *Store) Update(id string, change func(*Record) error) (*Record, error) {
	path, err := s.path(id)
	if err != nil {
		return nil, err
	}
	var rec *Record
	err = s.locked(func() error {
		if rec, err = read(path, id); err != nil {
			return err
		}
		if err := change(rec); err != nil {
			return err
		}
		rec.ID = id
		return write(path, rec)
	})
	if err != nil {
		return nil, err
	}
	return rec, nil
}

// Delete removes a job's file, whatever its state. A job that is not there is
// not an error.
func (s *Store) Delete(id string) error {
	path, err := s.path(id)
	if err != nil {
		return err
	}
	return s.locked(func() error { return remove(path) })
}

// deleteFinished removes the file of a job that has ended. It fails with
// ErrNotFound if there is none, and with ErrUnfinished for one that has not.
func (s *Store) deleteFinished(id string) error {
	path, err := s.path(id)
	if err != nil {
		return err
	}
	return s.locked(func() error {
		rec, err := read(path, id)
		if err != nil {
			return err
		}
		if !rec.State.Finished() {
			return ErrUnfinished
		}
		return remove(path)
	})
}

// List returns the jobs that filter picks, newest first. A file that cannot be
// read as a job is left out.
func (s *Store) List(filter Filter) ([]*Record, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return []*Record{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("listing jobs: %w", err)
	}
	records := []*Record{}
	for _, entry := range entries {
		id, isJob := strings.CutSuffix(entry.Name(), fileExt)
		if !isJob {
			continue
		}
		rec, err := s.Get(id)
		if err != nil || !filter.matches(rec.Job) {
			continue
		}
		records = append(records, rec)
	}
	slices.SortFunc(records, newestFirst)
	return records, nil
}

// Prune removes finished jobs: those that ended longer than maxAge ago, and of
// the others all but the maxCount that ended last. A limit of zero or less is no
// limit. Unfinished jobs are kept and not counted. It returns the ids removed.
func (s *Store) Prune(maxAge time.Duration, maxCount int) ([]string, error) {
	// Without jobs there is no directory, and none is made to find that out.
	if _, err := os.Stat(s.dir); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var removed []string
	err := s.locked(func() error {
		records, err := s.List(Filter{})
		if err != nil {
			return err
		}
		var errs []error
		for _, id := range s.expired(records, maxAge, maxCount) {
			path, err := s.path(id)
			if err == nil {
				err = remove(path)
			}
			if err != nil {
				errs = append(errs, err)
				continue
			}
			removed = append(removed, id)
		}
		return errors.Join(errs...)
	})
	return removed, err
}

// expired returns the ids of the records that Prune removes.
func (s *Store) expired(records []*Record, maxAge time.Duration, maxCount int) []string {
	finished := slices.DeleteFunc(slices.Clone(records), func(r *Record) bool { return !r.State.Finished() })
	slices.SortStableFunc(finished, func(a, b *Record) int { return endedAt(b).Compare(endedAt(a)) })
	cutoff := s.now().Add(-maxAge)
	var ids []string
	for i, rec := range finished {
		tooOld := maxAge > 0 && endedAt(rec).Before(cutoff)
		tooMany := maxCount > 0 && i >= maxCount
		if tooOld || tooMany {
			ids = append(ids, rec.ID)
		}
	}
	return ids
}

// endedAt is when a finished job ended, or when it was made if that was not
// recorded.
func endedAt(rec *Record) time.Time {
	if rec.FinishedAt.IsZero() {
		return rec.CreatedAt
	}
	return rec.FinishedAt
}

func newestFirst(a, b *Record) int {
	if order := b.CreatedAt.Compare(a.CreatedAt); order != 0 {
		return order
	}
	return strings.Compare(a.ID, b.ID)
}

// newID returns a random id, in lower case so that two never differ only in
// case.
func newID() string {
	return strings.ToLower(rand.Text())
}

// path locates a job's file, refusing an id that is not a single local path
// element.
func (s *Store) path(id string) (string, error) {
	path, err := safepath.Join(s.dir, "", id, fileExt)
	if err != nil {
		return "", fmt.Errorf("locating job: %w", err)
	}
	return path, nil
}

// locked runs fn while no other writer of the directory runs.
func (s *Store) locked(fn func() error) error {
	if err := os.MkdirAll(s.dir, dirPerm); err != nil {
		return fmt.Errorf("creating jobs directory: %w", err)
	}
	release, err := lockDir(filepath.Clean(s.dir))
	if err != nil {
		return fmt.Errorf("locking jobs directory: %w", err)
	}
	defer release()
	return fn()
}

// read loads the job file at path, which has to hold the job with the given id.
func read(path, id string) (*Record, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: %q", ErrNotFound, id)
	}
	if err != nil {
		return nil, fmt.Errorf("reading job: %w", err)
	}
	var rec Record
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, fmt.Errorf("parsing job %q: %w", id, err)
	}
	if rec.ID != id {
		return nil, fmt.Errorf("parsing job %q: the file holds job %q", id, rec.ID)
	}
	fillSteps(&rec)
	return &rec, nil
}

func write(path string, rec *Record) error {
	fillSteps(rec)
	data, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("marshaling job: %w", err)
	}
	if err := atomicfile.Write(path, data, filePerm); err != nil {
		return fmt.Errorf("writing job: %w", err)
	}
	return nil
}

// fillSteps gives a record with no steps an empty list, which the API sends as
// [] rather than null.
func fillSteps(rec *Record) {
	if rec.Steps == nil {
		rec.Steps = []Step{}
	}
}

func remove(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("deleting job: %w", err)
	}
	return nil
}
