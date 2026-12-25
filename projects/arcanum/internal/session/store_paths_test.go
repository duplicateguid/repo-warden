package session

import (
	"path/filepath"
	"testing"
)

func TestNewStoreUsesConfigDir(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)

	store := NewStore(1)
	want := filepath.Join(base, "arcanum", "sessions")
	if store.dir != want {
		t.Fatalf("NewStore().dir = %q, want %q", store.dir, want)
	}
	if store.maxSizeMB != 1 {
		t.Fatalf("NewStore().maxSizeMB = %v, want 1", store.maxSizeMB)
	}
}

func TestRecentWithLargeLimitKeepsAllEntries(t *testing.T) {
	store := NewStoreWithDir(t.TempDir(), 1)
	sess := &RepoSession{RepoID: "repo", Entries: []SessionEntry{{ID: "one"}}}
	if err := store.Save("repo", sess); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	got, err := store.Recent("repo", 10)
	if err != nil {
		t.Fatalf("Recent() error = %v", err)
	}
	if len(got.Entries) != 1 {
		t.Fatalf("Recent() entries = %d, want 1", len(got.Entries))
	}
}
