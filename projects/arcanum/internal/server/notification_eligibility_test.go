package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/notification"
)

// The shared eligibility fixture, asserted through the HTTP endpoint that a client
// calls. The Go and TypeScript predicate tests pin what the rule says; this pins
// that the handler uses it, so it must not call the predicates itself. The
// positive cases show that the path can say yes, without which the negative ones
// prove nothing.

type eligibilityCase struct {
	Name         string                    `json:"name"`
	Notification notification.Notification `json:"notification"`
	Preferences  notification.Preferences  `json:"preferences"`
	WantPush     bool                      `json:"wantPush"`
	WantInbox    bool                      `json:"wantInbox"`
}

// loadSharedEligibilityCases reads the fixture the notification package owns. The
// loader is a copy on purpose: only the rule must not be duplicated, and that is
// in the JSON.
func loadSharedEligibilityCases(t *testing.T) []eligibilityCase {
	t.Helper()

	path := filepath.Join("..", "notification", "testdata", "inbox_eligibility_cases.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read shared fixture: %v", err)
	}
	var doc struct {
		Cases []eligibilityCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal shared fixture: %v", err)
	}
	if len(doc.Cases) == 0 {
		t.Fatal("shared fixture declares no cases")
	}
	return doc.Cases
}

// TestInboxQueryPathHonoursTheSharedFixture drives the fixture through
// GET /api/notifications, so the claim is about what a client receives rather
// than what a function returns.
//
// Silent cases are skipped rather than asserted: the store never persists a
// transport signal, so it can never appear here whatever the rule says, and a
// case that can only ever be zero would pass without testing anything.
func TestInboxQueryPathHonoursTheSharedFixture(t *testing.T) {
	var exercised, positives int

	for _, tc := range loadSharedEligibilityCases(t) {
		if tc.Notification.Silent {
			continue
		}
		t.Run(tc.Name, func(t *testing.T) {
			cfg := &config.Config{NotificationPrefs: tc.Preferences}
			srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil },
				WithPluginDirs(t.TempDir(), t.TempDir()))
			t.Cleanup(func() { srv.Close() })
			ts := newHTTPTestServer(t, srv)

			// The fixture's timestamp is fixed, but the store prunes anything older than 30
			// days. Without a fresh one every case returns no rows, and every negative
			// passes for the wrong reason.
			n := tc.Notification
			n.Timestamp = time.Now()
			if err := srv.notifStore.Add(n); err != nil {
				t.Fatalf("seed store: %v", err)
			}

			resp, err := http.Get(ts.URL + "/api/notifications")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			var result notificationListResponse
			decodeJSON(t, resp, &result)

			want := 0
			if tc.WantInbox {
				want = 1
			}
			if len(result.Notifications) != want {
				t.Errorf("listed %d, want %d", len(result.Notifications), want)
			}
			if result.UnreadCount != want {
				t.Errorf("unreadCount = %d, want %d", result.UnreadCount, want)
			}
		})
		exercised++
		if tc.WantInbox {
			positives++
		}
	}

	// Rule 2: a path that answered "hidden" unconditionally would satisfy every
	// negative case above. At least one case must come back visible, or this
	// whole test is asserting that the endpoint is broken in a consistent way.
	if exercised == 0 {
		t.Fatal("no non-silent cases exercised: the fixture cannot reach the query path")
	}
	if positives == 0 {
		t.Fatal("no case is expected to be visible: the query path's liveness is unproven")
	}
}
