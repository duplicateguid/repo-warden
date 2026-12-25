package security

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// TestStoreScanResultRoundTrip exercises the Save/Delete/Get/GetSummary and
// fix-state persistence paths, including error branches, to raise coverage of
// the on-disk store.
func TestStoreScanResultRoundTrip(t *testing.T) {
	store := NewStoreWithDir(t.TempDir())
	res := &ScanResult{RepoID: "r1", RepoPath: t.TempDir(), Status: StatusComplete, ScannedAt: time.Now()}

	if err := store.Save(res); err != nil {
		t.Fatalf("Save() error: %v", err)
	}

	got, err := store.Get("r1")
	if err != nil {
		t.Fatalf("Get() error: %v", err)
	}
	if got == nil || got.RepoID != "r1" {
		t.Fatalf("Get() = %+v, want RepoID=r1", got)
	}

	summary, status, err := store.GetSummary("r1")
	if err != nil {
		t.Fatalf("GetSummary() error: %v", err)
	}
	if summary == nil || status == nil || *status != StatusComplete {
		t.Fatalf("GetSummary() = %v,%v; want non-nil summary and StatusComplete", summary, status)
	}

	// Missing repo → nil, nil for both Get and GetSummary.
	if g, err := store.Get("missing"); err != nil || g != nil {
		t.Fatalf("Get(missing) = %v,%v; want nil,nil", g, err)
	}
	if sm, st, err := store.GetSummary("missing"); err != nil || sm != nil || st != nil {
		t.Fatalf("GetSummary(missing) = %v,%v,%v; want all nil", sm, st, err)
	}

	if err := store.Delete("r1"); err != nil {
		t.Fatalf("Delete() error: %v", err)
	}
	// Deleting a non-existent result is a no-op (not an error).
	if err := store.Delete("r1"); err != nil {
		t.Fatalf("Delete(missing) error: %v", err)
	}
}

func TestStoreReadCorruptResult(t *testing.T) {
	dir := t.TempDir()
	store := NewStoreWithDir(dir)
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get("bad"); err == nil {
		t.Fatal("Get(corrupt) expected parse error, got nil")
	}
	if _, _, err := store.GetSummary("bad"); err == nil {
		t.Fatal("GetSummary(corrupt) expected parse error, got nil")
	}
}

func TestStoreFixStateLifecycle(t *testing.T) {
	store := NewStoreWithDir(t.TempDir())
	states := []*FixJobState{
		{RepoID: "a", Status: FixFailed},
		{RepoID: "b", Status: FixDone},
	}
	for _, st := range states {
		if err := store.SaveFixState(st); err != nil {
			t.Fatalf("SaveFixState(%s) error: %v", st.RepoID, err)
		}
	}

	listed, err := store.ListFixStates()
	if err != nil {
		t.Fatalf("ListFixStates() error: %v", err)
	}
	if len(listed) != 2 {
		t.Fatalf("ListFixStates() len = %d, want 2", len(listed))
	}

	if err := store.DeleteFixState("a"); err != nil {
		t.Fatalf("DeleteFixState() error: %v", err)
	}
	if err := store.DeleteFixState("a"); err != nil {
		t.Fatalf("DeleteFixState(missing) error: %v", err)
	}

	// A corrupt fix-state file is skipped by ListFixStates and errors on GetFixState.
	dir := t.TempDir()
	store2 := NewStoreWithDir(dir)
	if err := os.WriteFile(filepath.Join(dir, "fix-bad.json"), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := store2.ListFixStates(); err != nil || len(got) != 0 {
		t.Fatalf("ListFixStates(corrupt) = %v,%v; want empty,nil", got, err)
	}
	if _, err := store2.GetFixState("bad"); err == nil {
		t.Fatal("GetFixState(corrupt) expected parse error, got nil")
	}
}

// TestStoreSaveIntoReadOnlyDir covers the MkdirAll/write error branch of Save
// and SaveFixState when the parent directory is not writable.
func TestStoreSaveIntoReadOnlyDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix file permissions required")
	}
	parent := t.TempDir()
	roDir := filepath.Join(parent, "ro")
	if err := os.Mkdir(roDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(roDir, 0o755) })

	store := NewStoreWithDir(filepath.Join(roDir, "sub"))
	if store.Save(&ScanResult{RepoID: "x"}) == nil {
		t.Fatal("Save() into read-only parent expected error, got nil")
	}
	if store.SaveFixState(&FixJobState{RepoID: "x"}) == nil {
		t.Fatal("SaveFixState() into read-only parent expected error, got nil")
	}
}
