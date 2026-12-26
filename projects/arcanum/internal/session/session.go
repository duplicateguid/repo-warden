package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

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
	Tab       string       `json:"tab"`
	Command   string       `json:"command"`
	Output    []OutputLine `json:"output"`
	ExitCode  int          `json:"exit_code"`
	Duration  string       `json:"duration"`
	Source    string       `json:"source"`
	Trimmed   bool         `json:"trimmed,omitempty"`
}

// OutputLine is a single line of command output.
type OutputLine struct {
	Text   string `json:"text"`
	Stream string `json:"stream"`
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

// Dir returns the directory sessions are persisted in.
func (s *Store) Dir() string { return s.dir }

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
// If maxSizeMB is 0, the entry is not persisted.
//
// repoPath is recorded in the session file. It is not used to locate the
// session -- repoID still does that -- but it makes the file self-identifying,
// which the repository ID migration relies on to tell a live session from a
// legacy one. The scan and fix stores already record it; without it here, a
// session written after an upgrade is indistinguishable from state left by an
// older version, and where the legacy and current ID namespaces overlap the
// migration can carry it off to the wrong repository.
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

	// Stamp on every append, not just on creation, so a session written by an
	// earlier version becomes self-identifying as soon as it is next used.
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
	return &sess, nil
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

	tmp := fp + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("writing session tmp: %w", err)
	}

	if err := os.Rename(tmp, fp); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("renaming session: %w", err)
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
