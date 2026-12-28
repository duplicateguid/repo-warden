package cmd

import (
	"strings"
	"testing"
)

// The dry run reports that a dirty repo will be auto-stashed, which is what
// git.SyncRepo does, so the help must not claim such repos are skipped.
func TestSyncHelpDescribesStashing(t *testing.T) {
	long := syncCmd().Long
	tests := []struct {
		name    string
		text    string
		present bool
	}{
		{name: "says changes are stashed", text: "are stashed when the branch has to move", present: true},
		{name: "does not say dirty repos are skipped", text: "Skips repos with uncommitted changes", present: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := strings.Contains(long, tt.text); got != tt.present {
				t.Fatalf("help contains %q = %v, want %v", tt.text, got, tt.present)
			}
		})
	}
}
