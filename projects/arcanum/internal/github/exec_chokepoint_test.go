package github

import (
	"testing"

	"udit.ca/arcanum/internal/boundedexec/execguard"
)

// TestNoFileReachesForExecDirectly is the exhaustiveness claim, checked: every
// gh invocation of this package is bounded.
//
// TestGHCallsHonourTheDeadline proves that the bound fires, but only for the
// functions somebody remembered to list, and this package has shipped the same
// defect twice for exactly that reason. Here nothing has to be remembered: a new
// call site cannot pass without going through ghCommand or runGH, or being
// exempted with a reason.
func TestNoFileReachesForExecDirectly(t *testing.T) {
	execguard.Check(t, nil)
}
