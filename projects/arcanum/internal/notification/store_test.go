package notification

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// helper to create a notification with a controlled timestamp.
func testNotification(eventType EventType, sev Severity, title string, ts time.Time) Notification {
	n := New(eventType, sev, title)
	n.Timestamp = ts
	return n
}

func TestStoreAddAndList(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	n := New(EventRefreshComplete, SeverityInfo, "refresh done")
	if err := s.Add(n); err != nil {
		t.Fatalf("Add: %v", err)
	}

	items, total, err := s.List(ListFilter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 1 {
		t.Errorf("total = %d, want 1", total)
	}
	if len(items) != 1 {
		t.Fatalf("len(items) = %d, want 1", len(items))
	}
	if items[0].ID != n.ID {
		t.Errorf("ID = %q, want %q", items[0].ID, n.ID)
	}
}

func TestStoreListNewestFirst(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	now := time.Now()
	n1 := testNotification(EventRefreshComplete, SeverityInfo, "first", now.Add(-2*time.Hour))
	n2 := testNotification(EventRefreshComplete, SeverityInfo, "second", now.Add(-1*time.Hour))
	n3 := testNotification(EventRefreshComplete, SeverityInfo, "third", now)

	for _, n := range []Notification{n1, n2, n3} {
		if err := s.Add(n); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}

	items, _, err := s.List(ListFilter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("len = %d, want 3", len(items))
	}
	if items[0].Title != "third" || items[1].Title != "second" || items[2].Title != "first" {
		t.Errorf("order = [%s, %s, %s], want [third, second, first]",
			items[0].Title, items[1].Title, items[2].Title)
	}
}

func TestStoreListFilters(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	now := time.Now()
	boolTrue := true
	boolFalse := false

	// Populate diverse notifications.
	n1 := testNotification(EventRefreshComplete, SeverityInfo, "refresh", now.Add(-3*time.Hour))
	n2 := testNotification(EventSecurityScanComplete, SeverityWarning, "scan", now.Add(-2*time.Hour))
	n3 := testNotification(EventCommandComplete, SeveritySuccess, "cmd", now.Add(-1*time.Hour))
	n4 := testNotification(EventRefreshError, SeverityError, "refresh-err", now)

	// Mark n1 as read.
	n1.Read = true

	for _, n := range []Notification{n1, n2, n3, n4} {
		if err := s.Add(n); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}

	tests := []struct {
		name      string
		filter    ListFilter
		wantCount int
		wantIDs   []string // expected IDs in order, empty to skip check
	}{
		{
			name:      "by category refresh",
			filter:    ListFilter{Category: CategoryRefresh},
			wantCount: 2,
			wantIDs:   []string{n4.ID, n1.ID},
		},
		{
			name:      "by event type",
			filter:    ListFilter{EventTypes: []EventType{EventSecurityScanComplete}},
			wantCount: 1,
			wantIDs:   []string{n2.ID},
		},
		{
			name:      "by read state true",
			filter:    ListFilter{ReadState: &boolTrue},
			wantCount: 1,
			wantIDs:   []string{n1.ID},
		},
		{
			name:      "by read state false",
			filter:    ListFilter{ReadState: &boolFalse},
			wantCount: 3,
		},
		{
			name:      "since 90 minutes ago",
			filter:    ListFilter{Since: now.Add(-90 * time.Minute)},
			wantCount: 2,
			wantIDs:   []string{n4.ID, n3.ID},
		},
		{
			name:      "limit",
			filter:    ListFilter{Limit: 2},
			wantCount: 4, // total is still 4
		},
		{
			name:      "offset",
			filter:    ListFilter{Offset: 2, Limit: 10},
			wantCount: 4,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items, total, err := s.List(tt.filter)
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			if total != tt.wantCount {
				t.Errorf("total = %d, want %d", total, tt.wantCount)
			}
			if len(tt.wantIDs) > 0 {
				if len(items) != len(tt.wantIDs) {
					t.Fatalf("len(items) = %d, want %d", len(items), len(tt.wantIDs))
				}
				for i, wantID := range tt.wantIDs {
					if items[i].ID != wantID {
						t.Errorf("items[%d].ID = %q, want %q", i, items[i].ID, wantID)
					}
				}
			}
		})
	}
}

func TestStoreListPagination(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	now := time.Now()
	for i := 0; i < 10; i++ {
		n := testNotification(EventSystemUpdate, SeverityInfo, "n", now.Add(time.Duration(i)*time.Minute))
		if err := s.Add(n); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}

	// Page 1: offset=0, limit=3
	items, total, err := s.List(ListFilter{Limit: 3, Offset: 0})
	if err != nil {
		t.Fatalf("List page 1: %v", err)
	}
	if total != 10 {
		t.Errorf("total = %d, want 10", total)
	}
	if len(items) != 3 {
		t.Errorf("page 1 len = %d, want 3", len(items))
	}

	// Page 4: offset=9, limit=3 → only 1 item
	items, _, err = s.List(ListFilter{Limit: 3, Offset: 9})
	if err != nil {
		t.Fatalf("List page 4: %v", err)
	}
	if len(items) != 1 {
		t.Errorf("page 4 len = %d, want 1", len(items))
	}

	// Offset beyond total
	items, _, err = s.List(ListFilter{Limit: 3, Offset: 20})
	if err != nil {
		t.Fatalf("List past end: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("past end len = %d, want 0", len(items))
	}
}

func TestStoreMarkRead(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	n1 := New(EventRefreshComplete, SeverityInfo, "a")
	n2 := New(EventRefreshComplete, SeverityInfo, "b")
	n3 := New(EventRefreshComplete, SeverityInfo, "c")

	for _, n := range []Notification{n1, n2, n3} {
		if err := s.Add(n); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}

	if err := s.MarkRead([]string{n1.ID, n3.ID}); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}

	boolTrue := true
	boolFalse := false

	read, _, err := s.List(ListFilter{ReadState: &boolTrue})
	if err != nil {
		t.Fatalf("List read: %v", err)
	}
	if len(read) != 2 {
		t.Errorf("read count = %d, want 2", len(read))
	}

	unread, _, err := s.List(ListFilter{ReadState: &boolFalse})
	if err != nil {
		t.Fatalf("List unread: %v", err)
	}
	if len(unread) != 1 {
		t.Errorf("unread count = %d, want 1", len(unread))
	}
	if len(unread) > 0 && unread[0].ID != n2.ID {
		t.Errorf("unread ID = %q, want %q", unread[0].ID, n2.ID)
	}
}

func TestStoreMarkAllRead(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	for i := 0; i < 5; i++ {
		if err := s.Add(New(EventSystemUpdate, SeverityInfo, "n")); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}

	if err := s.MarkAllRead(); err != nil {
		t.Fatalf("MarkAllRead: %v", err)
	}

	if c := s.UnreadCount(); c != 0 {
		t.Errorf("UnreadCount = %d, want 0", c)
	}
}

func TestStoreDelete(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	n1 := New(EventRefreshComplete, SeverityInfo, "a")
	n2 := New(EventRefreshComplete, SeverityInfo, "b")
	n3 := New(EventRefreshComplete, SeverityInfo, "c")

	for _, n := range []Notification{n1, n2, n3} {
		if err := s.Add(n); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}

	if err := s.Delete([]string{n2.ID}); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	items, total, err := s.List(ListFilter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 2 {
		t.Errorf("total = %d, want 2", total)
	}
	for _, it := range items {
		if it.ID == n2.ID {
			t.Error("deleted notification still present")
		}
	}
}

func TestStoreUnreadCount(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	if c := s.UnreadCount(); c != 0 {
		t.Errorf("empty store UnreadCount = %d, want 0", c)
	}

	for i := 0; i < 3; i++ {
		if err := s.Add(New(EventSystemUpdate, SeverityInfo, "n")); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}
	if c := s.UnreadCount(); c != 3 {
		t.Errorf("UnreadCount = %d, want 3", c)
	}
}

func TestStoreAutoMaxItems(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	s.maxItems = 5

	now := time.Now()
	for i := 0; i < 10; i++ {
		n := testNotification(EventSystemUpdate, SeverityInfo, "n", now.Add(time.Duration(i)*time.Second))
		if err := s.Add(n); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}

	items, total, err := s.List(ListFilter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 5 {
		t.Errorf("total = %d, want 5 (max items prune)", total)
	}
	// Newest should survive.
	if len(items) > 0 && items[0].Title != "n" {
		t.Error("unexpected title after prune")
	}
}

func TestStoreAutoMaxAge(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	s.maxAge = 1 * time.Hour

	now := time.Now()
	old := testNotification(EventRefreshComplete, SeverityInfo, "old", now.Add(-2*time.Hour))
	recent := testNotification(EventRefreshComplete, SeverityInfo, "recent", now)

	if err := s.Add(old); err != nil {
		t.Fatalf("Add old: %v", err)
	}
	// Adding recent triggers prune of old.
	if err := s.Add(recent); err != nil {
		t.Fatalf("Add recent: %v", err)
	}

	items, total, err := s.List(ListFilter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 1 {
		t.Errorf("total = %d, want 1 (age prune)", total)
	}
	if len(items) > 0 && items[0].Title != "recent" {
		t.Errorf("title = %q, want 'recent'", items[0].Title)
	}
}

func TestStoreGetSince(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	now := time.Now()
	n1 := testNotification(EventRefreshComplete, SeverityInfo, "first", now.Add(-3*time.Hour))
	n2 := testNotification(EventRefreshComplete, SeverityInfo, "second", now.Add(-2*time.Hour))
	n3 := testNotification(EventRefreshComplete, SeverityInfo, "third", now.Add(-1*time.Hour))

	for _, n := range []Notification{n1, n2, n3} {
		if err := s.Add(n); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}

	items, err := s.GetSince(n1.ID)
	if err != nil {
		t.Fatalf("GetSince: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("len = %d, want 2", len(items))
	}
	// Newest first.
	if items[0].ID != n3.ID {
		t.Errorf("items[0].ID = %q, want %q", items[0].ID, n3.ID)
	}
	if items[1].ID != n2.ID {
		t.Errorf("items[1].ID = %q, want %q", items[1].ID, n2.ID)
	}
}

func TestStoreGetSinceUnknownID(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	n := New(EventRefreshComplete, SeverityInfo, "only")
	if err := s.Add(n); err != nil {
		t.Fatalf("Add: %v", err)
	}

	items, err := s.GetSince("nonexistent-id")
	if err != nil {
		t.Fatalf("GetSince: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("len = %d, want 1 (all returned on unknown ID)", len(items))
	}
	if items[0].ID != n.ID {
		t.Errorf("ID = %q, want %q", items[0].ID, n.ID)
	}
}

func TestStorePersistence(t *testing.T) {
	dir := t.TempDir()

	// Add via first store instance.
	s1 := NewStore(dir)
	n := New(EventSecurityScanComplete, SeverityWarning, "persisted")
	if err := s1.Add(n); err != nil {
		t.Fatalf("Add: %v", err)
	}

	// Load via second store instance.
	s2 := NewStore(dir)
	items, total, err := s2.List(ListFilter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 1 {
		t.Errorf("total = %d, want 1", total)
	}
	if len(items) != 1 {
		t.Fatalf("len = %d, want 1", len(items))
	}
	if items[0].ID != n.ID {
		t.Errorf("ID = %q, want %q", items[0].ID, n.ID)
	}
	if items[0].Title != "persisted" {
		t.Errorf("Title = %q, want 'persisted'", items[0].Title)
	}
}

func TestStoreConcurrency(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	var wg sync.WaitGroup
	const goroutines = 10
	const opsPerGoroutine = 20

	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < opsPerGoroutine; i++ {
				n := New(EventSystemUpdate, SeverityInfo, "concurrent")
				if err := s.Add(n); err != nil {
					t.Errorf("Add: %v", err)
				}
				_, _, err := s.List(ListFilter{})
				if err != nil {
					t.Errorf("List: %v", err)
				}
				if err := s.MarkRead([]string{n.ID}); err != nil {
					t.Errorf("MarkRead: %v", err)
				}
			}
		}()
	}
	wg.Wait()

	items, _, err := s.List(ListFilter{})
	if err != nil {
		t.Fatalf("List after concurrent ops: %v", err)
	}
	if len(items) == 0 {
		t.Error("expected items after concurrent ops")
	}
}

func TestStoreEmptyListReturnsEmptySlice(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	items, total, err := s.List(ListFilter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 0 {
		t.Errorf("total = %d, want 0", total)
	}
	if items == nil {
		t.Error("items is nil, want empty slice")
	}
	if len(items) != 0 {
		t.Errorf("len = %d, want 0", len(items))
	}
}

func TestStoreSubscribeToBus(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	bus := NewEventBus()

	unsub := s.SubscribeToBus(bus)
	defer unsub()

	n := New(EventSystemUpdate, SeverityInfo, "update available")
	bus.Publish(Event{Notification: n})

	// Wait for async delivery.
	time.Sleep(300 * time.Millisecond)

	items, total, err := s.List(ListFilter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 1 {
		t.Errorf("total = %d, want 1", total)
	}
	if len(items) != 1 {
		t.Fatalf("len = %d, want 1", len(items))
	}
	if items[0].ID != n.ID {
		t.Errorf("ID = %q, want %q", items[0].ID, n.ID)
	}
}

func TestStoreSubscribeToBusSkipsSilent(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	bus := NewEventBus()

	unsub := s.SubscribeToBus(bus)
	defer unsub()

	// A silent signal must not be persisted...
	silent := New(EventPRRefreshComplete, SeverityInfo, "pr refreshed", AsSilent())
	bus.Publish(Event{Notification: silent})
	// ...while a normal notification still is.
	normal := New(EventRefreshComplete, SeverityInfo, "refresh done")
	bus.Publish(Event{Notification: normal})

	// Wait for async delivery.
	time.Sleep(300 * time.Millisecond)

	items, total, err := s.List(ListFilter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 1 {
		t.Fatalf("total = %d, want 1 (silent must be skipped)", total)
	}
	if items[0].ID != normal.ID {
		t.Errorf("persisted ID = %q, want %q", items[0].ID, normal.ID)
	}
}

func TestStoreMarkReadIdempotent(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	n := New(EventRefreshComplete, SeverityInfo, "x")
	if err := s.Add(n); err != nil {
		t.Fatalf("Add: %v", err)
	}

	// Mark read twice — should not error.
	if err := s.MarkRead([]string{n.ID}); err != nil {
		t.Fatalf("MarkRead 1: %v", err)
	}
	if err := s.MarkRead([]string{n.ID}); err != nil {
		t.Fatalf("MarkRead 2: %v", err)
	}
	if c := s.UnreadCount(); c != 0 {
		t.Errorf("UnreadCount = %d, want 0", c)
	}
}

func TestStoreMarkAllReadEmpty(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	// Should not error on empty store.
	if err := s.MarkAllRead(); err != nil {
		t.Fatalf("MarkAllRead on empty: %v", err)
	}
}

func TestStoreDeleteNonexistent(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	n := New(EventRefreshComplete, SeverityInfo, "x")
	if err := s.Add(n); err != nil {
		t.Fatalf("Add: %v", err)
	}

	if err := s.Delete([]string{"no-such-id"}); err != nil {
		t.Fatalf("Delete nonexistent: %v", err)
	}

	_, total, err := s.List(ListFilter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 1 {
		t.Errorf("total = %d, want 1", total)
	}
}

func TestStoreLoadCorruptedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notifications.json")
	if err := os.WriteFile(path, []byte("not json"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	s := NewStore(dir)
	_, _, err := s.List(ListFilter{})
	if err == nil {
		t.Fatal("expected error for corrupted file, got nil")
	}
}

func TestStoreGetSinceLastItem(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	n := New(EventRefreshComplete, SeverityInfo, "only")
	if err := s.Add(n); err != nil {
		t.Fatalf("Add: %v", err)
	}

	// GetSince the last (and only) item → nothing newer.
	items, err := s.GetSince(n.ID)
	if err != nil {
		t.Fatalf("GetSince: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("len = %d, want 0 (nothing after last item)", len(items))
	}
}

func TestStoreDefaultLimit(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	now := time.Now()
	for i := 0; i < 60; i++ {
		n := testNotification(EventSystemUpdate, SeverityInfo, "n", now.Add(time.Duration(i)*time.Second))
		if err := s.Add(n); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}

	items, total, err := s.List(ListFilter{}) // Limit=0 → default 50
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 60 {
		t.Errorf("total = %d, want 60", total)
	}
	if len(items) != defaultLimit {
		t.Errorf("len = %d, want %d (default limit)", len(items), defaultLimit)
	}
}

func TestStoreFilePersistsAfterDelete(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	n1 := New(EventRefreshComplete, SeverityInfo, "a")
	n2 := New(EventRefreshComplete, SeverityInfo, "b")
	for _, n := range []Notification{n1, n2} {
		if err := s.Add(n); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}

	if err := s.Delete([]string{n1.ID}); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	// Reload from disk.
	s2 := NewStore(dir)
	items, total, err := s2.List(ListFilter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 1 {
		t.Errorf("total after reload = %d, want 1", total)
	}
	if len(items) != 1 {
		t.Fatalf("len = %d, want 1", len(items))
	}
	if items[0].ID != n2.ID {
		t.Errorf("surviving ID = %q, want %q", items[0].ID, n2.ID)
	}
}

func TestStoreMultipleEventTypeFilter(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	n1 := New(EventRefreshComplete, SeverityInfo, "refresh")
	n2 := New(EventSecurityScanComplete, SeverityWarning, "scan")
	n3 := New(EventCommandComplete, SeverityInfo, "cmd")

	for _, n := range []Notification{n1, n2, n3} {
		if err := s.Add(n); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}

	items, total, err := s.List(ListFilter{
		EventTypes: []EventType{EventRefreshComplete, EventCommandComplete},
	})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 2 {
		t.Errorf("total = %d, want 2", total)
	}
	if len(items) != 2 {
		t.Fatalf("len = %d, want 2", len(items))
	}
}

// TestStoreAddIgnoresPreferences confirms that Store.Add persists all
// notifications regardless of severity. Preference filtering is handled by
// the frontend display layer, not by the persistence layer.
func TestStoreAddIgnoresPreferences(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	severities := []struct {
		sev   Severity
		label string
	}{
		{SeverityInfo, "info"},
		{SeveritySuccess, "success"},
		{SeverityWarning, "warning"},
		{SeverityError, "error"},
	}

	for _, tc := range severities {
		n := New(EventRefreshComplete, tc.sev, tc.label+" event")
		if err := s.Add(n); err != nil {
			t.Fatalf("Add(%s): %v", tc.label, err)
		}
	}

	items, total, err := s.List(ListFilter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != len(severities) {
		t.Errorf("total = %d, want %d (all severities stored)", total, len(severities))
	}
	if len(items) != len(severities) {
		t.Errorf("len = %d, want %d", len(items), len(severities))
	}
}
func TestStorePersistenceErrorBranches(t *testing.T) {
	t.Run("save mkdirall error", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "not-dir")
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		s := &Store{path: filepath.Join(path, "notifications.json"), loaded: true}
		if s.Add(New(EventSystemUpdate, SeverityInfo, "title")) == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("atomic write create temp error", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing", "notifications.json")
		if atomicWrite(path, []byte("[]")) == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("atomic write rename error", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "target")
		if err := os.MkdirAll(filepath.Join(target, "child"), 0o755); err != nil {
			t.Fatal(err)
		}
		if atomicWrite(target, []byte("[]")) == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func TestStoreLoadErrorsOnOperations(t *testing.T) {
	tests := []struct {
		name string
		run  func(*Store) error
	}{
		{name: "add", run: func(s *Store) error { return s.Add(New(EventSystemUpdate, SeverityInfo, "n")) }},
		{name: "mark read", run: func(s *Store) error { return s.MarkRead([]string{"id"}) }},
		{name: "mark all read", run: func(s *Store) error { return s.MarkAllRead() }},
		{name: "delete", run: func(s *Store) error { return s.Delete([]string{"id"}) }},
		{name: "get since", run: func(s *Store) error {
			_, err := s.GetSince("id")
			return err
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "notifications.json"), []byte("{"), 0o600); err != nil {
				t.Fatal(err)
			}
			if tc.run(NewStore(dir)) == nil {
				t.Fatal("expected error, got nil")
			}
		})
	}

	t.Run("unread count returns zero on load error", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "notifications.json"), []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := NewStore(dir).UnreadCount(); got != 0 {
			t.Fatalf("UnreadCount() = %d, want 0", got)
		}
	})
}
