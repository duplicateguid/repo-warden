package syncstate

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/git"
)

const testID = "home-app"

// newStore returns a store in a temporary directory and what it logs.
func newStore(t *testing.T) (*Store, *[]string) {
	t.Helper()
	var logged []string
	store := NewStoreWithDir(filepath.Join(t.TempDir(), dirName))
	store.SetLogger(func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) })
	return store, &logged
}

func blocked(reason git.SyncBlockReason, detail string, files ...string) *git.SyncResult {
	return &git.SyncResult{Status: git.SyncStatusBlocked, Blocked: git.NewSyncBlock(reason, "work", detail, files)}
}

func TestRecordByStatus(t *testing.T) {
	tests := []struct {
		name     string
		result   git.SyncResult
		wantKept bool
	}{
		{name: "synced", result: git.SyncResult{Status: git.SyncStatusSynced}},
		{name: "unchanged", result: git.SyncResult{Status: git.SyncStatusUnchanged}},
		{name: "cleaned", result: git.SyncResult{Status: git.SyncStatusCleaned}},
		{name: "skipped", result: git.SyncResult{Status: git.SyncStatusSkipped}, wantKept: true},
		{name: "busy", result: git.SyncResult{Status: git.SyncStatusSkipped, Busy: true}, wantKept: true},
		{name: "failed", result: git.SyncResult{Status: git.SyncStatusFailed}, wantKept: true},
		{name: "blocked without saying why", result: git.SyncResult{Status: git.SyncStatusBlocked}, wantKept: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, logged := newStore(t)
			store.Record(testID, blocked(git.SyncBlockUncommitted, "why", "a"))
			if store.Record(testID, &tt.result) {
				t.Error("Record() = true, want the repository not to become blocked")
			}
			if got := store.Get(testID); (got != nil) != tt.wantKept {
				t.Errorf("record = %+v, want kept %v", got, tt.wantKept)
			}
			if len(*logged) != 0 {
				t.Errorf("logged %v", *logged)
			}
		})
	}
}

func TestRecordOfABlockedResult(t *testing.T) {
	tests := []struct {
		name       string
		before     git.SyncBlockReason
		found      git.SyncBlockReason
		wantReason git.SyncBlockReason
		wantDetail string
	}{
		{name: "partial then uncommitted", before: git.SyncBlockPartial, found: git.SyncBlockUncommitted, wantReason: git.SyncBlockPartial, wantDetail: "old"},
		{name: "partial then in the way", before: git.SyncBlockPartial, found: git.SyncBlockInTheWay, wantReason: git.SyncBlockInTheWay, wantDetail: "new"},
		{name: "uncommitted then hidden", before: git.SyncBlockUncommitted, found: git.SyncBlockHidden, wantReason: git.SyncBlockHidden, wantDetail: "new"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, _ := newStore(t)
			since := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			first := blocked(tt.before, "old", "a")
			first.Blocked.Since = since
			if !store.Record(testID, first) {
				t.Error("first Record() = false, want it to become blocked")
			}
			second := blocked(tt.found, "new", "b", "c")
			if store.Record(testID, second) {
				t.Error("second Record() = true, want it blocked already")
			}
			got := store.Get(testID)
			if got == nil {
				t.Fatal("no record")
			}
			if got.Reason != tt.wantReason || got.Detail != tt.wantDetail || !got.Since.Equal(since) ||
				!slices.Equal(got.Files, []string{"b", "c"}) || got.FileCount != 2 {
				t.Errorf("record = %+v", got)
			}
			if second.Blocked.Reason != got.Reason || !second.Blocked.Since.Equal(since) {
				t.Errorf("result = %+v, want what was recorded", second.Blocked)
			}
		})
	}
}

func TestRecordSetsSinceAndFiles(t *testing.T) {
	store, _ := newStore(t)
	start := time.Now()
	store.Record(testID, &git.SyncResult{Status: git.SyncStatusBlocked, Blocked: &git.SyncBlock{Reason: git.SyncBlockHidden}})
	got := store.Get(testID)
	if got == nil || got.Since.Before(start.Truncate(time.Second)) || got.Files == nil {
		t.Errorf("record = %+v", got)
	}
}

func TestCorruptRecord(t *testing.T) {
	store, logged := newStore(t)
	if err := os.MkdirAll(store.dir, dirPerm); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.dir, testID+fileExt), []byte("{"), filePerm); err != nil {
		t.Fatal(err)
	}
	if got := store.Get(testID); got != nil {
		t.Errorf("Get() = %+v, want none", got)
	}
	if len(*logged) != 1 {
		t.Errorf("logged %v, want one line", *logged)
	}
	if !store.Record(testID, blocked(git.SyncBlockUncommitted, "why", "a")) {
		t.Error("Record() over a corrupt file = false")
	}
	if store.Get(testID) == nil {
		t.Error("the corrupt file was not replaced")
	}
}

func TestReadRecordWithoutFiles(t *testing.T) {
	store, _ := newStore(t)
	if err := os.MkdirAll(store.dir, dirPerm); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.dir, testID+fileExt), []byte(`{"reason":"hidden"}`), filePerm); err != nil {
		t.Fatal(err)
	}
	if got := store.Get(testID); got == nil || got.Files == nil {
		t.Errorf("Get() = %+v, want an empty list of files", got)
	}
}

func TestStoreThatCannotBeWritten(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, filePerm); err != nil {
		t.Fatal(err)
	}
	store := NewStoreWithDir(filepath.Join(file, dirName))
	var logged []string
	store.SetLogger(func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) })
	for range 2 {
		if !store.Record(testID, blocked(git.SyncBlockUncommitted, "why", "a")) {
			t.Error("Record() = false, want the user told each time")
		}
	}
	if !strings.Contains(strings.Join(logged, "\n"), "writing the record") {
		t.Errorf("logged %v", logged)
	}
}

func TestInvalidRepoID(t *testing.T) {
	store, logged := newStore(t)
	if store.Get("..") != nil {
		t.Error("Get() of an invalid id returned a record")
	}
	store.Delete("..")
	store.Record("..", blocked(git.SyncBlockUncommitted, "why", "a"))
	if len(*logged) < 3 {
		t.Errorf("logged %v", *logged)
	}
}

func TestAttachAndForget(t *testing.T) {
	store, logged := newStore(t)
	const repoPath = "/home/u/app"
	id := git.PathToID(repoPath)
	store.Record(id, blocked(git.SyncBlockUncommitted, "why", "a"))

	// Another store on the same directory, as another process has, sees it.
	other := NewStoreWithDir(store.dir)
	info := &git.RepoInfo{ID: id}
	other.Attach(info)
	if info.SyncBlocked == nil {
		t.Fatal("Attach() set no record")
	}

	other.Forget(repoPath, "/home/u/never-recorded")
	store.Attach(info)
	if info.SyncBlocked != nil {
		t.Errorf("after Forget: %+v", info.SyncBlocked)
	}
	if len(*logged) != 0 {
		t.Errorf("logged %v", *logged)
	}
}

func TestNewStoreIsUnderTheConfigDirectory(t *testing.T) {
	store := NewStore()
	if filepath.Base(store.dir) != dirName || !strings.HasPrefix(store.dir, os.Getenv("HOME")) {
		t.Errorf("dir = %s", store.dir)
	}
	// The default logger takes what it is given.
	store.Delete("..")
}

// TestWhatAPartialUpdateLeftStaysPartial has later syncs find the files that git
// left, one reason at a time. Told to commit them, the user would commit an update
// cut short.
func TestWhatAPartialUpdateLeftStaysPartial(t *testing.T) {
	many := &git.SyncResult{Status: git.SyncStatusBlocked, Blocked: git.NewSyncBlock(git.SyncBlockPartial, "work", "restore", strings.Split("0 1 2 3 4 5 6 7 8 9 new", " "))}
	tests := []struct {
		name  string
		first *git.SyncResult
		found *git.SyncResult
		want  git.SyncBlockReason
		files []string
		count int
	}{
		{name: "a new file of git's", first: blocked(git.SyncBlockPartial, "restore", "b", "new"), found: blocked(git.SyncBlockInTheWay, "move", "new"), want: git.SyncBlockPartial, files: []string{"b", "new"}, count: 2},
		{name: "one of the user's too", first: blocked(git.SyncBlockPartial, "restore", "b", "new"), found: blocked(git.SyncBlockInTheWay, "move", "mine", "new"), want: git.SyncBlockInTheWay, files: []string{"mine", "new"}, count: 2},
		{name: "one that was not listed", first: many, found: blocked(git.SyncBlockInTheWay, "move", "new"), want: git.SyncBlockPartial, files: []string{"new"}, count: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, _ := newStore(t)
			store.Record(testID, tt.first)
			store.Record(testID, tt.found)
			got := store.Get(testID)
			if got == nil || got.Reason != tt.want || !slices.Equal(got.Files, tt.files) || got.FileCount != tt.count {
				t.Fatalf("record = %+v, want %s: %q", got, tt.want, tt.files)
			}
			if tt.want == git.SyncBlockPartial && got.Detail != "restore" {
				t.Errorf("detail = %q, want the first one", got.Detail)
			}
		})
	}
}
