package config

import (
	"path/filepath"
	"testing"
)

func TestWorktreeAutoPruneDefaultsOffAndRoundTrips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.WorktreeAutoPrune {
		t.Fatal("worktree_auto_prune is on by default")
	}
	cfg.WorktreeAutoPrune = true
	if err := SaveTo(cfg, path); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadFrom(path)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.WorktreeAutoPrune {
		t.Fatal("worktree_auto_prune did not round-trip")
	}
}
