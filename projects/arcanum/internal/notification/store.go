package notification

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"udit.ca/arcanum/internal/atomicfile"
)

const (
	defaultMaxItems = 500
	defaultMaxAge   = 30 * 24 * time.Hour // 30 days
	defaultLimit    = 50
	storeFilePerm   = 0o600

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
	logf     func(format string, args ...any)
	now      func() time.Time
	// addFailureLogged is set once a failed Add from the bus has been logged,
	// and cleared by the next save that succeeds.
	addFailureLogged bool
}

// NewStore creates a Store that persists notifications to a JSON file
// inside configDir.
func NewStore(configDir string) *Store {
	return &Store{
		path:     filepath.Join(configDir, "notifications.json"),
		maxItems: defaultMaxItems,
		maxAge:   defaultMaxAge,
		logf:     log.Printf,
		now:      time.Now,
	}
}

// SetLogger sends the store's log lines, one per call, to logf instead of the
// standard logger. Call it before the store is used.
func (s *Store) SetLogger(logf func(format string, args ...any)) {
	s.logf = logf
}

// Add appends a notification, prunes stale entries, and persists to disk.
func (s *Store) Add(n Notification) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.addLocked(n)
}

// addLocked is Add for a caller that holds the write lock.
func (s *Store) addLocked(n Notification) error {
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
		s.addFromBus(e.Notification)
	})
}

// addFromBus adds a notification that nobody is waiting for. A failure is logged
// once, and again only after a save has succeeded in between.
func (s *Store) addFromBus(n Notification) {
	s.mu.Lock()
	defer s.mu.Unlock()

	err := s.addLocked(n)
	if err == nil || s.addFailureLogged {
		return
	}
	s.addFailureLogged = true
	s.logf("notifications are not being saved: %v", err)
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

// load reads notifications from the JSON file on disk. A file that cannot be
// parsed is moved aside and the store starts empty.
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
		return s.discardCorrupt(fmt.Errorf("parsing %s: %w", s.path, err))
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

	if err := atomicfile.Write(s.path, data, storeFilePerm); err != nil {
		return fmt.Errorf("writing notifications: %w", err)
	}
	s.addFailureLogged = false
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
