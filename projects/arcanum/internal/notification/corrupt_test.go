package notification

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	brokenJSON  = "{not json"
	asideSuffix = corruptSuffix + "20260102T030405Z"
)

// corruptStore returns a store over a file holding content, with a fixed clock,
// and the lines it logs.
func corruptStore(t *testing.T, content string) (*Store, *[]string) {
	t.Helper()
	s := NewStore(t.TempDir())
	s.now = func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }
	lines := &[]string{}
	s.SetLogger(func(format string, args ...any) {
		*lines = append(*lines, fmt.Sprintf(format, args...))
	})
	writeFile(t, s.path, content)
	return s, lines
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), storeFilePerm); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

func assertContent(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	if string(got) != want {
		t.Errorf("%s = %q, want %q", path, got, want)
	}
}

func addOne(t *testing.T, s *Store) {
	t.Helper()
	if err := s.Add(New(EventRefreshComplete, SeverityInfo, "after")); err != nil {
		t.Fatalf("Add: %v", err)
	}
}

func TestStoreMovesUnparsableFileAside(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{"syntax error", brokenJSON},
		{"empty file", ""},
		{"truncated", `[{"id":"a"`},
		{"wrong shape", `{"id":"a"}`},
		{"bad timestamp", `[{"timestamp":"yesterday"}]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, lines := corruptStore(t, tt.content)
			addOne(t, s)
			addOne(t, s)

			aside := s.path + asideSuffix
			assertContent(t, aside, tt.content)
			if _, total, err := NewStore(filepath.Dir(s.path)).List(ListFilter{}); err != nil || total != 2 {
				t.Errorf("reloaded total = %d, err = %v, want 2", total, err)
			}
			if len(*lines) != 1 || !strings.Contains((*lines)[0], aside) {
				t.Errorf("log = %q, want one line naming %s", *lines, aside)
			}
		})
	}
}

func TestStoreListMovesUnparsableFileAside(t *testing.T) {
	s, _ := corruptStore(t, brokenJSON)
	if _, total, err := s.List(ListFilter{}); err != nil || total != 0 {
		t.Fatalf("List total = %d, err = %v, want an empty list", total, err)
	}
	assertContent(t, s.path+asideSuffix, brokenJSON)
}

func TestStoreNeverOverwritesEarlierAsideFile(t *testing.T) {
	s, _ := corruptStore(t, brokenJSON)
	writeFile(t, s.path+asideSuffix, "first")
	writeFile(t, s.path+asideSuffix+"-1", "second")
	addOne(t, s)

	assertContent(t, s.path+asideSuffix, "first")
	assertContent(t, s.path+asideSuffix+"-1", "second")
	assertContent(t, s.path+asideSuffix+"-2", brokenJSON)
}

func TestStoreLeavesUnreadablePathAlone(t *testing.T) {
	s, _ := corruptStore(t, brokenJSON)
	// Reading a directory fails whoever runs the test, unlike a mode 0 file.
	s.path = filepath.Join(t.TempDir(), "notifications.json")
	if err := os.Mkdir(s.path, 0o700); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	if err := s.Add(New(EventRefreshComplete, SeverityInfo, "x")); err == nil {
		t.Fatal("Add succeeded on an unreadable path")
	}
	matches, err := filepath.Glob(s.path + "*")
	if err != nil || len(matches) != 1 {
		t.Errorf("files = %v, err = %v, want only the original", matches, err)
	}
}

func TestStoreKeepsFileThatCannotBeMoved(t *testing.T) {
	s, lines := corruptStore(t, brokenJSON)
	// A name this long cannot be created, so there is nowhere to move the file.
	s.path = filepath.Join(filepath.Dir(s.path), strings.Repeat("n", 250))
	writeFile(t, s.path, brokenJSON)

	for range 2 {
		err := s.Add(New(EventRefreshComplete, SeverityInfo, "x"))
		if err == nil || !strings.Contains(err.Error(), "parsing") || !strings.Contains(err.Error(), "moving it aside") {
			t.Fatalf("Add error = %v, want both the parse and the move failure", err)
		}
	}
	assertContent(t, s.path, brokenJSON)
	if len(*lines) != 0 {
		t.Errorf("log = %q, want nothing", *lines)
	}
}

func TestMoveAsideRemovesReservationWhenRenameFails(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "aside")
	if _, err := moveAside(filepath.Join(dir, "missing"), base); err == nil {
		t.Fatal("moveAside succeeded without a source")
	}
	if _, err := os.Stat(base); !os.IsNotExist(err) {
		t.Errorf("reserved file was left behind: %v", err)
	}
}

func TestStoreLogsBusAddFailureOnceUntilASaveSucceeds(t *testing.T) {
	s, lines := corruptStore(t, "[]")
	good := s.path
	blocked := filepath.Join(t.TempDir(), "blocked")
	writeFile(t, blocked, "")
	bad := filepath.Join(blocked, "notifications.json")
	// The handler is called directly: the bus delivers on its own goroutine.
	publish := func(path string, wantLines int) {
		t.Helper()
		s.path, s.loaded = path, false
		s.addFromBus(New(EventRefreshComplete, SeverityInfo, "x"))
		if len(*lines) != wantLines {
			t.Fatalf("log = %q, want %d lines", *lines, wantLines)
		}
	}

	publish(bad, 1)
	publish(bad, 1)
	publish(good, 1)
	publish(bad, 2)
}
