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

// Contract 5, ported to ADR 011.
//
// The shared eligibility fixture is asserted in three places, and this is the
// one that matters most: through the HTTP endpoint a client actually calls.
// The other two (Go and TS predicate tests) pin the rule's DEFINITION. This
// pins its USE.
//
// That distinction was learned the hard way. An earlier version of this harness
// asserted the predicates directly and kept passing when the handler was
// mutated to call the wrong one — the rule stayed perfectly correct while
// nothing consulted it. The rules that came out of it, all three preserved
// here:
//
//  1. Read the fixture through the call path that consumes the rule.
//  2. Verify the path can produce a positive before trusting the negatives.
//  3. The positives are the liveness check, not decoration.

type eligibilityCase struct {
	Name         string                    `json:"name"`
	Notification notification.Notification `json:"notification"`
	Preferences  notification.Preferences  `json:"preferences"`
	WantPush     bool                      `json:"wantPush"`
	WantInbox    bool                      `json:"wantInbox"`
}

// loadSharedEligibilityCases reads the fixture the notification package owns.
//
// The loader is duplicated rather than shared, deliberately: what must not be
// duplicated is the RULE, and that lives in the JSON. Two copies of
// json.Unmarshal cannot disagree about what a disabled category means, whereas
// an exported test-support package would report as uncovered.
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

			// The fixture's timestamp is fixed so both language halves stay
			// deterministic, but the store prunes anything older than 30 days.
			// Age is not part of the eligibility rule, so stamping it now keeps
			// the case about preferences rather than about the clock — without
			// this every case returns zero rows and every negative passes for
			// entirely the wrong reason.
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
