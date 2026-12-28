package scheduler

import (
	"context"
	"slices"
	"testing"

	"udit.ca/arcanum/internal/refresh"
)

func TestDoRefreshCallsAfterSync(t *testing.T) {
	installSyncFakeRunner(t, &syncFakeRunner{canonicalDir: distinctCanonicalDir})
	s := New(nil, nil)
	s.repos = func() []string { return []string{"/repos/a", "/repos/frozen", "/repos/b"} }
	s.SetExcludeFunc(func(path string) bool { return path == "/repos/frozen" })
	var calls int
	var synced, failed []string
	s.SetAfterSync(func(_ context.Context, ok, notOK []string) { calls, synced, failed = calls+1, ok, notOK })

	s.doRefresh(t.Context())

	if calls != 1 || !slices.Equal(synced, []string{"/repos/a", "/repos/b"}) || len(failed) != 0 {
		t.Fatalf("calls %d, synced %v, failed %v", calls, synced, failed)
	}
}

func TestSplitSynced(t *testing.T) {
	summary := &refresh.Summary{Repos: []refresh.RepoResult{
		{Path: "/ok"}, {Path: "/broken", Error: "rebase conflicts"}, {Path: "/frozen"},
	}}
	tests := []struct {
		name     string
		excluded func(string) bool
		synced   []string
	}{
		{name: "nothing excluded", synced: []string{"/ok", "/frozen"}},
		{name: "one excluded", synced: []string{"/ok"},
			excluded: func(path string) bool { return path == "/frozen" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synced, failed := splitSynced(summary, tt.excluded)
			if !slices.Equal(synced, tt.synced) || !slices.Equal(failed, []string{"/broken"}) {
				t.Errorf("synced %v, failed %v", synced, failed)
			}
		})
	}
}
