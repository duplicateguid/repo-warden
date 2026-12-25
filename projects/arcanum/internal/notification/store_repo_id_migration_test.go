package notification

import (
	"path/filepath"
	"testing"
)

// RepoID is a navigation target, not display text, so a notification carrying
// a legacy ID is a dead link after the ID alphabet changes.
func TestStoreMigrateRepoIDs(t *testing.T) {
	tests := []struct {
		name     string
		mapping  map[string]string
		want     []string
		wantDone bool
	}{
		{
			name:     "rewrites mapped IDs and preserves the rest",
			mapping:  map[string]string{"legacy-a": "current-a"},
			want:     []string{"current-a", "contested", ""},
			wantDone: true,
		},
		{
			name:    "an empty mapping changes nothing",
			mapping: nil,
			want:    []string{"legacy-a", "contested", ""},
		},
		{
			name:    "an unmapped ID is preserved rather than dropped",
			mapping: map[string]string{"somebody-else": "current-x"},
			want:    []string{"legacy-a", "contested", ""},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewStore(t.TempDir())
			for _, id := range []string{"legacy-a", "contested", ""} {
				n := New(EventRefreshComplete, SeverityInfo, "n")
				n.RepoID = id
				if err := s.Add(n); err != nil {
					t.Fatal(err)
				}
			}

			changed, err := s.MigrateRepoIDs(tt.mapping)
			if err != nil {
				t.Fatal(err)
			}
			if changed != tt.wantDone {
				t.Errorf("changed = %v, want %v", changed, tt.wantDone)
			}

			// Reload from disk: the rewrite has to be durable, not in-memory.
			reloaded := NewStore(filepath.Dir(s.path))
			items, _, err := reloaded.List(ListFilter{Limit: 10})
			if err != nil {
				t.Fatal(err)
			}
			if len(items) != len(tt.want) {
				t.Fatalf("got %d notifications, want %d", len(items), len(tt.want))
			}
			// List is reverse chronological, so compare against the reverse.
			for i, id := range items {
				want := tt.want[len(tt.want)-1-i]
				if id.RepoID != want {
					t.Errorf("item %d RepoID = %q, want %q", i, id.RepoID, want)
				}
			}
		})
	}
}
