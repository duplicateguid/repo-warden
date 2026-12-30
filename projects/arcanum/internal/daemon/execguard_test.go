package daemon

import (
	"testing"

	"udit.ca/arcanum/internal/boundedexec/execguard"
)

// A command that is made without a deadline can hang arc for as long as systemd
// does not answer.
func TestNoFileReachesForExecDirectly(t *testing.T) {
	execguard.Check(t, ".", nil)
}
