package notification

import (
	"testing"
	"time"
)

func TestSeverityRank(t *testing.T) {
	tests := []struct {
		severity Severity
		want     int
	}{
		{SeverityInfo, 0},
		{SeverityWarning, 1},
		{SeverityError, 2},
		// Success is off the ladder by design: it is a valence, not a
		// magnitude. CategoryPreference.IncludeSuccess governs it instead.
		{SeveritySuccess, -1},
		{Severity("unknown"), -1},
	}
	for _, tt := range tests {
		t.Run(string(tt.severity), func(t *testing.T) {
			if got := SeverityRank(tt.severity); got != tt.want {
				t.Errorf("SeverityRank(%q) = %d, want %d", tt.severity, got, tt.want)
			}
		})
	}
}

func TestSeverityPriority(t *testing.T) {
	tests := []struct {
		severity Severity
		want     int
	}{
		{SeverityInfo, 0},
		{SeveritySuccess, 1},
		{SeverityWarning, 2},
		{SeverityError, 3},
		{Severity("unknown"), -1},
	}
	for _, tt := range tests {
		t.Run(string(tt.severity), func(t *testing.T) {
			if got := SeverityPriority(tt.severity); got != tt.want {
				t.Errorf("SeverityPriority(%q) = %d, want %d", tt.severity, got, tt.want)
			}
		})
	}
}

// Success must stay absent from the floors offered in the UI; if it leaks back
// in, the settings surface resumes claiming success is a severity.
func TestAllSeverityFloorsExcludesSuccess(t *testing.T) {
	floors := AllSeverityFloors()
	for _, f := range floors {
		if f == SeveritySuccess {
			t.Fatal("AllSeverityFloors must not offer success as a floor")
		}
	}
	if len(floors) != 3 {
		t.Errorf("len(AllSeverityFloors()) = %d, want 3", len(floors))
	}
	// Every offered floor must be rankable, or it could never be satisfied.
	for _, f := range floors {
		if SeverityRank(f) < 0 {
			t.Errorf("floor %q is not rankable", f)
		}
	}
}

func TestCategoryOf(t *testing.T) {
	tests := []struct {
		eventType EventType
		want      Category
	}{
		{EventRefreshComplete, CategoryRefresh},
		{EventRefreshError, CategoryRefresh},
		{EventRefreshDiverged, CategoryRefresh},
		{EventRefreshBlocked, CategoryRefresh},
		{EventRebaseHandedOver, CategoryRefresh},
		{EventRebaseResolved, CategoryRefresh},
		{EventRebaseRolledBack, CategoryRefresh},
		{EventSecurityScanComplete, CategorySecurity},
		{EventSecurityScanFailed, CategorySecurity},
		{EventSecurityFixComplete, CategorySecurity},
		{EventSecurityFixFailed, CategorySecurity},
		{EventCommandComplete, CategoryCommand},
		{EventJobEnded, CategoryJob},
		{EventSystemUpdate, CategorySystem},
		{DigestEventType(CategoryRefresh), CategoryRefresh},
		{EventSessionWaiting, CategorySystem},
		{EventType("nodot"), Category("nodot")},
	}
	for _, tt := range tests {
		t.Run(string(tt.eventType), func(t *testing.T) {
			if got := CategoryOf(tt.eventType); got != tt.want {
				t.Errorf("CategoryOf(%q) = %q, want %q", tt.eventType, got, tt.want)
			}
		})
	}
}

func TestAllCategories(t *testing.T) {
	cats := AllCategories()
	if len(cats) != 5 {
		t.Errorf("AllCategories() returned %d categories, want 5", len(cats))
	}
	seen := make(map[Category]bool)
	for _, c := range cats {
		if seen[c] {
			t.Errorf("duplicate category: %q", c)
		}
		seen[c] = true
	}
}

func TestNotificationCategory(t *testing.T) {
	n := Notification{Type: EventSecurityScanComplete}
	if got := n.Category(); got != CategorySecurity {
		t.Errorf("Notification.Category() = %q, want %q", got, CategorySecurity)
	}
}

func TestNew(t *testing.T) {
	before := time.Now()
	n := New(
		EventRefreshComplete,
		SeverityInfo,
		"Refresh done",
		WithDetail("3 repos updated"),
		WithRepoID("repo-1"),
		WithActionURL("/repos/repo-1"),
		WithMetadata("updated", "3"),
		WithMetadata("errors", "0"),
	)
	after := time.Now()

	if n.ID == "" {
		t.Error("New() produced empty ID")
	}
	if len(n.ID) != 32 {
		t.Errorf("ID length = %d, want 32 hex chars", len(n.ID))
	}
	if n.Type != EventRefreshComplete {
		t.Errorf("Type = %q, want %q", n.Type, EventRefreshComplete)
	}
	if n.Severity != SeverityInfo {
		t.Errorf("Severity = %q, want %q", n.Severity, SeverityInfo)
	}
	if n.Title != "Refresh done" {
		t.Errorf("Title = %q, want %q", n.Title, "Refresh done")
	}
	if n.Detail != "3 repos updated" {
		t.Errorf("Detail = %q, want %q", n.Detail, "3 repos updated")
	}
	if n.RepoID != "repo-1" {
		t.Errorf("RepoID = %q, want %q", n.RepoID, "repo-1")
	}
	if n.ActionURL != "/repos/repo-1" {
		t.Errorf("ActionURL = %q, want %q", n.ActionURL, "/repos/repo-1")
	}
	if n.Timestamp.Before(before) || n.Timestamp.After(after) {
		t.Errorf("Timestamp %v not between %v and %v", n.Timestamp, before, after)
	}
	if n.Read {
		t.Error("New notification should not be read")
	}
	if n.Metadata["updated"] != "3" {
		t.Errorf("Metadata[updated] = %q, want %q", n.Metadata["updated"], "3")
	}
	if n.Metadata["errors"] != "0" {
		t.Errorf("Metadata[errors] = %q, want %q", n.Metadata["errors"], "0")
	}
}

func TestNewMinimal(t *testing.T) {
	n := New(EventSystemUpdate, SeverityInfo, "Started")
	if n.ID == "" {
		t.Error("ID should not be empty")
	}
	if n.Metadata != nil {
		t.Error("Metadata should be nil when no WithMetadata option is used")
	}
	if n.Detail != "" {
		t.Error("Detail should be empty when no WithDetail option is used")
	}
}

func TestGenerateIDUniqueness(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 1000; i++ {
		id := generateID()
		if seen[id] {
			t.Fatalf("duplicate ID generated at iteration %d: %s", i, id)
		}
		seen[id] = true
	}
}

func TestAsSilent(t *testing.T) {
	n := New(EventPRRefreshComplete, SeverityInfo, "pr refreshed", AsSilent())
	if !n.Silent {
		t.Error("AsSilent() should set Silent = true")
	}

	def := New(EventRefreshComplete, SeverityInfo, "refresh done")
	if def.Silent {
		t.Error("notifications should not be silent by default")
	}
}

func TestPRRefreshCompleteCategory(t *testing.T) {
	if got := CategoryOf(EventPRRefreshComplete); got != CategoryRefresh {
		t.Errorf("CategoryOf(%q) = %q, want %q", EventPRRefreshComplete, got, CategoryRefresh)
	}
}

// A type without a category prefix is dropped as unknown unless CategoryOf
// looks it up.
func TestSessionWaitingIsDeliveredUnderSystem(t *testing.T) {
	n := New(EventSessionWaiting, SeverityWarning, "A session is waiting")
	prefs := DefaultPreferences()
	if !prefs.ShouldPush(n) || !prefs.ShouldShowInInbox(n) {
		t.Fatal("session_waiting is not delivered by default")
	}
	system := prefs.Categories[CategorySystem]
	system.Enabled = false
	prefs.Categories[CategorySystem] = system
	if prefs.ShouldDeliver(n) {
		t.Error("session_waiting ignores the system category being off")
	}
}
