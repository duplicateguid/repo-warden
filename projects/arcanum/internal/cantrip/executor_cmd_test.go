package cantrip

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"udit.ca/arcanum/internal/shellenv"
)

// Normal cantrip execution tests replace runShellFn, so the production command
// construction shared by runShellFn and executeDetached is asserted here.
func TestBuildCantripCmd(t *testing.T) {
	dir := t.TempDir()
	env := []string{"FOO=bar"}
	cmd := buildCantripCmd(context.Background(), dir, "echo hi", env)

	wantShell := shellenv.Path()
	if cmd.Path != wantShell && filepath.Base(cmd.Path) != filepath.Base(wantShell) {
		t.Fatalf("cmd.Path = %q, want the shellenv shell %q", cmd.Path, wantShell)
	}
	wantArgs := append([]string{wantShell}, shellenv.Args("echo hi")...)
	if !slices.Equal(cmd.Args, wantArgs) {
		t.Fatalf("cmd.Args = %v, want %v", cmd.Args, wantArgs)
	}
	if cmd.Dir != dir {
		t.Fatalf("cmd.Dir = %q, want %q", cmd.Dir, dir)
	}
	if !slices.Equal(cmd.Env, env) {
		t.Fatalf("cmd.Env = %v, want %v", cmd.Env, env)
	}
}

// An empty env must inherit the parent environment rather than blanking it.
func TestBuildCantripCmdEmptyEnvInherits(t *testing.T) {
	cmd := buildCantripCmd(context.Background(), t.TempDir(), "echo hi", nil)
	if cmd.Env != nil {
		t.Fatalf("cmd.Env = %v, want nil so the parent environment is inherited", cmd.Env)
	}
}
