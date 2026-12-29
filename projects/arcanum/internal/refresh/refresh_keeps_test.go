package refresh

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/git"
)

// newBehindEnv makes a clone whose main is one commit behind: the upstream
// changes `file` and adds `.env`, which the clone ignores.
func newBehindEnv(t *testing.T) (upstream, repo string) {
	t.Helper()
	for name, value := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "Test", "GIT_AUTHOR_EMAIL": "test@example.com",
		"GIT_COMMITTER_NAME": "Test", "GIT_COMMITTER_EMAIL": "test@example.com",
	} {
		t.Setenv(name, value)
	}
	root := t.TempDir()
	upstream, repo = filepath.Join(root, "upstream"), filepath.Join(root, "repo")
	runGit(t, root, "init", "-b", "main", upstream)
	writeFile(t, filepath.Join(upstream, "file"), "one\n", 0o600)
	writeFile(t, filepath.Join(upstream, "other"), "one\n", 0o600)
	runGit(t, upstream, "add", "-A")
	runGit(t, upstream, "commit", "-m", "first")
	runGit(t, root, "clone", upstream, repo)
	writeFile(t, filepath.Join(upstream, "file"), "two\n", 0o600)
	writeFile(t, filepath.Join(upstream, ".env"), "theirs\n", 0o600)
	runGit(t, upstream, "add", "-A")
	runGit(t, upstream, "commit", "-m", "second")
	return upstream, repo
}

func TestRefreshKeepsWhatIsNotCommitted(t *testing.T) {
	tests := []struct {
		name    string
		setUp   func(t *testing.T, repo string)
		status  BranchStatus
		detail  string
		content map[string]string
	}{
		{
			name: "an ignored file where the update adds one",
			setUp: func(t *testing.T, repo string) {
				writeFile(t, filepath.Join(repo, ".git", "info", "exclude"), ".env\n", 0o600)
				writeFile(t, filepath.Join(repo, ".env"), "mine\n", 0o600)
			},
			status:  StatusError,
			detail:  "then try again: .env",
			content: map[string]string{".env": "mine\n", "file": "one\n"},
		},
		{
			name: "a merge option that drops the update",
			setUp: func(t *testing.T, repo string) {
				runGit(t, repo, "config", "branch.main.mergeOptions", "-s ours")
				runGit(t, repo, "config", "pull.twohead", "ours")
			},
			status:  StatusUpdated,
			content: map[string]string{".env": "theirs\n", "file": "two\n"},
		},
		{
			name: "a tag named like the branch",
			setUp: func(t *testing.T, repo string) {
				runGit(t, repo, "tag", "main")
				runGit(t, repo, "config", "branch.main.mergeOptions", "-s ours")
			},
			status:  StatusUpdated,
			content: map[string]string{".env": "theirs\n", "file": "two\n"},
		},
		{
			name: "uncommitted changes that do not overlap",
			setUp: func(t *testing.T, repo string) {
				writeFile(t, filepath.Join(repo, "other"), "edited\n", 0o600)
			},
			status:  StatusUpdated,
			content: map[string]string{"other": "edited\n", "file": "two\n"},
		},
		{
			name: "uncommitted changes that overlap",
			setUp: func(t *testing.T, repo string) {
				writeFile(t, filepath.Join(repo, "file"), "edited\n", 0o600)
			},
			status:  StatusError,
			detail:  "then try again: file",
			content: map[string]string{"file": "edited\n"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			upstream, repo := newBehindEnv(t)
			tt.setUp(t, repo)
			result := RefreshRepo(t.Context(), repo, git.DefaultRunner())
			if len(result.Branches) != 1 {
				t.Fatalf("result = %+v", result)
			}
			branch := result.Branches[0]
			if branch.Status != tt.status || !strings.Contains(branch.Detail, tt.detail) {
				t.Errorf("branch = %+v, want status %d with %q", branch, tt.status, tt.detail)
			}
			for name, want := range tt.content {
				if got, err := os.ReadFile(filepath.Join(repo, name)); err != nil || string(got) != want {
					t.Errorf("%s = %q, %v, want %q", name, got, err, want)
				}
			}
			moved := runGit(t, repo, "rev-parse", "HEAD") == runGit(t, upstream, "rev-parse", "HEAD")
			if moved != (tt.status == StatusUpdated) {
				t.Errorf("branch moved = %v", moved)
			}
		})
	}
}
