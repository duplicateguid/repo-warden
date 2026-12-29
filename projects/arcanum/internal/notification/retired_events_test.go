package notification

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

// eventRetired is a type that nothing publishes any more, since syncs no longer
// stash. Files that earlier versions wrote still name it.
const eventRetired EventType = "refresh.unrestored"

func TestStoredNotificationOfARetiredTypeLoads(t *testing.T) {
	dir := t.TempDir()
	content := `[{"id":"a","type":"refresh.unrestored","severity":"error","title":"Uncommitted changes of app are in a stash","detail":"git stash apply 5a5","repoId":"home-app","timestamp":"` +
		New(EventRefreshError, SeverityError, "").Timestamp.Format("2006-01-02T15:04:05Z07:00") + `"}]`
	if err := os.WriteFile(filepath.Join(dir, "notifications.json"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewStore(dir)

	items, total, err := s.List(ListFilter{})
	if err != nil || total != 1 || items[0].Type != eventRetired || items[0].Detail != "git stash apply 5a5" {
		t.Fatalf("List() = %+v, %d, %v, want the notification", items, total, err)
	}
	if CategoryOf(items[0].Type) != CategoryRefresh {
		t.Error("it is in another category than before")
	}
	if err := s.MarkRead([]string{"a"}); err != nil {
		t.Errorf("MarkRead() = %v", err)
	}
	if got := NewStore(dir).UnreadCount(); got != 0 {
		t.Errorf("unread = %d after a restart", got)
	}
}

func TestMutedRetiredTypeLoads(t *testing.T) {
	var prefs Preferences
	if err := yaml.Unmarshal([]byte("enabled: true\nmuted_types: [refresh.unrestored, refresh.error]\n"), &prefs); err != nil {
		t.Fatal(err)
	}
	prefs.Normalize()

	if len(prefs.MutedTypes) != 2 || prefs.ShouldDeliver(New(EventRefreshError, SeverityError, "x")) {
		t.Errorf("mutedTypes = %v, want the others to still count", prefs.MutedTypes)
	}
	if !prefs.ShouldDeliver(New(EventRefreshBlocked, SeverityWarning, "x")) {
		t.Error("a blocked repository is muted too")
	}
}
