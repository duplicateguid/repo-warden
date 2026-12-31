package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func tempStore(t *testing.T, maxMB float64) *Store {
	t.Helper()
	dir := t.TempDir()
	return NewStoreWithDir(dir, maxMB)
}

func makeEntry(id, cmd string, lines int) SessionEntry {
	output := make([]OutputLine, lines)
	for i := range output {
		output[i] = OutputLine{Text: "line " + cmd, Stream: "stdout"}
	}
	return SessionEntry{
		ID:        id,
		Timestamp: time.Now(),
		Tab:       "terminal",
		Command:   cmd,
		Output:    output,
		ExitCode:  0,
		Duration:  "1.0s",
		Source:    "manual",
	}
}

func TestLoadEmpty(t *testing.T) {
	s := tempStore(t, 2.0)
	sess, err := s.Load("nonexistent")
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}
	if len(sess.Entries) != 0 {
		t.Fatalf("expected 0 entries, got %d", len(sess.Entries))
	}
	if sess.RepoID != "nonexistent" {
		t.Fatalf("expected repoID 'nonexistent', got %q", sess.RepoID)
	}
}

func TestAppendAndLoad(t *testing.T) {
	s := tempStore(t, 2.0)
	repoID := "test-repo"

	if err := s.Append(repoID, "/home/user/repo", makeEntry("e1", "git status", 3)); err != nil {
		t.Fatalf("Append error: %v", err)
	}
	if err := s.Append(repoID, "/home/user/repo", makeEntry("e2", "git log", 5)); err != nil {
		t.Fatalf("Append error: %v", err)
	}

	sess, err := s.Load(repoID)
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}
	if len(sess.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(sess.Entries))
	}
	if sess.Entries[0].Command != "git status" {
		t.Fatalf("expected first command 'git status', got %q", sess.Entries[0].Command)
	}
}

func TestRecent(t *testing.T) {
	s := tempStore(t, 2.0)
	repoID := "test-repo"

	for i := 0; i < 10; i++ {
		if err := s.Append(repoID, "/home/user/repo", makeEntry("e"+string(rune('0'+i)), "cmd"+string(rune('0'+i)), 2)); err != nil {
			t.Fatalf("Append error: %v", err)
		}
	}

	sess, err := s.Recent(repoID, 3)
	if err != nil {
		t.Fatalf("Recent error: %v", err)
	}
	if len(sess.Entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(sess.Entries))
	}
}

func TestDelete(t *testing.T) {
	s := tempStore(t, 2.0)
	repoID := "test-repo"

	if err := s.Append(repoID, "/home/user/repo", makeEntry("e1", "git status", 3)); err != nil {
		t.Fatalf("Append error: %v", err)
	}

	if err := s.Delete(repoID); err != nil {
		t.Fatalf("Delete error: %v", err)
	}

	sess, err := s.Load(repoID)
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}
	if len(sess.Entries) != 0 {
		t.Fatalf("expected 0 entries after delete, got %d", len(sess.Entries))
	}
}

func TestDeleteNonexistent(t *testing.T) {
	s := tempStore(t, 2.0)
	if err := s.Delete("does-not-exist"); err != nil {
		t.Fatalf("Delete nonexistent should not error, got: %v", err)
	}
}

func TestDisabledPersistence(t *testing.T) {
	s := tempStore(t, 0)

	if err := s.Append("repo", "/home/user/repo", makeEntry("e1", "cmd", 5)); err != nil {
		t.Fatalf("Append with disabled persistence should not error: %v", err)
	}

	// No file should be written
	entries, _ := os.ReadDir(s.dir)
	if len(entries) != 0 {
		t.Fatalf("expected no files when persistence disabled, got %d", len(entries))
	}
}

func TestAtomicWrite(t *testing.T) {
	s := tempStore(t, 2.0)
	repoID := "atomic-test"

	if err := s.Append(repoID, "/home/user/repo", makeEntry("e1", "cmd", 3)); err != nil {
		t.Fatalf("Append error: %v", err)
	}

	// Verify no .tmp files remain
	matches, _ := filepath.Glob(filepath.Join(s.dir, "*.tmp"))
	if len(matches) > 0 {
		t.Fatalf("expected no .tmp files, found: %v", matches)
	}
}

func TestTrimPhase1Compaction(t *testing.T) {
	// Use a limit that fits ~6 full entries so compaction is triggered for older ones.
	// Each entry is ~839 bytes; 6 full entries + base ≈ 5234 bytes ≈ 0.005 MB.
	// With 10 entries (~8590 bytes), the oldest should get compacted while protected
	// (last 5) remain intact.
	s := tempStore(t, 0.007) // ~7 KB — room for 5 protected + some compacted

	repoID := "trim-test"
	// Add more entries than fit in 1 KB
	for i := 0; i < 10; i++ {
		entry := makeEntry("e"+string(rune('a'+i)), "command-"+string(rune('a'+i)), 20)
		if err := s.Append(repoID, "/home/user/repo", entry); err != nil {
			t.Fatalf("Append error: %v", err)
		}
	}

	sess, err := s.Load(repoID)
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}

	// Some entries should be compacted
	hasCompacted := false
	for _, e := range sess.Entries {
		if e.Trimmed {
			hasCompacted = true
			if len(e.Output) != 1 || e.Output[0].Stream != "trimmed" {
				t.Fatalf("compacted entry should have single trimmed output line")
			}
			if !strings.Contains(e.Output[0].Text, "output trimmed") {
				t.Fatalf("compacted output should contain 'output trimmed', got: %q", e.Output[0].Text)
			}
		}
	}
	if !hasCompacted {
		t.Fatal("expected at least one compacted entry after trim")
	}

	// Last protectedCount entries should not be compacted
	start := len(sess.Entries) - protectedCount
	if start < 0 {
		start = 0
	}
	for _, e := range sess.Entries[start:] {
		if e.Trimmed {
			t.Fatal("protected (last 5) entries should not be compacted")
		}
	}
}

func TestTrimPhase2Drop(t *testing.T) {
	// Extremely tiny limit to force both compaction and dropping
	s := tempStore(t, 0.0005) // ~500 bytes

	repoID := "drop-test"
	for i := 0; i < 20; i++ {
		entry := makeEntry("e"+string(rune(i)), "command", 10)
		if err := s.Append(repoID, "/home/user/repo", entry); err != nil {
			t.Fatalf("Append error: %v", err)
		}
	}

	sess, err := s.Load(repoID)
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}

	// Should have fewer than 20 entries (some dropped)
	if len(sess.Entries) >= 20 {
		t.Fatalf("expected entries to be trimmed below 20, got %d", len(sess.Entries))
	}

	// Last entries should still exist
	if len(sess.Entries) == 0 {
		t.Fatal("all entries were dropped — protected window should prevent this")
	}
}

func TestSaveMetadata(t *testing.T) {
	s := tempStore(t, 2.0)
	repoID := "meta-test"

	sess := &RepoSession{
		RepoID:    repoID,
		RepoPath:  "/home/user/project",
		ActiveTab: "golem",
		ScrollPos: 42,
		UpdatedAt: time.Now(),
	}
	if err := s.Save(repoID, sess); err != nil {
		t.Fatalf("Save error: %v", err)
	}

	loaded, err := s.Load(repoID)
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}
	if loaded.ActiveTab != "golem" {
		t.Fatalf("expected ActiveTab 'golem', got %q", loaded.ActiveTab)
	}
	if loaded.ScrollPos != 42 {
		t.Fatalf("expected ScrollPos 42, got %d", loaded.ScrollPos)
	}
}

func TestEstimateSize(t *testing.T) {
	sess := &RepoSession{
		RepoID: "test",
		Entries: []SessionEntry{
			makeEntry("e1", "git status", 5),
		},
	}
	size := estimateSize(sess)
	if size <= 0 {
		t.Fatalf("estimateSize should be positive, got %d", size)
	}
}

// Append must record the repository path, not just the ID, so that a session
// file says which repository it belongs to.
func TestAppendRecordsTheRepoPath(t *testing.T) {
	dir := t.TempDir()
	s := NewStoreWithDir(dir, 1)

	if err := s.Append("repo-id", "/home/user/repo", SessionEntry{Command: "echo hi"}); err != nil {
		t.Fatal(err)
	}
	sess, err := s.Load("repo-id")
	if err != nil {
		t.Fatal(err)
	}
	if sess.RepoPath != "/home/user/repo" || sess.RepoID != "repo-id" {
		t.Errorf("session = {id:%q path:%q}, want both recorded", sess.RepoID, sess.RepoPath)
	}

	// A session written before the field existed is stamped on its next use.
	if err := os.WriteFile(filepath.Join(dir, "old.json"),
		[]byte(`{"repo_id":"old","entries":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Append("old", "/home/user/old", SessionEntry{Command: "x"}); err != nil {
		t.Fatal(err)
	}
	if sess, err := s.Load("old"); err != nil {
		t.Fatal(err)
	} else if sess.RepoPath != "/home/user/old" {
		t.Errorf("RepoPath = %q, want the existing session stamped on append", sess.RepoPath)
	}
}

func TestLoadKeepsUnknownTab(t *testing.T) {
	s := tempStore(t, 2.0)
	const repoID, tab = "unknown-tab-test", "retired-tab"
	entry := SessionEntry{ID: "e1", Tab: tab}
	if err := s.Save(repoID, &RepoSession{RepoID: repoID, ActiveTab: tab, Entries: []SessionEntry{entry}}); err != nil {
		t.Fatalf("Save error: %v", err)
	}

	loaded, err := s.Load(repoID)
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}
	if loaded.ActiveTab != tab || loaded.Entries[0].Tab != tab {
		t.Errorf("got active=%q tab=%q, want %q kept as saved", loaded.ActiveTab, loaded.Entries[0].Tab, tab)
	}
}

// Files saved before this hold null for a command that printed nothing.
func TestLoadGivesNullOutputAnEmptyList(t *testing.T) {
	tests := []struct{ name, entry string }{
		{name: "null", entry: `{"id":"e1","output":null}`},
		{name: "left out", entry: `{"id":"e1"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := tempStore(t, 2.0)
			data := []byte(`{"repo_id":"r","entries":[` + tt.entry + `]}`)
			if err := os.WriteFile(filepath.Join(s.dir, "r.json"), data, 0o644); err != nil {
				t.Fatal(err)
			}
			sess, err := s.Load("r")
			if err != nil {
				t.Fatal(err)
			}
			if len(sess.Entries) != 1 || sess.Entries[0].Output == nil {
				t.Errorf("entries = %+v, want one with an empty output", sess.Entries)
			}
		})
	}
}

func TestLoadReturnsParseError(t *testing.T) {
	s := tempStore(t, 2.0)
	if err := os.WriteFile(filepath.Join(s.dir, "bad.json"), []byte("{"), 0o644); err != nil {
		t.Fatalf("WriteFile error: %v", err)
	}
	if _, err := s.Load("bad"); err == nil {
		t.Fatal("expected a parse error")
	}
}

func TestStore_SetMaxSizeMB(t *testing.T) {
	tests := []struct {
		name       string
		start, set float64
		want       int
	}{
		{"enables persistence", 0, 1, 1},
		{"zero disables persistence", 1, 0, 0},
		{"negative disables persistence", 1, -1, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := NewStoreWithDir(t.TempDir(), tc.start)
			store.SetMaxSizeMB(tc.set)

			const repoID = "repo"
			if err := store.Append(repoID, "/repo", SessionEntry{ID: "1"}); err != nil {
				t.Fatalf("Append: %v", err)
			}
			sess, err := store.Load(repoID)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if len(sess.Entries) != tc.want {
				t.Errorf("entries = %d, want %d", len(sess.Entries), tc.want)
			}
		})
	}
}

func TestAppendAddsAnEntryOnce(t *testing.T) {
	s := NewStoreWithDir(t.TempDir(), 1)
	for _, id := range []string{"a", "b", "a", "", ""} {
		if err := s.Append("repo", "/repo", SessionEntry{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	sess, err := s.Load("repo")
	if err != nil {
		t.Fatal(err)
	}
	if len(sess.Entries) != 4 {
		t.Errorf("entries = %+v, want a and b once, and both without an ID", sess.Entries)
	}
}

func TestOutputLimit(t *testing.T) {
	for maxSizeMB, want := range map[float64]int64{-1: 0, 0: 0, 0.000001: 1, 1: 209715, 2: 419430} {
		store := NewStoreWithDir(t.TempDir(), maxSizeMB)
		if got := store.OutputLimit(); got != want {
			t.Errorf("OutputLimit() with %v MB = %d, want %d", maxSizeMB, got, want)
		}
	}
}
