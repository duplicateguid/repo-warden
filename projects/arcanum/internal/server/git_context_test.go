package server

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
)

// contextRunner answers like adapterRecordingRunner and notes which commands
// were given a context that had ended. It notes those in repo only: a sync
// starts background work that can outlive the test that asked for it.
type contextRunner struct {
	repo   string
	mu     sync.Mutex
	answer adapterRecordingRunner
	ended  []string
	live   []string
}

func (r *contextRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if repoPath != r.repo {
		return r.answer.Run(ctx, repoPath, args...)
	}
	command := strings.Join(args, " ")
	if err := ctx.Err(); err != nil {
		r.ended = append(r.ended, command)
		return "", err
	}
	r.live = append(r.live, command)
	return r.answer.Run(ctx, repoPath, args...)
}

func useContextRunner(t *testing.T, repo string) *contextRunner {
	t.Helper()
	runner := &contextRunner{repo: repo}
	old := git.DefaultRunner()
	git.SetRunner(runner)
	t.Cleanup(func() { git.SetRunner(old) })
	return runner
}

func endedContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}

// TestGitContextOfARequest serves requests whose page is gone. What the user
// asked to change is still done, whole; what was only read is not.
func TestGitContextOfARequest(t *testing.T) {
	const base = "/api/repos/ID"
	tests := []struct {
		name, method, path, body string
		goesOn                   bool
	}{
		{name: "fetch", method: http.MethodPost, path: base + "/fetch", goesOn: true},
		{name: "pull", method: http.MethodPost, path: base + "/pull", goesOn: true},
		{name: "refresh branches", method: http.MethodPost, path: base + "/refresh-branches", goesOn: true},
		{name: "amend", method: http.MethodPost, path: base + "/amend", body: `{"message":"updated"}`, goesOn: true},
		{name: "sync", method: http.MethodPost, path: base + "/sync", goesOn: true},
		{name: "sync all", method: http.MethodPost, path: "/api/sync", goesOn: true},
		{name: "switch to SSH", method: http.MethodPost, path: base + "/switch-to-ssh", goesOn: true},
		{name: "remove a worktree", method: http.MethodDelete, path: base + "/worktrees", body: `{"path":"/gone"}`, goesOn: true},
		{name: "refresh the familiars", method: http.MethodPost, path: "/api/familiars/refresh", goesOn: true},
		{name: "status", method: http.MethodGet, path: base + "/status"},
		{name: "list", method: http.MethodGet, path: "/api/repos"},
		{name: "worktrees", method: http.MethodGet, path: base + "/worktrees"},
		{name: "last commit", method: http.MethodGet, path: base + "/last-commit"},
		{name: "golem stats", method: http.MethodGet, path: base + "/golem-stats"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := t.TempDir()
			runner := useContextRunner(t, repo)
			s := newFamServer(t, defaultGitService{}, &fakeSource{})
			s.cfg.Repos = []config.RepoEntry{{Path: repo}}

			req := httptest.NewRequestWithContext(endedContext(t), tt.method,
				strings.Replace(tt.path, "ID", git.PathToID(repo), 1), strings.NewReader(tt.body))
			req.Host = "localhost"
			req.Header.Set("Content-Type", mimeApplicationJSON)
			s.Handler().ServeHTTP(httptest.NewRecorder(), req)

			runner.mu.Lock()
			defer runner.mu.Unlock()
			if tt.goesOn && (len(runner.live) == 0 || len(runner.ended) != 0) {
				t.Errorf("git ran %q, and with an ended context %q; want it to go on", runner.live, runner.ended)
			}
			if !tt.goesOn && (len(runner.ended) == 0 || len(runner.live) != 0) {
				t.Errorf("git ran %q, and with an ended context %q; want it to end", runner.live, runner.ended)
			}
		})
	}
}

// TestLoadWorktreesOfAnEndedRequest checks that a listing that was cut short is
// not remembered as a repository without worktrees.
func TestLoadWorktreesOfAnEndedRequest(t *testing.T) {
	useGitHubRunner(t)
	tests := []struct {
		name string
		list func(cancel context.CancelFunc) ([]git.WorktreeInfo, error)
	}{
		{name: "during the listing", list: func(cancel context.CancelFunc) ([]git.WorktreeInfo, error) {
			cancel()
			return nil, context.Canceled
		}},
		{name: "after the listing", list: func(cancel context.CancelFunc) ([]git.WorktreeInfo, error) {
			cancel()
			return famWorktrees(), nil
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			g := newFamGit()
			g.listWorktrees = func(string) ([]git.WorktreeInfo, error) { return tt.list(cancel) }
			s := newFamServer(t, g, &fakeSource{})
			var log bytes.Buffer
			s.logWriter = &log

			if _, err := s.loadWorktrees(ctx, famRepo); !errors.Is(err, context.Canceled) {
				t.Errorf("loadWorktrees() error = %v, want the cancellation", err)
			}
			s.loadAndLog(ctx, famRepo)
			if state, known := s.familiars.cache.Get(famRepo); known {
				t.Errorf("remembered %+v", state)
			}
			if log.Len() != 0 {
				t.Errorf("log = %q, want nothing about a request that ended", log.String())
			}
		})
	}
}

func TestCurrentBranchForAScan(t *testing.T) {
	repo := t.TempDir()
	useContextRunner(t, repo)
	if got := currentBranch(t.Context(), repo); got != "main" {
		t.Errorf("currentBranch() = %q, want main", got)
	}
	if got := currentBranch(endedContext(t), repo); got != "unknown" {
		t.Errorf("currentBranch() without an answer = %q, want unknown", got)
	}
}
