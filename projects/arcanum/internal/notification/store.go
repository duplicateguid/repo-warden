package notification

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	defaultMaxItems = 500
	defaultMaxAge   = 30 * 24 * time.Hour // 30 days
	defaultLimit    = 50

	errLoadingStoreFmt = "loading store: %w"
)

// ListFilter controls which notifications are returned by Store.List.
type ListFilter struct {
	Category   Category    // Empty string = all
	EventTypes []EventType // nil/empty = all
	ReadState  *bool       // nil = all, true = read only, false = unread only
	Since      time.Time   // Zero = no lower bound
	Limit      int         // 0 = default (50)
	Offset     int         // For pagination
}

// Store provides thread-safe, file-backed storage for notifications.
// It lazily loads from disk on first read and auto-prunes old entries on Add.
type Store struct {
	mu       sync.RWMutex
	path     string
	items    []Notification
	maxItems int
	maxAge   time.Duration
	loaded   bool
}

// NewStore creates a Store that persists notifications to a JSON file
// inside configDir.
func NewStore(configDir string) *Store {
	return &Store{
		path:     filepath.Join(configDir, "notifications.json"),
		maxItems: defaultMaxItems,
		maxAge:   defaultMaxAge,
	}
}

// Add appends a notification, prunes stale entries, and persists to disk.
func (s *Store) Add(n Notification) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.ensureLoaded(); err != nil {
		return fmt.Errorf(errLoadingStoreFmt, err)
	}

	s.items = append(s.items, n)
	s.pruneItems()

	return s.save()
}

// List returns notifications matching the filter in reverse chronological
// order. It returns the paginated slice, the total count of matching items
// (before pagination), and any error.
func (s *Store) List(filter ListFilter) ([]Notification, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if err := s.ensureLoadedRead(); err != nil {
		return nil, 0, fmt.Errorf(errLoadingStoreFmt, err)
	}

	matched := s.applyFilter(filter)
	total := len(matched)

	// Paginate.
	limit := filter.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	start := filter.Offset
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}

	result := make([]Notification, end-start)
	copy(result, matched[start:end])
	return result, total, nil
}

// applyFilter returns items matching the filter in newest-first order.
func (s *Store) applyFilter(filter ListFilter) []Notification {
	matched := make([]Notification, 0, len(s.items))
	for i := len(s.items) - 1; i >= 0; i-- {
		if matchesFilter(s.items[i], filter) {
			matched = append(matched, s.items[i])
		}
	}
	return matched
}

// matchesFilter reports whether a single notification matches the filter.
func matchesFilter(n Notification, f ListFilter) bool {
	if f.Category != "" && n.Category() != f.Category {
		return false
	}
	if len(f.EventTypes) > 0 && !eventTypeIn(n.Type, f.EventTypes) {
		return false
	}
	if f.ReadState != nil && n.Read != *f.ReadState {
		return false
	}
	if !f.Since.IsZero() && n.Timestamp.Before(f.Since) {
		return false
	}
	return true
}

// eventTypeIn checks membership in a slice of EventType.
func eventTypeIn(t EventType, types []EventType) bool {
	for _, et := range types {
		if et == t {
			return true
		}
	}
	return false
}

// MarkRead marks the notifications with the given IDs as read and persists.
func (s *Store) MarkRead(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.ensureLoaded(); err != nil {
		return fmt.Errorf(errLoadingStoreFmt, err)
	}

	idSet := makeIDSet(ids)
	changed := false
	for i := range s.items {
		if idSet[s.items[i].ID] && !s.items[i].Read {
			s.items[i].Read = true
			changed = true
		}
	}

	if !changed {
		return nil
	}
	return s.save()
}

// MarkAllRead marks every notification as read and persists.
func (s *Store) MarkAllRead() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.ensureLoaded(); err != nil {
		return fmt.Errorf(errLoadingStoreFmt, err)
	}

	changed := false
	for i := range s.items {
		if !s.items[i].Read {
			s.items[i].Read = true
			changed = true
		}
	}

	if !changed {
		return nil
	}
	return s.save()
}

// Delete removes notifications with the given IDs and persists.
func (s *Store) Delete(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.ensureLoaded(); err != nil {
		return fmt.Errorf(errLoadingStoreFmt, err)
	}

	idSet := makeIDSet(ids)
	filtered := make([]Notification, 0, len(s.items))
	for _, n := range s.items {
		if !idSet[n.ID] {
			filtered = append(filtered, n)
		}
	}

	if len(filtered) == len(s.items) {
		return nil
	}
	s.items = filtered
	return s.save()
}

// MigrateRepoIDs rewrites persisted repository IDs through byLegacy, reporting
// whether anything changed.
//
// RepoID is a durable reference to a repository, not display text: the panel
// hands it straight to repo navigation. Changing the ID alphabet therefore
// leaves every stored notification pointing at a repository that no longer
// resolves, so the history has to be migrated alongside the state files.
//
// Only IDs the caller could map unambiguously are rewritten. An unknown ID may
// belong to a repository the user has not re-added yet, and a contested one
// names no single repository, so both are preserved as they are rather than
// repointed at a guess.
func (s *Store) MigrateRepoIDs(byLegacy map[string]string) (bool, error) {
	if len(byLegacy) == 0 {
		return false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.ensureLoaded(); err != nil {
		return false, fmt.Errorf(errLoadingStoreFmt, err)
	}

	changed := false
	for i := range s.items {
		current, ok := byLegacy[s.items[i].RepoID]
		if !ok {
			continue
		}
		s.items[i].RepoID = current
		changed = true
	}
	if !changed {
		return false, nil
	}
	return true, s.save()
}

// UnreadCount returns the number of unread notifications.
func (s *Store) UnreadCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Silently ignore load errors; return 0 on failure.
	if s.ensureLoadedRead() != nil {
		return 0
	}

	count := 0
	for i := range s.items {
		if !s.items[i].Read {
			count++
		}
	}
	return count
}

// GetSince returns all notifications newer than the notification with the
// given ID. If the ID is not found, all notifications are returned as a
// graceful fallback for WebSocket reconnection catch-up.
func (s *Store) GetSince(id string) ([]Notification, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if err := s.ensureLoadedRead(); err != nil {
		return nil, fmt.Errorf(errLoadingStoreFmt, err)
	}

	idx := s.findByID(id)
	if idx < 0 {
		// ID not found — return all, newest first.
		return s.reversed(), nil
	}

	// Return items after idx, newest first.
	after := make([]Notification, 0, len(s.items)-idx-1)
	for i := len(s.items) - 1; i > idx; i-- {
		after = append(after, s.items[i])
	}
	return after, nil
}

// findByID returns the index of the notification with the given ID, or -1.
func (s *Store) findByID(id string) int {
	for i, n := range s.items {
		if n.ID == id {
			return i
		}
	}
	return -1
}

// reversed returns a copy of items in newest-first order.
func (s *Store) reversed() []Notification {
	out := make([]Notification, len(s.items))
	for i, n := range s.items {
		out[len(s.items)-1-i] = n
	}
	return out
}

// SubscribeToBus subscribes to all events on the bus and adds them to the
// store. Silent notifications are internal signals and are not persisted;
// transient ones (digest roll-ups) summarise notifications that are already
// stored, so persisting them too would double-count.
// It returns the unsubscribe function.
func (s *Store) SubscribeToBus(bus *EventBus) func() {
	return bus.Subscribe(SubscribeFilter{}, func(e Event) {
		if e.Notification.Silent || e.Notification.Transient {
			return
		}
		_ = s.Add(e.Notification)
	})
}

// --- persistence helpers ---

// ensureLoaded loads from disk if not yet loaded (write path).
func (s *Store) ensureLoaded() error {
	if s.loaded {
		return nil
	}
	return s.load()
}

// ensureLoadedRead loads from disk if not yet loaded (read path).
// It must be called under at least an RLock. Because load mutates state,
// it upgrades to a write lock internally when needed.
func (s *Store) ensureLoadedRead() error {
	if s.loaded {
		return nil
	}
	// Upgrade: release RLock, take Lock, load, downgrade back.
	s.mu.RUnlock()
	s.mu.Lock()
	err := s.ensureLoaded()
	s.mu.Unlock()
	s.mu.RLock()
	return err
}

// load reads notifications from the JSON file on disk.
func (s *Store) load() error {
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		s.items = nil
		s.loaded = true
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading %s: %w", s.path, err)
	}

	var items []Notification
	if err := json.Unmarshal(data, &items); err != nil {
		return fmt.Errorf("parsing %s: %w", s.path, err)
	}
	s.items = items
	s.loaded = true
	return nil
}

// save writes the current items to disk atomically.
func (s *Store) save() error {
	data, err := json.MarshalIndent(s.items, "", "  ")
	if err != nil {
		return fmt.Errorf("marshalling notifications: %w", err)
	}

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating directory %s: %w", dir, err)
	}

	return atomicWrite(s.path, data)
}

// atomicWrite writes data to a temp file in the same directory as path,
// then renames it into place.
func atomicWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".notifications-*.tmp")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	tmpPath := f.Name()

	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("writing temp file: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("closing temp file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("renaming temp file: %w", err)
	}
	return nil
}

// pruneItems removes items older than maxAge and trims to maxItems.
func (s *Store) pruneItems() {
	cutoff := time.Now().Add(-s.maxAge)
	kept := make([]Notification, 0, len(s.items))
	for _, n := range s.items {
		if !n.Timestamp.Before(cutoff) {
			kept = append(kept, n)
		}
	}
	s.items = kept

	if len(s.items) > s.maxItems {
		s.items = s.items[len(s.items)-s.maxItems:]
	}
}

// makeIDSet builds a set from a slice of IDs for O(1) lookups.
func makeIDSet(ids []string) map[string]bool {
	m := make(map[string]bool, len(ids))
	for _, id := range ids {
		m[id] = true
	}
	return m
}
