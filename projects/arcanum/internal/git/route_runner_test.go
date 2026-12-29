package git

// A runner of its own for one test's repositories, which leaves those of the
// tests that run beside it to git.

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
)

// routes maps the temporary directory of a test to its Runner.
var routes sync.Map

type routedRunner struct{}

func (routedRunner) Run(ctx context.Context, repoPath string, args ...string) (string, error) {
	for dir := repoPath; ; dir = filepath.Dir(dir) {
		if r, ok := routes.Load(dir); ok {
			return r.(Runner).Run(ctx, repoPath, args...)
		}
		if dir == filepath.Dir(dir) {
			return execRunner{}.Run(ctx, repoPath, args...)
		}
	}
}

// routeRunner has r run the commands for every repository under t's temporary
// directories, until unroute is called or the test ends. Unlike useRunner it may
// be used by tests that run in parallel.
func routeRunner(t *testing.T, r Runner) (unroute func()) {
	t.Helper()
	root := filepath.Dir(t.TempDir())
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	// Git prints paths with their symlinks resolved.
	routes.Store(root, r)
	routes.Store(resolved, r)
	SetRunner(routedRunner{})
	unroute = func() {
		routes.Delete(root)
		routes.Delete(resolved)
	}
	t.Cleanup(unroute)
	return unroute
}

func TestRouteRunner(t *testing.T) {
	t.Parallel()
	mock := newMock(map[string]resp{})
	repo := filepath.Join(t.TempDir(), "repo")
	mock.responses[repo+" status"] = resp{output: "routed"}
	unroute := routeRunner(t, mock)

	if out, err := DefaultRunner().Run(t.Context(), repo, "status"); out != "routed" || err != nil {
		t.Errorf("Run() under the test's directory = %q, %v, want it routed", out, err)
	}
	unroute()
	if out, err := DefaultRunner().Run(t.Context(), repo, "status"); err == nil {
		t.Errorf("Run() after unroute = %q, want git to fail on a missing repository", out)
	}
}
