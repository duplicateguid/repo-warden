package security

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/safepath"
)

const (
	stateFileExt  = ".json"
	fixFilePrefix = "fix-"
)

// Store manages persistent security scan results on disk.
// Each repo gets one JSON file in the store directory.
type Store struct {
	dir string
	mu  sync.RWMutex
}

// NewStore creates a Store that persists scan results under the default config directory.
func NewStore() *Store {
	return &Store{
		dir: filepath.Join(config.ConfigDir(), securityName),
	}
}

// NewStoreWithDir creates a Store using a custom directory (for tests).
func NewStoreWithDir(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) filePath(repoID string) (string, error) {
	return repoFilePath(s.dir, "", repoID)
}

// Dir returns the directory scan results are persisted in.
func (s *Store) Dir() string { return s.dir }

// Get reads the cached scan result for a repo.
// Returns nil, nil if no result exists.
func (s *Store) Get(repoID string) (*ScanResult, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.readResult(repoID)
}

// Save persists a scan result atomically (write to .tmp, then rename).
func (s *Store) Save(result *ScanResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	fp, err := s.filePath(result.RepoID)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("creating security dir: %w", err)
	}

	data, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("marshaling security result: %w", err)
	}

	tmp := fp + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("writing security tmp: %w", err)
	}

	if err := os.Rename(tmp, fp); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("renaming security result: %w", err)
	}
	return nil
}

// Delete removes the cached result for a repo.
func (s *Store) Delete(repoID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	fp, err := s.filePath(repoID)
	if err != nil {
		return err
	}
	err = os.Remove(fp)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("deleting security result: %w", err)
	}
	return nil
}

// GetSummary reads only the summary and status from a cached result (lightweight).
// Returns nil, nil, nil if no result exists.
func (s *Store) GetSummary(repoID string) (*ScanSummary, *ScanStatus, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result, err := s.readResult(repoID)
	if err != nil {
		return nil, nil, err
	}
	if result == nil {
		return nil, nil, nil
	}

	status := result.Status
	return &result.Summary, &status, nil
}

// readResult reads and unmarshals a scan result without acquiring the mutex.
func (s *Store) readResult(repoID string) (*ScanResult, error) {
	fp, err := s.filePath(repoID)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(fp)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading scan result: %w", err)
	}

	var result ScanResult
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("parsing scan result: %w", err)
	}
	return &result, nil
}

func (s *Store) fixFilePath(repoID string) (string, error) {
	return repoFilePath(s.dir, fixFilePrefix, repoID)
}

// repoFilePath locates a repo's state file, rejecting an ID that is not a
// single local path element.
func repoFilePath(dir, prefix, repoID string) (string, error) {
	path, err := safepath.Join(dir, prefix, repoID, stateFileExt)
	if err != nil {
		return "", fmt.Errorf("locating security state: %w", err)
	}
	return path, nil
}

// SaveFixState persists a fix job state atomically (write to .tmp, then rename).
func (s *Store) SaveFixState(state *FixJobState) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	fp, err := s.fixFilePath(state.RepoID)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return fmt.Errorf("creating security dir: %w", err)
	}

	data, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("marshaling fix state: %w", err)
	}

	tmp := fp + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("writing fix state tmp: %w", err)
	}

	if err := os.Rename(tmp, fp); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("renaming fix state: %w", err)
	}
	return nil
}

// GetFixState reads the persisted fix state for a repo.
// Returns nil, nil if no state exists.
func (s *Store) GetFixState(repoID string) (*FixJobState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	fp, err := s.fixFilePath(repoID)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(fp)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading fix state: %w", err)
	}

	var state FixJobState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("parsing fix state: %w", err)
	}
	return &state, nil
}

// DeleteFixState removes the persisted fix state for a repo.
func (s *Store) DeleteFixState(repoID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	fp, err := s.fixFilePath(repoID)
	if err != nil {
		return err
	}
	err = os.Remove(fp)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("deleting fix state: %w", err)
	}
	return nil
}

// ListFixStates reads all persisted fix-*.json files from the store directory
// and returns the decoded states. Non-existent directory returns nil, nil.
func (s *Store) ListFixStates() ([]*FixJobState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	pattern := filepath.Join(s.dir, fixFilePrefix+"*"+stateFileExt)
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil, fmt.Errorf("listing fix states: %w", err)
	}

	var states []*FixJobState
	for _, path := range matches {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var state FixJobState
		if json.Unmarshal(data, &state) != nil {
			continue
		}
		if states == nil {
			states = make([]*FixJobState, 0, len(matches))
		}
		states = append(states, &state)
	}
	return states, nil
}
