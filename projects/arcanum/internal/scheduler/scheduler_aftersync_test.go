package scheduler

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/refresh"
)

func TestDoRefreshCallsAfterSync(t *testing.T) {
	installSyncFakeRunner(t, &syncFakeRunner{canonicalDir: distinctCanonicalDir})
	s := New(nil, nil)
	s.repos = func() []string { return []string{"/repos/a", "/repos/frozen", "/repos/b"} }
	s.SetExcludeFunc(func(path string) bool { return path == "/repos/frozen" })
	var got []Synced
	s.SetAfterSync(func(_ context.Context, synced Synced) { got = append(got, synced) })

	s.doRefresh(t.Context())

	both := []string{"/repos/a", "/repos/b"}
	if want := []Synced{{OK: both, Changed: both}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after-sync calls = %+v, want %+v", got, want)
	}
}

func TestSplitSynced(t *testing.T) {
	of := func(path, status string, changed bool) refresh.SyncedRepo {
		return refresh.SyncedRepo{Path: path, Result: &git.SyncResult{Status: status, Changed: changed}}
	}
	got := splitSynced([]refresh.SyncedRepo{
		of("/updated", git.SyncStatusSynced, true),
		of("/current", git.SyncStatusUnchanged, false),
		of("/skipped", git.SyncStatusSkipped, false),
		of("/conflict", git.SyncStatusFailed, false),
		of("/moved, then failed", git.SyncStatusFailed, true),
		of("/in a stash", git.SyncStatusUnrestored, true),
		{Path: "/broken", Err: errors.New("no remote")},
		{Path: "/frozen", Result: &git.SyncResult{Status: git.SyncStatusSkipped}, Excluded: true},
		{Path: "/busy", Result: &git.SyncResult{Status: git.SyncStatusSkipped, Busy: true}},
	})
	want := Synced{
		OK:      []string{"/updated", "/current", "/skipped"},
		Failed:  []string{"/conflict", "/moved, then failed", "/in a stash", "/broken"},
		Changed: []string{"/updated", "/moved, then failed", "/in a stash"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("splitSynced() = %+v, want %+v", got, want)
	}
}
