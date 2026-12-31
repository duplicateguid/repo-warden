package instructions

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

var testNow = time.Date(2026, 6, 30, 12, 0, 0, 0, time.UTC)

// fixture is a home directory with one repository in it, all under a temporary
// directory.
type fixture struct {
	t    *testing.T
	home string
	repo string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{t: t, home: home, repo: filepath.Join(home, "code", "app")}
	f.mkdir("code/app")
	return f
}

func (f fixture) path(rel string) string { return filepath.Join(f.home, filepath.FromSlash(rel)) }

func (f fixture) mkdir(rel string) {
	f.t.Helper()
	if err := os.MkdirAll(f.path(rel), 0o750); err != nil {
		f.t.Fatal(err)
	}
}

func (f fixture) write(rel, content string) {
	f.t.Helper()
	f.mkdir(filepath.ToSlash(filepath.Dir(rel)))
	if err := os.WriteFile(f.path(rel), []byte(content), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

// link makes rel a symlink to target.
func (f fixture) link(target, rel string) {
	f.t.Helper()
	f.mkdir(filepath.ToSlash(filepath.Dir(rel)))
	if err := os.Symlink(target, f.path(rel)); err != nil {
		f.t.Skipf("symlinks unavailable: %v", err)
	}
}

func (f fixture) discover() Report {
	return Discover(context.Background(), Options{
		Home:  f.home,
		Repos: []RepoInput{{ID: "app", Path: f.repo}},
		Now:   func() time.Time { return testNow },
	})
}

// file returns the report's file at rel, failing the test if there is none.
func (f fixture) file(r Report, rel string) File {
	f.t.Helper()
	i := slices.IndexFunc(r.Files, func(file File) bool { return file.Path() == f.path(rel) })
	if i < 0 {
		f.t.Fatalf("no file %s in report", rel)
	}
	return r.Files[i]
}

func (f fixture) absent(r Report, rel string) {
	f.t.Helper()
	if slices.ContainsFunc(r.Files, func(file File) bool { return file.Path() == f.path(rel) }) {
		f.t.Errorf("%s should not be listed", rel)
	}
}

// flat gives every rule the same budget of work.
func flat(budget int) func(Kind) int { return func(Kind) int { return budget } }

// testScope is a scope of the Broken rule, with the budget, for the repository
// at root.
func testScope(budget int, root string) *evalScope {
	return newEvalScope(useKey{KindBroken, "app"}, &scopeUse{m: newMeter(budget)}, root)
}

// fileRules are the rules that read files.
var fileRules = []Kind{KindBroken, KindDrift, KindRisk}

// used adds up what the rules that read files used for the repository.
func (e *evaluation) used(repoID string) (spent, calls int, over bool) {
	for _, kind := range fileRules {
		m := e.use(kind, repoID).m
		spent, calls, over = spent+m.spent, calls+m.calls, over || m.over()
	}
	return spent, calls, over
}
