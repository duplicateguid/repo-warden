package notification

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The Go half of a rule implemented twice: here, and again in the browser as
// shouldPush / shouldShowInInbox. Both halves read the SAME fixture, so they
// cannot drift without one of them failing.
//
// They had drifted before, which is why this exists — the silent-event
// exclusion lived on the server and was missing from the client mirror. That
// history is worth stating because this harness looks like ceremony until you
// know it caught something.

type eligibilityCase struct {
	Name         string       `json:"name"`
	Notification Notification `json:"notification"`
	Preferences  Preferences  `json:"preferences"`
	WantPush     bool         `json:"wantPush"`
	WantInbox    bool         `json:"wantInbox"`
}

func loadEligibilityCases(t *testing.T) []eligibilityCase {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join("testdata", "inbox_eligibility_cases.json"))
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

// TestEligibilityRulesMatchTheSharedFixture asserts the Go side of the shared
// rule. Its counterpart is notification-types.symmetry.test.ts.
func TestEligibilityRulesMatchTheSharedFixture(t *testing.T) {
	for _, tc := range loadEligibilityCases(t) {
		t.Run(tc.Name, func(t *testing.T) {
			if got := tc.Preferences.ShouldPush(tc.Notification); got != tc.WantPush {
				t.Errorf("ShouldPush() = %v, want %v", got, tc.WantPush)
			}
			if got := tc.Preferences.ShouldShowInInbox(tc.Notification); got != tc.WantInbox {
				t.Errorf("ShouldShowInInbox() = %v, want %v", got, tc.WantInbox)
			}
		})
	}
}

// TestSharedFixtureStaysLoadBearing guards the fixture itself against decaying
// into something that passes while asserting nothing.
//
// Two ways that happens, and both have precedent in this codebase. A fixture
// trimmed to cases where push and inbox agree still passes while proving
// nothing about the split that is the whole point of having two fields. And a
// fixture of nothing but negatives passes trivially if the call path is wired
// wrong and produces false for everything — so the positives are the liveness
// check, not decoration.
func TestSharedFixtureStaysLoadBearing(t *testing.T) {
	var pushOnly, agreePositive int
	for _, tc := range loadEligibilityCases(t) {
		switch {
		case tc.WantPush && !tc.WantInbox:
			pushOnly++
		case tc.WantPush && tc.WantInbox:
			agreePositive++
		}
	}
	// push-but-not-inbox is transport: pushed so a pane refreshes, never
	// history. Under ADR 011 this is the direction in which the two decisions
	// disagree, and it is the evidence that two wire fields are warranted.
	if pushOnly == 0 {
		t.Error("no push-but-not-inbox case: the inbox/push split is unpinned")
	}
	// At least one case must come back true on both, or a call path that
	// answered false unconditionally would satisfy every other assertion here.
	if agreePositive == 0 {
		t.Error("no positive case: the fixture cannot distinguish a working rule from a dead one")
	}
}
