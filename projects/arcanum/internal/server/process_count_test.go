package server

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/testenv/gitfixture"
)

// countingRunner counts the git commands package git starts, and runs them.
type countingRunner struct {
	inner git.Runner
	calls atomic.Int64
}

func (c *countingRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	c.calls.Add(1)
	return c.inner.Run(ctx, repoPath, args...)
}

// processCounter counts the git and gh processes that requests start.
type processCounter struct {
	git   *countingRunner
	ghLog string
}

// countingGH answers every search with no pull requests and every `pr view`
// with "none", and notes each call in the file it is formatted with.
const countingGH = `#!/bin/sh
echo "$1 $2" >> '%s'
case "$1 $2" in
  "api graphql") echo '{"data":{"search":{"nodes":[]}}}' ;;
  *) echo "no pull requests found for branch" >&2; exit 1 ;;
esac
`

func newProcessCounter(t *testing.T) *processCounter {
	t.Helper()
	dir := t.TempDir()
	c := &processCounter{git: &countingRunner{inner: git.DefaultRunner()}, ghLog: filepath.Join(dir, "gh.log")}
	gh := writeExecutable(t, dir, "gh", strings.Replace(countingGH, "%s", c.ghLog, 1))

	original := lookPathFn
	t.Cleanup(func() {
		lookPathFn = original
		git.SetRunner(nil)
	})
	lookPathFn = func(string, string) (string, error) { return gh, nil }
	git.SetRunner(c.git)
	return c
}

// during returns how many git and gh processes request started.
func (c *processCounter) during(t *testing.T, request func()) (gitCalls, ghCalls int) {
	t.Helper()
	gitBefore, ghBefore := int(c.git.calls.Load()), c.ghCalls(t)
	request()
	return int(c.git.calls.Load()) - gitBefore, c.ghCalls(t) - ghBefore
}

func (c *processCounter) ghCalls(t *testing.T) int {
	t.Helper()
	data, err := os.ReadFile(c.ghLog)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(data), "\n")
}

const (
	listTarget   = "/api/repos"
	prsTarget    = "/api/prs"
	cardTarget   = "/api/repos/{id}/pr?branch=main"
	badgesTarget = "/api/prs/badges"
)

// TestProcessCounts records what the dashboard's main requests cost. Read the
// numbers with `go test -run TestProcessCounts -v`. Each limit is what was
// measured when it was written: a change that needs fewer may lower it, and one
// that needs more has to say why.
func TestProcessCounts(t *testing.T) {
	// The plain repository has no linked worktree, the busy one has two.
	plain, busy := gitfixture.Repo(t, 0), gitfixture.Repo(t, 2)

	cases := []struct {
		name   string
		repo   string
		target string
		// warmUp is requested first, uncounted, to fill the caches.
		warmUp []string
		maxGit int
		maxGH  int
	}{
		{name: "repos, per plain repository", repo: plain, target: listTarget, maxGit: 4, maxGH: 0},
		{name: "repos, per repository with 2 linked worktrees", repo: busy, target: listTarget, maxGit: 12, maxGH: 0},
		{name: "prs, cold cache, 1 repository", repo: plain, target: prsTarget, maxGit: 1, maxGH: 3},
		{name: "prs, cold cache, listed repository", repo: plain, target: prsTarget, warmUp: []string{listTarget}, maxGit: 0, maxGH: 3},
		{name: "prs, warm cache, 1 repository", repo: plain, target: prsTarget, warmUp: []string{prsTarget}, maxGit: 1, maxGH: 0},
		{name: "prs, warm cache, listed repository", repo: plain, target: prsTarget, warmUp: []string{listTarget, prsTarget}, maxGit: 0, maxGH: 0},
		{name: "card mount, plain repository", repo: plain, target: cardTarget, warmUp: []string{listTarget, prsTarget}, maxGit: 0, maxGH: 1},
		{name: "card mount, 2 linked worktrees", repo: busy, target: cardTarget, warmUp: []string{listTarget, prsTarget}, maxGit: 0, maxGH: 1},
		{name: "card mount again", repo: busy, target: cardTarget, warmUp: []string{listTarget, prsTarget, cardTarget}, maxGit: 0, maxGH: 0},
		{name: "card mount before the list", repo: plain, target: cardTarget, maxGit: 1, maxGH: 1},
		{name: "badges, all cards", repo: busy, target: badgesTarget, warmUp: []string{listTarget, prsTarget, cardTarget}, maxGit: 0, maxGH: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			counter := newProcessCounter(t)
			srv := NewWithDeps(&config.Config{Repos: []config.RepoEntry{{Path: tc.repo}}}, defaultGitService{},
				&mockScanner{}, func(*config.Config) error { return nil },
				WithSecurityDir(t.TempDir()), WithPluginDirs(t.TempDir(), t.TempDir()), WithSessionDir(t.TempDir()))
			t.Cleanup(srv.Close)
			get := func(target string) {
				target = strings.Replace(target, "{id}", git.PathToID(tc.repo), 1)
				requireStatus(t, serveRecorder(srv, http.MethodGet, target, ""), http.StatusOK)
			}
			for _, target := range tc.warmUp {
				get(target)
			}

			gitCalls, ghCalls := counter.during(t, func() { get(tc.target) })

			t.Logf("GET %s: %d git, %d gh", tc.target, gitCalls, ghCalls)
			// A limit of 0 would also be met by a counter that counts nothing.
			if tc.maxGit > 0 && gitCalls == 0 {
				t.Error("no git command was counted")
			}
			if gitCalls > tc.maxGit || ghCalls > tc.maxGH {
				t.Errorf("started %d git and %d gh processes, limits %d and %d", gitCalls, ghCalls, tc.maxGit, tc.maxGH)
			}
		})
	}
}
