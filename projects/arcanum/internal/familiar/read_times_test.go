package familiar

import (
	"errors"
	"testing"
	"time"
)

type errSource struct{ err error }

func (s *errSource) Sessions() (Snapshot, error) { return Snapshot{}, s.err }

func TestCacheOldestRead(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	now := base
	cache := NewCache()
	cache.now = func() time.Time { return now }
	for i, path := range []string{"/b", "/a", "/c"} {
		now = base.Add(time.Duration(i) * time.Minute)
		cache.Store(path, cache.Ticket(), RepoState{})
	}
	tests := []struct {
		name   string
		paths  []string
		want   time.Time
		wantOK bool
	}{
		{"oldest of several", []string{"/c", "/a", "/b"}, base, true},
		{"only those asked", []string{"/c", "/a"}, base.Add(time.Minute), true},
		{"unstored skipped", []string{"/x", "/c"}, base.Add(2 * time.Minute), true},
		{"none stored", []string{"/x"}, time.Time{}, false},
		{"no paths", nil, time.Time{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, ok := cache.OldestRead(tt.paths); !got.Equal(tt.want) || ok != tt.wantOK {
				t.Errorf("OldestRead = %v, %v, want %v, %v", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestWatcherCheckedAt(t *testing.T) {
	first := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	second := first.Add(time.Minute)
	now := first
	source := &errSource{err: errors.New("unreadable")}
	w := NewWatcher(source, WatcherOptions{
		Repos:      func() []Repo { return nil },
		StaleAfter: func() time.Duration { return time.Hour },
		Now:        func() time.Time { return now },
	})
	if err := w.Poll(); err == nil {
		t.Error("Poll must return the read error")
	}
	if at, ok := w.CheckedAt(); ok {
		t.Errorf("checked at %v after a failed read", at)
	}

	source.err = nil
	if err := w.Poll(); err != nil {
		t.Fatal(err)
	}
	if at, ok := w.CheckedAt(); !ok || !at.Equal(first) {
		t.Errorf("after Poll: %v, %v", at, ok)
	}

	now = second
	if _, err := w.Sessions(); err != nil {
		t.Fatal(err)
	}
	source.err, now = errors.New("unreadable"), second.Add(time.Minute)
	if _, err := w.Sessions(); err == nil {
		t.Fatal("want the read error")
	}
	if at, ok := w.CheckedAt(); !ok || !at.Equal(second) {
		t.Errorf("after a failed read: %v, %v, want %v", at, ok, second)
	}
}
