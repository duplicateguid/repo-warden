package proposal

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"udit.ca/arcanum/internal/atomicfile"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/safepath"
)

const (
	dirName       = "instruction-proposals"
	copiesDirName = "copies"
	fileExt       = ".json"
	// maxRecordBytes is the largest stored proposal that is read: JSON can take
	// six bytes for one of the text.
	maxRecordBytes = 6*MaxChanges*MaxFileBytes + 1<<20
)

// errUnreadable reports a stored proposal whose file cannot be read: nothing is
// known of what it holds.
var errUnreadable = errors.New("cannot be read")

// statusUnknown stands for that of a proposal that was read and makes no sense.
const statusUnknown = ""

// Store keeps the proposals, one JSON file each, with the copies of what they
// replaced in a directory below. It is safe for concurrent use within one process;
// no other process writes to it.
type Store struct {
	dir    string
	copies copies
	now    func() time.Time
	// beforeWrite, in tests, runs before each file is written.
	beforeWrite func(index int)

	// mu is held by whatever changes a proposal, from reading it to the end of its
	// writes.
	mu sync.Mutex

	// known are the proposals listed last, without their texts, by ID.
	knownMu sync.Mutex
	known   map[string]knownRecord
}

// knownRecord is a proposal as its file was at a time and size.
type knownRecord struct {
	modTime  time.Time
	size     int64
	proposal Proposal
}

// NewStore returns the store under Arcanum's own directory.
func NewStore() *Store { return NewStoreWithDir(filepath.Join(config.ConfigDir(), dirName)) }

// NewStoreWithDir returns a store in dir, which is made when it is first needed.
func NewStoreWithDir(dir string) *Store {
	return &Store{
		dir: dir, copies: copies{filepath.Join(dir, copiesDirName)},
		now: time.Now, known: map[string]knownRecord{},
	}
}

// Create checks the draft and stores it as an open proposal. It fails with
// ErrInvalid for one that is not well formed, ErrRefused for one that could not be
// applied, and ErrStale when a file no longer holds the text the draft is for.
// Nothing is written but the proposal. When MaxStored are kept, others make room
// for it, with their copies: those that are not applied first. See keepRank and
// UndoLost. It then takes the place of what waits for the same: a fix with no agent
// that of any other such fix, and an agent's draft that of another for the same
// finding or one of the same files.
func (s *Store) Create(d Draft, env Env) (Proposal, error) {
	d.Changes = slices.Clone(d.Changes)
	if err := d.check(); err != nil {
		return Proposal{}, err
	}
	now := s.now()
	p := Proposal{ID: newID(), Status: StatusOpen, CreatedAt: now, ChangedAt: now, Draft: d}
	a := env.area()
	if d.RepoID != "" {
		if _, err := a.repo(d.RepoID); err != nil {
			return Proposal{}, err
		}
	}
	for i := range p.Changes {
		c := &p.Changes[i]
		path, err := a.pathOf(p.RepoID, c)
		if err != nil {
			return Proposal{}, err
		}
		c.Path, c.Real, c.Root, c.Old = path, "", "", nil
	}
	plan, err := a.planApply(&p)
	if err != nil {
		return Proposal{}, err
	}
	for _, step := range plan.steps {
		step.change.Real, step.change.Root = step.real, step.op.spot.at.base
	}
	plan.close()

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.makeRoom(); err != nil {
		return Proposal{}, err
	}
	if err := s.save(&p); err != nil {
		return p, err
	}
	_, err = s.deleteThose(p.replaces)
	return p, err
}

func newID() string {
	id := make([]byte, 16)
	_, _ = rand.Read(id) // never fails
	return hex.EncodeToString(id)
}

// Get returns the proposal with the ID.
func (s *Store) Get(id string) (Proposal, error) {
	path, err := s.path(id)
	if err != nil {
		return Proposal{}, err
	}
	data, err := readBounded(path, maxRecordBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return Proposal{}, ErrNotFound
	}
	if err != nil {
		return Proposal{}, fmt.Errorf("%w: %w: %w", ErrDamaged, errUnreadable, err)
	}
	var p Proposal
	if err := json.Unmarshal(data, &p); err != nil {
		return Proposal{}, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	if err := p.checkStored(id); err != nil {
		return Proposal{}, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	return p, nil
}

func (s *Store) path(id string) (string, error) {
	if !idPattern.MatchString(id) {
		return "", ErrNotFound
	}
	return safepath.Join(s.dir, "", id, fileExt)
}

// readBounded reads a regular file of up to limit bytes.
func readBounded(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errors.New("too large")
	}
	return data, err
}

func (s *Store) save(p *Proposal) error {
	path, err := s.path(p.ID)
	if err != nil {
		return err
	}
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, dirPerm); err != nil {
		return err
	}
	return atomicfile.Write(path, data, filePerm)
}

// setStatus stores the proposal with another status.
func (s *Store) setStatus(p *Proposal, status Status) error {
	p.Status, p.ChangedAt = status, s.now()
	return s.save(p)
}

// Discard deletes an open proposal, or gives up an unfinished one, which Undo can
// then no longer be tried on: that one is kept, with its copies. It changes none of
// the files of the proposal, and removes only a temporary file that a crash left.
func (s *Store) Discard(id string) (Proposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.Get(id)
	if err != nil {
		return Proposal{}, err
	}
	if err := p.allows(StatusOpen, StatusUnfinished); err != nil {
		return Proposal{}, err
	}
	removeTemps(&p) // no later Apply or Undo will
	if p.Status == StatusOpen {
		p.Status = StatusDiscarded
		return p, s.delete(id)
	}
	err = s.setStatus(&p, StatusDiscarded)
	return p, err
}

// allows reports whether the proposal has one of the statuses.
func (p *Proposal) allows(statuses ...Status) error {
	if slices.Contains(statuses, p.Status) {
		return nil
	}
	return fmt.Errorf("%w: it is %s", ErrStatus, p.Status)
}

// all returns the stored proposals without their texts, newest first. damaged holds
// an error for each that cannot be read, by ID.
func (s *Store) all() (found []Proposal, damaged map[string]error, err error) {
	entries, err := os.ReadDir(s.dir)
	if err = ignoreMissing(err); err != nil {
		return nil, nil, err
	}
	s.knownMu.Lock()
	defer s.knownMu.Unlock()
	damaged = map[string]error{}
	next := map[string]knownRecord{}
	for _, entry := range entries {
		id, isRecord := strings.CutSuffix(entry.Name(), fileExt)
		if !isRecord || !idPattern.MatchString(id) {
			continue
		}
		record, err := s.recall(id, entry)
		if errors.Is(err, ErrNotFound) {
			continue // deleted since
		}
		if err != nil {
			damaged[id] = err
			continue
		}
		next[id] = record
		found = append(found, record.proposal)
	}
	s.known = next
	slices.SortFunc(found, func(a, b Proposal) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), strings.Compare(a.ID, b.ID))
	})
	return found, damaged, nil
}

// recall returns what is known of the proposal, reading it again only when its file
// is another one than the last time.
func (s *Store) recall(id string, entry fs.DirEntry) (knownRecord, error) {
	info, err := entry.Info()
	if errors.Is(err, fs.ErrNotExist) {
		return knownRecord{}, ErrNotFound
	}
	if err != nil {
		return knownRecord{}, fmt.Errorf("%w: %w", errUnreadable, err)
	}
	if known, ok := s.known[id]; ok && known.size == info.Size() && known.modTime.Equal(info.ModTime()) {
		return known, nil
	}
	p, err := s.Get(id)
	if err != nil {
		return knownRecord{}, err
	}
	for i := range p.Changes {
		p.Changes[i].Text = ""
	}
	return knownRecord{info.ModTime(), info.Size(), p}, nil
}

// holdsCopies reports whether an old text of the proposal was copied. Of a
// discarded one, only one that was unfinished does.
func (p *Proposal) holdsCopies() bool {
	return slices.ContainsFunc(p.Changes, func(c Change) bool { return c.Old != nil })
}

func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
