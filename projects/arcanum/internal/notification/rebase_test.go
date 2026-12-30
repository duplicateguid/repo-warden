package notification

import (
	"strconv"
	"strings"
	"testing"
)

func TestRebaseNotifications(t *testing.T) {
	many := make([]string, rebaseFiles+2)
	for i := range many {
		many[i] = "f" + strconv.Itoa(i)
	}
	const id, repo, branch = "id", "app", "topic"
	tests := []struct {
		name       string
		got        Notification
		eventType  EventType
		severity   Severity
		wantTitle  string
		wantDetail []string
	}{
		{
			name: "handed over", got: RebaseHandedOver(id, repo, branch, []string{"a", "b"}),
			eventType: EventRebaseHandedOver, severity: SeverityInfo,
			wantTitle: "app: an agent has the conflicts of topic", wantDetail: []string{"Conflicts in a, b"},
		},
		{
			name: "handed over with many files", got: RebaseHandedOver(id, repo, branch, many),
			eventType: EventRebaseHandedOver, severity: SeverityInfo,
			wantTitle: "app: an agent has the conflicts of topic", wantDetail: []string{"f19 and 2 more"},
		},
		{
			name: "resolved", got: RebaseResolved(id, repo, branch, []string{"a"}, SeveritySuccess, "pushed"),
			eventType: EventRebaseResolved, severity: SeveritySuccess,
			wantTitle: "app: an agent resolved the rebase of topic", wantDetail: []string{"Conflicts were in a\npushed"},
		},
		{
			name: "rolled back, leaving out what is empty", got: RebaseRolledBack(id, repo, branch, RebaseNotResolved, SeverityWarning, "why", "", "what"),
			eventType: EventRebaseRolledBack, severity: SeverityWarning,
			wantTitle: "app: the rebase of topic was not resolved", wantDetail: []string{"why\nwhat"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.got
			if got.Type != tt.eventType || got.Severity != tt.severity || got.Title != tt.wantTitle {
				t.Errorf("got %s %s %q", got.Type, got.Severity, got.Title)
			}
			if got.RepoID != id || got.Metadata["branch"] != branch {
				t.Errorf("repository %q, branch %q", got.RepoID, got.Metadata["branch"])
			}
			for _, want := range tt.wantDetail {
				if !strings.Contains(got.Detail, want) {
					t.Errorf("Detail = %q, want %q in it", got.Detail, want)
				}
			}
		})
	}
}
