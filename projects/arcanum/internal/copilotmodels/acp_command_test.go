package copilotmodels

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"udit.ca/arcanum/internal/shellenv"
)

// The ACP tests all replace acpCommand, so the production construction is
// asserted here: a revert to a bare "bash -l -c" must fail the suite, since
// that resolves to WSL's bash on Windows.
func TestDefaultACPCommand(t *testing.T) {
	dir := t.TempDir()
	cmd := defaultACPCommand(context.Background(), dir)

	wantShell := shellenv.Path()
	if cmd.Path != wantShell && filepath.Base(cmd.Path) != filepath.Base(wantShell) {
		t.Fatalf("cmd.Path = %q, want the shellenv shell %q", cmd.Path, wantShell)
	}
	wantArgs := append([]string{wantShell}, shellenv.Args("copilot --acp")...)
	if !slices.Equal(cmd.Args, wantArgs) {
		t.Fatalf("cmd.Args = %v, want %v", cmd.Args, wantArgs)
	}
	if cmd.Dir != dir {
		t.Fatalf("cmd.Dir = %q, want %q", cmd.Dir, dir)
	}
}
