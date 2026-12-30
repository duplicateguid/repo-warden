package rebaseassist

import (
	"testing"

	"udit.ca/arcanum/internal/boundedexec/execguard"
	"udit.ca/arcanum/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Run(m) }

func TestNoFileReachesForExecDirectly(t *testing.T) {
	execguard.Check(t, ".", nil)
}
