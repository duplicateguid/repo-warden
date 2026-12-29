package cmd

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

// prunableRepo makes a repository in a temporary directory with one orphaned
// linked worktree, its directory deleted, and returns both paths.
func prunableRepo(t *testing.T) (repo, tree string) {
	t.Helper()
	root := t.TempDir()
	repo, tree = filepath.Join(root, "app"), filepath.Join(root, "app-gone")
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, ".config"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	origin := filepath.Join(root, "origin.git")
	for _, args := range [][]string{
		{"init", "-q", "--bare", "-b", "main", origin},
		{"init", "-q", "-b", "main", repo},
		{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "init"},
		{"-C", repo, "remote", "add", "origin", origin},
		{"-C", repo, "push", "-q", "-u", "origin", "main"},
		{"-C", repo, "worktree", "add", "-q", "-b", "done", tree},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	if err := os.RemoveAll(tree); err != nil {
		t.Fatal(err)
	}
	return repo, tree
}

// listed reports whether git still has an entry for the worktree at tree.
func listed(t *testing.T, repo, tree string) bool {
	paths, err := git.WorktreePaths(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		if filepath.Base(path) == filepath.Base(tree) {
			return true
		}
	}
	return false
}

// useRegistry points the prune at a session registry in a temporary directory.
func useRegistry(t *testing.T, err error) {
	t.Helper()
	registry := t.TempDir()
	old := sessionRegistryFn
	sessionRegistryFn = func() (string, error) { return registry, err }
	t.Cleanup(func() { sessionRegistryFn = old })
}

func TestAutoPruneAfterSync(t *testing.T) {
	tests := []struct {
		name        string
		enabled     bool
		dryRun      bool
		registryErr error
		removed     bool
		wantOut     string
	}{
		{name: "off by default"},
		{name: "dry run removes nothing", enabled: true, dryRun: true},
		{name: "on removes an orphaned worktree", enabled: true, removed: true, wantOut: "removed "},
		{name: "registry unfindable skips", enabled: true, registryErr: errors.New("no home"), wantOut: "nothing was pruned"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, tree := prunableRepo(t)
			useRegistry(t, tt.registryErr)
			cfg := &config.Config{Repos: []config.RepoEntry{{Path: repo}}, WorktreeAutoPrune: tt.enabled}

			out := captureStdout(t, func() { autoPruneAfterSync(t.Context(), cfg, []string{repo}, nil, tt.dryRun) })

			if gone := !listed(t, repo, tree); gone != tt.removed {
				t.Errorf("worktree removed = %v, want %v (output %q)", gone, tt.removed, out)
			}
			if !strings.Contains(out, tt.wantOut) {
				t.Errorf("output = %q, want %q", out, tt.wantOut)
			}
		})
	}
}

func TestAutoPruneAfterSyncLeavesParkedWorktrees(t *testing.T) {
	repo, _ := prunableRepo(t)
	pushed := filepath.Join(filepath.Dir(repo), "app-pushed")
	for _, args := range [][]string{
		{"-C", repo, "worktree", "add", "-q", "-b", "open", pushed},
		{"-C", pushed, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "work"},
		{"-C", pushed, "push", "-q", "-u", "origin", "open"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	useRegistry(t, nil)
	cfg := &config.Config{Repos: []config.RepoEntry{{Path: repo}}, WorktreeAutoPrune: true}

	captureStdout(t, func() { autoPruneAfterSync(t.Context(), cfg, []string{repo}, nil, false) })

	if !listed(t, repo, pushed) {
		t.Error("a parked worktree was removed")
	}
}

// TestAutoPruneAfterSyncNeedsEveryRepository has a second tracked repository
// that git cannot list, so that a worktree of it may be inside the orphaned one.
// One whose directory is gone has none.
func TestAutoPruneAfterSyncNeedsEveryRepository(t *testing.T) {
	for name, broken := range map[string]bool{"cannot be listed": true, "is gone": false} {
		t.Run(name, func(t *testing.T) {
			repo, tree := prunableRepo(t)
			useRegistry(t, nil)
			other := filepath.Join(t.TempDir(), "other")
			if broken {
				if err := os.MkdirAll(filepath.Join(other, ".git"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			cfg := &config.Config{Repos: []config.RepoEntry{{Path: repo}, {Path: other}}, WorktreeAutoPrune: true}

			out := captureStdout(t, func() { autoPruneAfterSync(t.Context(), cfg, []string{repo}, nil, false) })

			if kept := listed(t, repo, tree); kept != broken {
				t.Errorf("worktree kept = %v, want %v (output %q)", kept, broken, out)
			}
			if broken && !strings.Contains(out, "the worktrees of "+other+" could not be listed") {
				t.Errorf("output = %q, want the reason", out)
			}
		})
	}
}

func TestSyncCommandPrunesAfterSyncing(t *testing.T) {
	for _, args := range [][]string{{"--all"}, {"app"}} {
		t.Run(args[0], func(t *testing.T) {
			repo, tree := prunableRepo(t)
			useRegistry(t, nil)
			cfg := &config.Config{Repos: []config.RepoEntry{{Path: repo}}, WorktreeAutoPrune: true}
			if err := config.Save(cfg); err != nil {
				t.Fatal(err)
			}
			cmd := syncCmd()
			cmd.SetArgs(args)

			out := captureStdout(t, func() {
				if err := cmd.Execute(); err != nil {
					t.Fatalf("sync: %v", err)
				}
			})

			if listed(t, repo, tree) {
				t.Errorf("the orphaned worktree is still listed (output %q)", out)
			}
		})
	}
}

// A repository whose sync fails keeps its worktrees. Its origin is gone, so the
// fetch fails.
func TestSyncCommandDoesNotPruneAFailedSync(t *testing.T) {
	for _, args := range [][]string{{"--all"}, {"app"}} {
		t.Run(args[0], func(t *testing.T) {
			repo, tree := prunableRepo(t)
			useRegistry(t, nil)
			if err := os.RemoveAll(filepath.Join(filepath.Dir(repo), "origin.git")); err != nil {
				t.Fatal(err)
			}
			cfg := &config.Config{Repos: []config.RepoEntry{{Path: repo}}, WorktreeAutoPrune: true}
			if err := config.Save(cfg); err != nil {
				t.Fatal(err)
			}
			cmd := syncCmd()
			cmd.SetArgs(args)
			cmd.SilenceErrors, cmd.SilenceUsage = true, true

			// The single form returns the failure as an error or prints it.
			out := captureStdout(t, func() { _ = cmd.Execute() })

			if !listed(t, repo, tree) {
				t.Errorf("a repository whose sync failed was pruned (output %q)", out)
			}
			if !strings.Contains(out, "not pruned, because its sync failed") {
				t.Errorf("output = %q, want the skip reported", out)
			}
		})
	}
}
