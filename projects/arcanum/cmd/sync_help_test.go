package cmd

import (
	"strings"
	"testing"
)

func TestSyncHelpDescribesUncommittedChanges(t *testing.T) {
	long := syncCmd().Long
	for _, want := range []string{"never stashed", "reported as blocked"} {
		if !strings.Contains(long, want) {
			t.Errorf("help = %q, want %q", long, want)
		}
	}
}
