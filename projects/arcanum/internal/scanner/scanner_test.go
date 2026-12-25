package scanner

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func TestShouldSkipDir(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{".", false},
		{".git", false},
		{".hidden", true},
		{"node_modules", true},
		{"vendor", true},
		{".cache", true},
		{"src", false},
		{"myproject", false},
		{"__pycache__", true},
		{"dist", true},
		{"build", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shouldSkipDir(tt.name); got != tt.want {
				t.Errorf("shouldSkipDir(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

func TestIsGitRepo(t *testing.T) {
	t.Run("dir with .git subdir", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		if !isGitRepo(dir) {
			t.Error("expected true for dir with .git subdir")
		}
	})

	t.Run("dir without .git", func(t *testing.T) {
		dir := t.TempDir()
		if isGitRepo(dir) {
			t.Error("expected false for dir without .git")
		}
	})

	t.Run(".git is a file not dir", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: ../other"), 0o644); err != nil {
			t.Fatal(err)
		}
		if isGitRepo(dir) {
			t.Error("expected false when .git is a file")
		}
	})
}

// mkGitRepo creates a directory with a .git subdirectory inside root.
func mkGitRepo(t *testing.T, root string, relPath string) string {
	t.Helper()
	dir := filepath.Join(root, relPath)
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// mkWorktree creates a directory with a .git gitlink file (a linked worktree).
func mkWorktree(t *testing.T, root string, relPath string) string {
	t.Helper()
	dir := filepath.Join(root, relPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git"), []byte("gitdir: /somewhere/.git/worktrees/wt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestIsWorktree(t *testing.T) {
	t.Run("gitlink file", func(t *testing.T) {
		dir := mkWorktree(t, t.TempDir(), "wt")
		if !isWorktree(dir) {
			t.Error("expected true for dir with .git gitlink file")
		}
	})
	t.Run("plain .git dir is not a worktree", func(t *testing.T) {
		dir := mkGitRepo(t, t.TempDir(), "repo")
		if isWorktree(dir) {
			t.Error("expected false for dir with .git directory")
		}
	})
	t.Run(".git file without gitdir prefix", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".git"), []byte("garbage"), 0o644); err != nil {
			t.Fatal(err)
		}
		if isWorktree(dir) {
			t.Error("expected false for non-gitlink .git file")
		}
	})
}

func TestScan_SkipsWorktrees(t *testing.T) {
	root := t.TempDir()
	repo1 := mkGitRepo(t, root, "repo1")
	mkWorktree(t, root, "repo1-feature")

	repos, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 1 || repos[0] != repo1 {
		t.Errorf("got %v, want [%s] (worktree should be skipped)", repos, repo1)
	}
}

func TestScan_FindsRepos(t *testing.T) {
	root := t.TempDir()
	repo1 := mkGitRepo(t, root, "repo1")
	repo2 := mkGitRepo(t, root, "repo2")
	os.MkdirAll(filepath.Join(root, "notarepo"), 0o755)

	repos, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}

	sort.Strings(repos)
	want := []string{repo1, repo2}
	sort.Strings(want)

	if len(repos) != len(want) {
		t.Fatalf("got %d repos %v, want %d %v", len(repos), repos, len(want), want)
	}
	for i := range want {
		if repos[i] != want[i] {
			t.Errorf("repos[%d] = %q, want %q", i, repos[i], want[i])
		}
	}
}

func TestScan_SkipsNodeModules(t *testing.T) {
	root := t.TempDir()
	repo1 := mkGitRepo(t, root, "repo1")
	mkGitRepo(t, root, "node_modules/hidden-repo")

	repos, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}

	if len(repos) != 1 || repos[0] != repo1 {
		t.Errorf("got %v, want [%s]", repos, repo1)
	}
}

func TestScan_SkipsHiddenDirs(t *testing.T) {
	root := t.TempDir()
	repo1 := mkGitRepo(t, root, "repo1")
	mkGitRepo(t, root, ".hidden/hidden-repo")

	repos, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}

	if len(repos) != 1 || repos[0] != repo1 {
		t.Errorf("got %v, want [%s]", repos, repo1)
	}
}

func TestScan_SkipsNestedRepos(t *testing.T) {
	root := t.TempDir()
	parent := mkGitRepo(t, root, "parent")
	mkGitRepo(t, root, "parent/child")

	repos, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}

	if len(repos) != 1 || repos[0] != parent {
		t.Errorf("got %v, want [%s]", repos, parent)
	}
}

func TestScan_EmptyDir(t *testing.T) {
	root := t.TempDir()

	repos, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}

	if len(repos) != 0 {
		t.Errorf("got %v, want empty slice", repos)
	}
}

func TestScan_NonExistentDir(t *testing.T) {
	repos, err := Scan(filepath.Join(t.TempDir(), "does-not-exist"))
	// The walk callback returns nil on error, so WalkDir does not
	// propagate the missing-root error. We accept either an error
	// or an empty result.
	if err != nil {
		return // acceptable: implementation may propagate the error
	}
	if len(repos) != 0 {
		t.Errorf("expected empty repos for non-existent dir, got %v", repos)
	}
}

func TestScan_ReturnsAbsolutePaths(t *testing.T) {
	root := t.TempDir()
	mkGitRepo(t, root, "myrepo")

	repos, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}

	for _, p := range repos {
		if !filepath.IsAbs(p) {
			t.Errorf("path %q is not absolute", p)
		}
	}
}

func TestScanRejectsUnavailableRoot(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "plain-file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, root := range map[string]string{"missing": filepath.Join(dir, "nope"), "not a directory": file} {
		t.Run(name, func(t *testing.T) {
			repos, err := Scan(root)
			if !errors.Is(err, ErrRootUnavailable) {
				t.Fatalf("Scan() error = %v, want ErrRootUnavailable", err)
			}
			if repos != nil {
				t.Errorf("Scan() repos = %v, want nil", repos)
			}
		})
	}
}
