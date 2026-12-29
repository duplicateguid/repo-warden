package syncstate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"

	"udit.ca/arcanum/internal/atomicfile"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/safepath"
)

const (
	dirName   = "sync"
	fileExt   = ".json"
	filePerm  = 0o644
	dirPerm   = 0o755
	logPrefix = "sync state: "
)

// Store keeps the records on disk. It caches nothing, so that what another
// process writes or deletes is seen at once.
type Store struct {
	dir  string
	logf func(format string, args ...any)
}

// NewStore returns the store under the configuration directory.
func NewStore() *Store {
	return NewStoreWithDir(filepath.Join(config.ConfigDir(), dirName))
}

// NewStoreWithDir returns a store in dir.
func NewStoreWithDir(dir string) *Store {
	return &Store{dir: dir, logf: func(format string, args ...any) { log.Printf(logPrefix+format, args...) }}
}

// SetLogger has the store report what it could not read or write to logf. It is
// to be called before the store is used.
func (s *Store) SetLogger(logf func(format string, args ...any)) {
	s.logf = logf
}

// Get returns the record of a repository, or nil when there is none. A record
// that cannot be read counts as none.
func (s *Store) Get(repoID string) *git.SyncBlock {
	block, err := s.read(repoID)
	if err != nil {
		s.logf("reading the record of %s: %v", repoID, err)
		return nil
	}
	return block
}

// Attach sets the record of the repository that info describes on it.
func (s *Store) Attach(info *git.RepoInfo) {
	info.SyncBlocked = s.Get(info.ID)
}

// Record applies what came of a sync to the record of a repository, and reports
// whether the repository has just become blocked. A blocked result is changed to
// say what the record says, which keeps the time since which it is blocked. A
// record that cannot be written is logged, and the repository then counts as
// having just become blocked, so that the user is told.
func (s *Store) Record(repoID string, result *git.SyncResult) (becameBlocked bool) {
	switch result.Status {
	case git.SyncStatusBlocked:
		return s.block(repoID, result)
	case git.SyncStatusSynced, git.SyncStatusUnchanged, git.SyncStatusCleaned:
		s.Delete(repoID)
	}
	return false
}

func (s *Store) block(repoID string, result *git.SyncResult) bool {
	if result.Blocked == nil {
		return false
	}
	before := s.Get(repoID)
	block := merged(before, *result.Blocked)
	result.Blocked = &block
	if err := s.write(repoID, &block); err != nil {
		s.logf("writing the record of %s: %v", repoID, err)
		return true
	}
	return before == nil
}

// merged is the record of a repository that is blocked as found says, when it was
// recorded as before, which may be nil. The files that an update left when it
// stopped part-way read as uncommitted changes or as in the way from then on, so
// that reason and its detail are kept.
func merged(before *git.SyncBlock, found git.SyncBlock) git.SyncBlock {
	if found.Since.IsZero() {
		found.Since = time.Now()
	}
	if found.Files == nil {
		found.Files = []string{}
	}
	if before == nil {
		return found
	}
	found.Since = before.Since
	if before.Reason != git.SyncBlockPartial {
		return found
	}
	if found.Reason == git.SyncBlockInTheWay && leftBy(before, found.Files) {
		// These are only some of them: the changed ones are not looked for then. A
		// list that was cut short may not name what is in the way now.
		if before.FileCount == len(before.Files) {
			found.Files, found.FileCount = before.Files, before.FileCount
		}
		found.Reason, found.Detail = before.Reason, before.Detail
	}
	if found.Reason == git.SyncBlockUncommitted {
		found.Reason, found.Detail = before.Reason, before.Detail
	}
	return found
}

// leftBy reports whether the files are all among those that a partial update left,
// or can be, since a block lists only the first ones.
func leftBy(partial *git.SyncBlock, files []string) bool {
	return partial.FileCount > len(partial.Files) ||
		!slices.ContainsFunc(files, func(name string) bool { return !slices.Contains(partial.Files, name) })
}

// Delete removes the record of a repository, if there is one. A failure is
// logged.
func (s *Store) Delete(repoID string) {
	path, err := s.path(repoID)
	if err == nil {
		err = os.Remove(path)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.logf("deleting the record of %s: %v", repoID, err)
	}
}

// Forget deletes the records of repositories that are no longer tracked.
func (s *Store) Forget(repoPaths ...string) {
	for _, repoPath := range repoPaths {
		s.Delete(git.PathToID(repoPath))
	}
}

func (s *Store) path(repoID string) (string, error) {
	return safepath.Join(s.dir, "", repoID, fileExt)
}

// read returns nil, nil when there is no record.
func (s *Store) read(repoID string) (*git.SyncBlock, error) {
	path, err := s.path(repoID)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var block git.SyncBlock
	if err := json.Unmarshal(data, &block); err != nil {
		return nil, fmt.Errorf("parsing: %w", err)
	}
	if block.Files == nil {
		block.Files = []string{}
	}
	return &block, nil
}

func (s *Store) write(repoID string, block *git.SyncBlock) error {
	path, err := s.path(repoID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, dirPerm); err != nil {
		return err
	}
	data, err := json.Marshal(block)
	if err != nil {
		return err
	}
	return atomicfile.Write(path, data, filePerm)
}
