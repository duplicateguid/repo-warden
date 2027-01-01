package proposal

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/instructions"
)

const (
	appID   = "app"
	dotsID  = "dots"
	oldText = "Use tabs.\nBe brief.\n"
	newText = "Use tabs.\nBe very brief.\n"
	secret  = "top secret\n"
)

// fixture is a home directory with two tracked repositories, code/app and dots,
// all under a temporary directory.
type fixture struct {
	t     *testing.T
	home  string
	store *Store
	// held are the repositories that were held, and rebuilt how often a report was
	// asked for.
	held    []string
	rebuilt int
	holdErr error
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, home: home, store: NewStoreWithDir(filepath.Join(home, "state"))}
	for _, dir := range []string{"code/app/.git", "dots/.git", ".claude", ".copilot", "outside"} {
		f.mkdir(dir)
	}
	return f
}

func (f *fixture) path(rel string) string { return filepath.Join(f.home, filepath.FromSlash(rel)) }

func (f *fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) mkdir(rel string) {
	f.t.Helper()
	f.must(os.MkdirAll(f.path(rel), 0o755))
}

func (f *fixture) write(rel, content string) {
	f.t.Helper()
	f.mkdir(filepath.ToSlash(filepath.Dir(rel)))
	f.must(os.WriteFile(f.path(rel), []byte(content), 0o644))
}

func (f *fixture) link(target, rel string) {
	f.t.Helper()
	f.mkdir(filepath.ToSlash(filepath.Dir(rel)))
	f.must(os.Symlink(target, f.path(rel)))
}

func (f *fixture) remove(rel string) {
	f.t.Helper()
	f.must(os.RemoveAll(f.path(rel)))
}

func (f *fixture) rename(from, to string) {
	f.t.Helper()
	f.must(os.Rename(f.path(from), f.path(to)))
}

// holds checks what the file at rel holds; an empty text stands for no file.
func (f *fixture) holds(rel, want string) {
	f.t.Helper()
	data, err := os.ReadFile(f.path(rel))
	if want == "" {
		if _, err := os.Lstat(f.path(rel)); !errors.Is(err, fs.ErrNotExist) {
			f.t.Errorf("%s is there, holding %q", rel, data)
		}
		return
	}
	if err != nil || string(data) != want {
		f.t.Errorf("%s holds %q (%v), want %q", rel, data, err, want)
	}
}

// noLeftovers checks that no temporary file stayed anywhere.
func (f *fixture) noLeftovers() {
	f.t.Helper()
	f.must(filepath.WalkDir(f.home, func(path string, _ fs.DirEntry, err error) error {
		if strings.HasSuffix(path, tempSuffix) {
			f.t.Errorf("%s was left", path)
		}
		return err
	}))
}

// env looks at the files now, and returns what a request would have.
func (f *fixture) env() Env {
	opts := instructions.Options{Home: f.home, Repos: []instructions.RepoInput{
		{ID: appID, Path: f.path("code/app")}, {ID: dotsID, Path: f.path("dots")},
	}}
	return Env{
		Report: instructions.Build(context.Background(), opts), Home: f.home, ToolDirs: opts.ToolDirs(),
		Hold: func(repoPath string, change func() error) error {
			if f.holdErr != nil {
				return f.holdErr
			}
			f.held = append(f.held, repoPath)
			return change()
		},
		Rebuild: func() { f.rebuilt++ },
	}
}

func (f *fixture) id(rel string) string { return instructions.FileIDOf(f.path(rel)) }

// change replaces the text of the file at rel, which holds oldText.
func (f *fixture) change(rel, text string) Change {
	return Change{FileID: f.id(rel), Text: text, OldHash: HashOf([]byte(oldText))}
}

func (f *fixture) removal(rel string) Change {
	return Change{FileID: f.id(rel), Remove: true, OldHash: HashOf([]byte(oldText))}
}

func creation(place Place, ruleName string) Change {
	return Change{Place: place, RuleName: ruleName, Text: newText, OldHash: Absent}
}

func draft(repoID string, changes ...Change) Draft {
	return Draft{RepoID: repoID, Reason: "Shorter.", Pass: "tighten", Tool: instructions.ToolClaude, Changes: changes}
}

func (f *fixture) create(repoID string, changes ...Change) Proposal {
	f.t.Helper()
	p, err := f.store.Create(draft(repoID, changes...), f.env())
	f.must(err)
	return p
}

func (f *fixture) apply(id string) {
	f.t.Helper()
	p, err := f.store.Apply(id, f.env())
	if err != nil || p.Status != StatusApplied {
		f.t.Fatalf("apply: %s, %v", p.Status, err)
	}
	f.noLeftovers()
}

func (f *fixture) undo(id string) {
	f.t.Helper()
	p, err := f.store.Undo(id, f.env())
	if err != nil || p.Status != StatusUndone {
		f.t.Fatalf("undo: %s, %v", p.Status, err)
	}
	f.noLeftovers()
}

func (f *fixture) status(id string, want Status) {
	f.t.Helper()
	p, err := f.store.Get(id)
	if err != nil || p.Status != want {
		f.t.Errorf("status = %s (%v), want %s", p.Status, err, want)
	}
}

func (f *fixture) copies() []string {
	f.t.Helper()
	names, err := filepath.Glob(filepath.Join(f.store.copies.dir, "*"))
	f.must(err)
	return names
}

func wantErr(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
}
