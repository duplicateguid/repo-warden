package proposal

import (
	"os"
	"path/filepath"
	"testing"
)

// respelling is a write whose file, or a directory above it, is spelled in another
// case by the time it is undone.
type respelling struct {
	name   string
	repoID string
	// listed is the file as the report has it, and was as the disk does.
	listed, was string
	removed     bool
	// since is what happens to the names before Undo, and after is where the old
	// text has to be then.
	since func(f *fixture)
	after string
}

const (
	styleListed = "code/app/docs/Style.md"
	githubWas   = "code/app/.GitHub/copilot-instructions.md"
)

// renamed renames by way of a third name: a disk that ignores case leaves the
// name as it is when it is renamed to another case of itself.
func renamed(from, to string) func(f *fixture) {
	return func(f *fixture) {
		f.rename(from, from+".moving")
		f.rename(from+".moving", to)
	}
}

func gone(rel string) func(f *fixture) {
	return func(f *fixture) { f.remove(rel) }
}

var respellings = []respelling{
	{name: "the emptied directory of a removed file is gone", repoID: appID,
		listed: repoCopilot, was: githubWas, removed: true,
		since: gone("code/app/.GitHub"), after: githubWas},
	{name: "a directory that the report spells otherwise is gone", repoID: appID,
		listed: "code/app/Docs/a.md", was: "code/app/docs/a.md", removed: true,
		since: gone("code/app/docs"), after: "code/app/docs/a.md"},
	{name: "the file is renamed", repoID: appID,
		listed: styleListed, was: styleListed,
		since: renamed(styleListed, "code/app/docs/style.md"), after: "code/app/docs/style.md"},
	{name: "the directory is renamed", repoID: appID,
		listed: styleListed, was: styleListed,
		since: renamed("code/app/docs", "code/app/Docs"), after: "code/app/Docs/Style.md"},
	{name: "the directory of a removed file is renamed", repoID: appID,
		listed: styleListed, was: styleListed, removed: true,
		since: renamed("code/app/docs", "code/app/Docs"), after: "code/app/Docs/Style.md"},
	{name: "a directory above the repository is renamed", repoID: appID,
		listed: styleListed, was: styleListed,
		since: renamed("code", "Code"), after: "Code/app/docs/Style.md"},
	{name: "a directory above a removed file's repository is renamed", repoID: appID,
		listed: styleListed, was: styleListed, removed: true,
		since: renamed("code", "Code"), after: "Code/app/docs/Style.md"},
	{name: "the directory of a user's rule is renamed",
		listed: ruleA, was: ruleA,
		since: renamed(".claude/rules", ".claude/Rules"), after: ".claude/Rules/a.md"},
}

// applied writes the change of tt on a lenient disk, and returns what undoing it
// goes by.
func (tt *respelling) applied(t *testing.T) (*fixture, Env, string) {
	t.Helper()
	f := newFixture(t)
	if tt.repoID != "" {
		rel, err := filepath.Rel("code/app", tt.listed)
		f.must(err)
		f.write(claudePath, "@"+filepath.ToSlash(rel)+"\n")
	}
	f.write(tt.listed, oldText)
	env := f.env()
	if tt.was != tt.listed {
		f.remove(filepath.ToSlash(filepath.Dir(tt.listed)))
		f.write(tt.was, oldText)
	}
	lenient(t)
	c := f.change(tt.listed, newText)
	if tt.removed {
		c = f.removal(tt.listed)
	}
	p, err := f.store.Create(draft(tt.repoID, c), env)
	f.must(err)
	_, err = f.store.Apply(p.ID, env)
	f.must(err)
	return f, env, p.ID
}

func TestW4_UndoOfWhatIsSpelledAnewInAnotherCase(t *testing.T) {
	for _, tt := range respellings {
		t.Run(tt.name, func(t *testing.T) {
			f, env, id := tt.applied(t)
			tt.since(f)
			d, err := f.store.Detail(id, env)
			f.must(err)
			if d.Problem != "" {
				t.Errorf("problem = %q", d.Problem)
			}
			p, err := f.store.Undo(id, env)
			f.must(err)
			if p.Status != StatusUndone {
				t.Errorf("status = %s", p.Status)
			}
			f.holds(tt.after, oldText)
			f.noLeftovers()
		})
	}
}

// Another spelling is not another place: what stands for the recorded one now is
// checked as any file that is written.
func TestW4_UndoOfWhatIsSpelledAnewIsChecked(t *testing.T) {
	tests := []struct {
		name  string
		since func(f *fixture)
		want  error
		kept  string
	}{
		{"it is in another repository now", func(f *fixture) {
			renamed("code/app/docs", "code/app/Docs")(f)
			f.mkdir("code/app/Docs/.git")
		}, ErrRefused, "code/app/Docs/Style.md"},
		{"it is reached by a link now", func(f *fixture) {
			f.rename("code/app/docs", "code/app/other")
			f.link("other", "code/app/docs")
		}, ErrStale, "code/app/other/Style.md"},
		{"it holds another text", func(f *fixture) {
			renamed("code/app/docs", "code/app/Docs")(f)
			f.write("code/app/Docs/Style.md", secret)
		}, ErrStale, "code/app/Docs/Style.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			change := respelling{repoID: appID, listed: styleListed, was: styleListed}
			f, env, id := change.applied(t)
			tt.since(f)
			held := newText
			if tt.name == "it holds another text" {
				held = secret
			}
			_, err := f.store.Undo(id, env)
			wantErr(t, err, tt.want)
			f.holds(tt.kept, held)
		})
	}
}

// A user's file that a link leads into a repository is checked by way of that link.
func TestW4_UndoThroughALinkOfWhatIsSpelledAnew(t *testing.T) {
	const target = "dots/docs/x.md"
	f := newFixture(t)
	f.write(target, oldText)
	f.link("../../"+target, ruleA)
	env := f.env()
	lenient(t)
	p, err := f.store.Create(draft("", f.change(ruleA, newText)), env)
	f.must(err)
	_, err = f.store.Apply(p.ID, env)
	f.must(err)
	renamed("dots/docs", "dots/Docs")(f)
	_, err = f.store.Undo(p.ID, env)
	f.must(err)
	f.holds("dots/Docs/x.md", oldText)
}

// On a disk that tells cases apart the other name is another file, and gone is
// gone.
func TestW4_UndoOfWhatIsRenamedOnAStrictDisk(t *testing.T) {
	f := newFixture(t)
	f.write(claudePath, "@docs/Style.md\n")
	f.write(styleListed, oldText)
	if _, err := os.Lstat(f.path("code/app/DOCS")); err == nil {
		t.Skip("this disk ignores case")
	}
	p := f.create(appID, f.change(styleListed, newText))
	f.apply(p.ID)
	renamed(styleListed, "code/app/docs/style.md")(f)
	_, err := f.store.Undo(p.ID, f.env())
	wantErr(t, err, ErrStale)
	f.holds("code/app/docs/style.md", newText)
}
