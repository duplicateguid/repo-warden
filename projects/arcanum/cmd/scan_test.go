package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"udit.ca/arcanum/internal/config"
)

// TestScanCmdRegistersScanRoot guards the hand-off to the dashboard: a root
// scanned from the terminal must be remembered, or "Scan for Repos" in the UI
// has nothing to rescan.
func TestScanCmdRegistersScanRoot(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	repo := filepath.Join(root, "alpha")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	cmd := scanCmd()
	cmd.SetArgs([]string{root})
	captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Fatalf("scan error: %v", err)
		}
	})

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("loading config: %v", err)
	}
	if len(cfg.ScanRoots) != 1 || cfg.ScanRoots[0] != root {
		t.Errorf("scan roots = %v, want [%s]", cfg.ScanRoots, root)
	}
	if paths := cfg.RepoPaths(); len(paths) != 1 || paths[0] != repo {
		t.Errorf("repos = %v, want [%s]", paths, repo)
	}
}

func TestScanCmdRejectsMissingRoot(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cmd := scanCmd()
	cmd.SetArgs([]string{filepath.Join(t.TempDir(), "nope")})
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	var err error
	captureStdout(t, func() { err = cmd.Execute() })
	if err == nil {
		t.Fatal("expected an error for a missing scan root")
	}
	cfg, loadErr := config.Load()
	if loadErr != nil {
		t.Fatalf("loading config: %v", loadErr)
	}
	if len(cfg.ScanRoots) != 0 {
		t.Errorf("a missing root was registered: %v", cfg.ScanRoots)
	}
}
