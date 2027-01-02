package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"udit.ca/arcanum/internal/atomicfile"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/safepath"
)

// protectedCount is the number of most-recent entries always kept intact.
const protectedCount = 5

// RepoSession holds all persisted terminal/golem activity for a single repo.
type RepoSession struct {
	RepoPath  string         `json:"repo_path"`
	RepoID    string         `json:"repo_id"`
	Entries   []SessionEntry `json:"entries"`
	ActiveTab string         `json:"active_tab,omitempty"`
	ScrollPos int            `json:"scroll_pos,omitempty"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// SessionEntry represents one command execution and its output.
type SessionEntry struct {
	ID        string       `json:"id"`
	Timestamp time.Time    `json:"timestamp"`
	Tab       string       `json:"tab"` // "terminal" or "golem"
	Command   string       `json:"command"`
	Output    []OutputLine `json:"output"`
	ExitCode  int          `json:"exit_code"`
	Duration  string       `json:"duration"`
	Source    string       `json:"source"` // "manual", "cantrip:{name}" or "golem:{action}"
	Trimmed   bool         `json:"trimmed,omitempty"`
}

// OutputLine is a single line of command output.
type OutputLine struct {
	Text   string `json:"text"`
	Stream string `json:"stream"` // "stdout", "stderr" or "trimmed"
}

// Store manages session persistence for repos.
type Store struct {
	dir       string
	maxSizeMB float64
	mu        sync.Mutex
}

// NewStore creates a Store that persists sessions under dir.
// If maxSizeMB <= 0, persistence is effectively disabled (Append is a no-op).
func NewStore(maxSizeMB float64) *Store {
	return &Store{
		dir:       filepath.Join(config.ConfigDir(), "sessions"),
		maxSizeMB: maxSizeMB,
	}
}

// NewStoreWithDir creates a Store using a custom directory (for tests).
func NewStoreWithDir(dir string, maxSizeMB float64) *Store {
	return &Store{dir: dir, maxSizeMB: maxSizeMB}
}

// filePath locates a repo's session file, rejecting an ID that is not a single
// local path element.
func (s *Store) filePath(repoID string) (string, error) {
	path, err := safepath.Join(s.dir, "", repoID, ".json")
	if err != nil {
		return "", fmt.Errorf("locating session: %w", err)
	}
	return path, nil
}

// SetMaxSizeMB changes the per-repo size limit used by later appends. As with
// NewStore, a limit of zero or less disables persistence; sessions already on
// disk are left alone until something is next appended to them.
func (s *Store) SetMaxSizeMB(maxSizeMB float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.maxSizeMB = maxSizeMB
}

// OutputLimit is how many bytes of output a new entry should have at most, for
// the entries that are always kept whole to fit the size budget. It counts the
// text only, so entries of very short lines can be larger than their share. It
// is zero if nothing is persisted.
func (s *Store) OutputLimit() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.maxSizeMB <= 0 {
		return 0
	}
	return max(int64(s.maxSizeMB*1024*1024)/protectedCount, 1)
}

// Load reads the session for a repo. Returns an empty session if none exists.
// Legacy tab and source names are translated in the returned value only.
func (s *Store) Load(repoID string) (*RepoSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.loadUnlocked(repoID)
}

// Recent returns the last n entries for a repo.
func (s *Store) Recent(repoID string, n int) (*RepoSession, error) {
	sess, err := s.Load(repoID)
	if err != nil {
		return nil, err
	}
	if len(sess.Entries) > n {
		sess.Entries = sess.Entries[len(sess.Entries)-n:]
	}
	return sess, nil
}

// Append adds an entry and trims the session to stay within the size budget.
// If maxSizeMB is 0, the entry is not persisted. An entry with the ID of one that
// is there already is not added again.
//
// repoPath is recorded in the session file. It is not used to locate the
// session -- repoID still does that -- but it makes the file self-identifying,
// as the scan and fix state files are.
func (s *Store) Append(repoID, repoPath string, entry SessionEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.maxSizeMB <= 0 {
		return nil
	}

	sess, err := s.loadUnlocked(repoID)
	if err != nil {
		return err
	}

	if entry.ID != "" && slices.ContainsFunc(sess.Entries, func(e SessionEntry) bool { return e.ID == entry.ID }) {
		return nil
	}

	// Stamp on every append, not just on creation, so a session file without a
	// path gets one as soon as it is next used.
	sess.RepoID = repoID
	if repoPath != "" {
		sess.RepoPath = repoPath
	}
	sess.Entries = append(sess.Entries, entry)
	sess.UpdatedAt = time.Now()
	s.trim(sess)
	return s.saveUnlocked(repoID, sess)
}

// Save persists a full session (used for updating metadata like active tab).
func (s *Store) Save(repoID string, sess *RepoSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveUnlocked(repoID, sess)
}

// Delete removes the session file for a repo.
func (s *Store) Delete(repoID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	fp, err := s.filePath(repoID)
	if err != nil {
		return err
	}
	err = os.Remove(fp)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("deleting session: %w", err)
	}
	return nil
}

// loadUnlocked reads a session without acquiring the mutex (caller holds it).
func (s *Store) loadUnlocked(repoID string) (*RepoSession, error) {
	fp, err := s.filePath(repoID)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(fp)
	if err != nil {
		if os.IsNotExist(err) {
			return &RepoSession{RepoID: repoID, Entries: []SessionEntry{}}, nil
		}
		return nil, fmt.Errorf("reading session: %w", err)
	}

	var sess RepoSession
	if err := json.Unmarshal(data, &sess); err != nil {
		return nil, fmt.Errorf("parsing session: %w", err)
	}
	if sess.Entries == nil {
		sess.Entries = []SessionEntry{}
	}
	emptyOutputs(sess.Entries)
	return &sess, nil
}

// emptyOutputs gives an entry without output an empty list: files saved earlier
// hold null, which the dashboard cannot read.
func emptyOutputs(entries []SessionEntry) {
	for i := range entries {
		if entries[i].Output == nil {
			entries[i].Output = []OutputLine{}
		}
	}
}

// saveUnlocked writes a session atomically without acquiring the mutex.
func (s *Store) saveUnlocked(repoID string, sess *RepoSession) error {
	fp, err := s.filePath(repoID)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("creating session dir: %w", err)
	}

	data, err := json.Marshal(sess)
	if err != nil {
		return fmt.Errorf("marshaling session: %w", err)
	}

	if err := atomicfile.Write(fp, data, 0o644); err != nil {
		return fmt.Errorf("writing session: %w", err)
	}
	return nil
}

// trim applies two-phase trimming to keep the session under the size budget.
// Phase 1: compact old entries (keep metadata, drop output).
// Phase 2: drop oldest compacted entries.
// The last protectedCount entries are always kept intact.
func (s *Store) trim(sess *RepoSession) {
	maxBytes := int(s.maxSizeMB * 1024 * 1024)

	for estimateSize(sess) > maxBytes {
		cutoff := len(sess.Entries) - protectedCount
		if cutoff <= 0 {
			break // only protected entries remain
		}

		// Phase 1: compact oldest non-compacted entry outside the protected window
		compacted := false
		for i := 0; i < cutoff; i++ {
			if !sess.Entries[i].Trimmed {
				sess.Entries[i] = compact(sess.Entries[i])
				compacted = true
				break
			}
		}
		if compacted {
			continue
		}

		// Phase 2: drop oldest compacted entry
		sess.Entries = sess.Entries[1:]
	}
}

// compact replaces an entry's output with a summary line, preserving metadata.
func compact(e SessionEntry) SessionEntry {
	lineCount := len(e.Output)
	e.Output = []OutputLine{{
		Text:   fmt.Sprintf("[output trimmed — was %d lines]", lineCount),
		Stream: "trimmed",
	}}
	e.Trimmed = true
	return e
}

// estimateSize returns a fast approximation of the JSON-serialized size in bytes.
func estimateSize(sess *RepoSession) int {
	size := 200 // base overhead (repo_path, repo_id, active_tab, etc.)
	for _, e := range sess.Entries {
		size += 150 // per-entry metadata overhead
		size += len(e.Command)
		for _, line := range e.Output {
			size += len(line.Text) + 20
		}
	}
	return size
}
