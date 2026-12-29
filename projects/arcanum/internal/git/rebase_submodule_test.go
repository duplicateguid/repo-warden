package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// bump commits a move of the submodule at name in dir.
func bump(t *testing.T, dir, name, to string) {
	t.Helper()
	gitRun(t, dir, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat(to, 40)+","+name)
	if err := os.MkdirAll(filepath.Join(dir, name), 0o750); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "-c", "submodule."+name+".ignore=none", "commit", "-q", "-m", "bump "+name+" to "+to)
}

// With ignore=all git takes two commits that only move submodules for the same
// patch, and a rebase drops the one of the branch.
func TestRebaseKeepsACommitOfAnIgnoredSubmodule(t *testing.T) {
	t.Parallel()
	const modules = "[submodule \"sub\"]\n\tpath = sub\n\turl = ../sub\n%[1]s[submodule \"other\"]\n\tpath = other\n\turl = ../other\n%[1]s"
	const ignoreAll = "\tignore = all\n"
	updates := map[string]func(ctx context.Context, repo string) error{
		"sync": func(ctx context.Context, repo string) error { _, err := SyncRepo(ctx, repo); return err },
		"pull": Pull,
	}
	for _, where := range []string{".gitmodules", "config"} {
		for name, update := range updates {
			t.Run(name+", set in "+where, func(t *testing.T) {
				t.Parallel()
				e := newSharedBranchEnv(t)
				e.toMain()
				inFile := ""
				if where == ".gitmodules" {
					inFile = ignoreAll
				}
				writeAndCommit(t, e.mine, ".gitmodules", strings.ReplaceAll(modules, "%[1]s", inFile), "modules")
				bump(t, e.mine, "sub", "a")
				bump(t, e.mine, "other", "a")
				gitRun(t, e.mine, "push", "-q", "origin", "main")
				gitRun(t, e.mine, "checkout", "-q", "-B", sharedBranch)
				gitRun(t, e.mine, "push", "-q", "--force", "origin", sharedBranch)
				bump(t, e.mine, "sub", "b")
				gitRun(t, e.mine, "push", "-q", "origin", sharedBranch)
				gitRun(t, e.theirs, "checkout", "-q", "main")
				gitRun(t, e.theirs, "pull", "-q", "--ff-only")
				bump(t, e.theirs, "other", "c")
				gitRun(t, e.theirs, "push", "-q", "origin", "main")
				if where == "config" {
					e.configure("submodule.sub.ignore=all", "submodule.other.ignore=all")
				}
				if name == "pull" {
					gitRun(t, e.mine, "branch", "-u", "origin/main")
					e.configure(pullOnto)
				}

				if err := update(t.Context(), e.mine); err != nil {
					t.Fatal(err)
				}

				log := gitRun(t, e.mine, "log", "--format=%s")
				for _, want := range []string{"bump sub to b", "bump other to c"} {
					if !strings.Contains(log, want) {
						t.Errorf("%q is not in the branch:\n%s", want, log)
					}
				}
				if name == "sync" {
					if got := gitBare(t, e.remote, "log", "--format=%s", sharedBranch); !strings.Contains(got, "bump sub to b") {
						t.Errorf("the commit is gone from origin:\n%s", got)
					}
				}
			})
		}
	}
}

// -c cannot name a setting with = in it, so such a branch is not rebased.
func TestRebaseWithAnIgnoreSettingThatStays(t *testing.T) {
	t.Parallel()
	e := newSharedBranchEnv(t)
	writeAndCommit(t, e.mine, fileMine, "mine\n", "own change")
	e.advanceMain()
	e.configure("submodule.a.ignore=all")
	gitRun(t, e.mine, "config", "--rename-section", "submodule.a", "submodule.a=b")
	before := e.head()

	result := e.assertSynced(SyncStatusSkipped)

	if !strings.Contains(result.Detail, "a=b") || e.head() != before {
		t.Errorf("detail = %q, moved = %v", result.Detail, e.head() != before)
	}
}
