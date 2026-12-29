package scheduler

import (
	"io"
	"testing"

	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/notification"
	"udit.ca/arcanum/internal/refresh"
)

// TestScheduledRunOfABlockedRepository checks that the run reports no
// refresh.error for it: the sync has its own event.
func TestScheduledRunOfABlockedRepository(t *testing.T) {
	bus := notification.NewEventBus()
	var published []notification.Notification
	unsubscribe := bus.Subscribe(notification.SubscribeFilter{}, func(e notification.Event) {
		published = append(published, e.Notification)
	})
	synced := []refresh.SyncedRepo{{Path: "/r/app", Result: &git.SyncResult{Status: git.SyncStatusBlocked, Detail: "uncommitted changes"}}}

	New(nil, io.Discard).emitRefreshEvents(bus, refresh.SummarizeSyncs(synced))
	unsubscribe()

	if len(published) != 1 || published[0].Type != notification.EventRefreshComplete {
		t.Errorf("published %+v, want only the end of the run", published)
	}
	if got := splitSynced(synced); len(got.OK) != 0 || len(got.Failed) != 1 || len(got.Changed) != 0 {
		t.Errorf("splitSynced() = %+v", got)
	}
}
