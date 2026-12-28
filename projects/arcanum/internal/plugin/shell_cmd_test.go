package plugin

import (
	"path/filepath"
	"slices"
	"testing"

	"udit.ca/arcanum/internal/shellenv"
)

// Plugin hooks historically ran under a plain "sh -c". The Windows fix must not
// silently promote them to a login shell, and installer tests all replace
// runShellFn, so the command construction is asserted directly here.
func TestBuildShellCmd(t *testing.T) {
	dir := t.TempDir()
	cmd := buildShellCmd(t.Context(), dir, "echo hello")

	wantShell := shellenv.ScriptPath()
	if cmd.Path != wantShell && filepath.Base(cmd.Path) != filepath.Base(wantShell) {
		t.Fatalf("cmd.Path = %q, want the script shell %q", cmd.Path, wantShell)
	}
	wantArgs := append([]string{wantShell}, shellenv.ScriptArgs("echo hello")...)
	if !slices.Equal(cmd.Args, wantArgs) {
		t.Fatalf("cmd.Args = %v, want %v", cmd.Args, wantArgs)
	}
	if slices.Contains(cmd.Args, "-l") {
		t.Fatalf("cmd.Args = %v, want no login shell flag", cmd.Args)
	}
	if cmd.Dir != dir {
		t.Fatalf("cmd.Dir = %q, want %q", cmd.Dir, dir)
	}
}
