package proposal

import (
	"os"
	"testing"
)

const docsPath = "code/app/docs/AGENTS.md"

// moveAndLink moves the directory at rel to to, and puts a link to it in its place.
func (f *fixture) moveAndLink(rel, to string) {
	f.t.Helper()
	f.mkdir(to + "/..")
	f.rename(rel, to)
	f.link(f.path(to), rel)
}

// The repository, or what is above it, becomes a link to a place that holds the
// same files.
func TestW2_RepositoryRootSwapped(t *testing.T) {
	tests := []struct {
		name, rel, to, moved string
		want                 error
	}{
		{"the root", "code/app", "outside/app", "outside/app", ErrStale},
		{"the parent of the root", "code", "outside/code", "outside/code/app", ErrStale},
		{"the root into another .git", "code/app", "dots/.git/app", "dots/.git/app", ErrRefused},
	}
	changes := map[string]func(f *fixture) Change{
		"a change":   func(f *fixture) Change { return f.change(docsPath, newText) },
		"a new file": func(*fixture) Change { return creation(PlaceRepoAgents, "") },
		"a removal":  func(f *fixture) Change { return f.removal(docsPath) },
	}
	for _, tt := range tests {
		for name, change := range changes {
			t.Run(tt.name+", "+name, func(t *testing.T) {
				f := newFixture(t)
				f.write(docsPath, oldText)
				p := f.create(appID, change(f))
				env := f.env()
				f.moveAndLink(tt.rel, tt.to)
				for _, env := range []Env{env, f.env()} {
					_, err := f.store.Apply(p.ID, env)
					wantErr(t, err, tt.want)
				}
				f.holds(tt.moved+"/docs/AGENTS.md", oldText)
				f.holds(tt.moved+"/AGENTS.md", "")
				f.status(p.ID, StatusOpen)
			})
			t.Run(tt.name+" during apply, "+name, func(t *testing.T) {
				f := newFixture(t)
				f.write(docsPath, oldText)
				p := f.create(appID, change(f))
				f.store.beforeWrite = func(int) { f.moveAndLink(tt.rel, tt.to) }
				_, err := f.store.Apply(p.ID, f.env())
				wantErr(t, err, ErrStale)
				f.holds(tt.moved+"/docs/AGENTS.md", oldText)
				f.holds(tt.moved+"/AGENTS.md", "")
			})
			t.Run(tt.name+" before undo, "+name, func(t *testing.T) {
				f := newFixture(t)
				f.write(docsPath, oldText)
				p := f.create(appID, change(f))
				f.apply(p.ID)
				f.moveAndLink(tt.rel, tt.to)
				_, err := f.store.Undo(p.ID, f.env())
				wantErr(t, err, tt.want)
				f.status(p.ID, StatusApplied)
			})
		}
	}
}

func TestW2_ARootInGitIsNotWrittenIn(t *testing.T) {
	f := newFixture(t)
	f.write(docsPath, oldText)
	f.moveAndLink("code/app", "dots/.git/app")
	_, err := f.store.Create(draft(appID, f.change(docsPath, newText)), f.env())
	wantErr(t, err, ErrRefused)
}

// The user's tool directory becomes a link to a place that holds the same files.
func TestW2_ToolDirectorySwapped(t *testing.T) {
	const memory = ".claude/CLAUDE.md"
	changes := map[string]func(f *fixture) Change{
		"a change":   func(f *fixture) Change { return f.change(memory, newText) },
		"a new file": func(*fixture) Change { return creation(PlaceClaudeRule, "x") },
		"a removal":  func(f *fixture) Change { return f.removal(memory) },
	}
	for name, change := range changes {
		for to, want := range map[string]error{"outside/claude": ErrStale, "dots/.git/claude": ErrRefused} {
			t.Run(name+" "+to, func(t *testing.T) {
				f := newFixture(t)
				f.write(memory, oldText)
				p := f.create("", change(f))
				env := f.env()
				f.moveAndLink(".claude", to)
				for _, env := range []Env{env, f.env()} {
					_, err := f.store.Apply(p.ID, env)
					wantErr(t, err, want)
				}
				f.holds(to+"/CLAUDE.md", oldText)
				f.holds(to+"/rules/x.md", "")
				f.status(p.ID, StatusOpen)
			})
			t.Run(name+" before undo "+to, func(t *testing.T) {
				f := newFixture(t)
				f.write(memory, oldText)
				p := f.create("", change(f))
				f.apply(p.ID)
				f.moveAndLink(".claude", to)
				_, err := f.store.Undo(p.ID, f.env())
				wantErr(t, err, want)
				f.status(p.ID, StatusApplied)
			})
		}
	}
}

// A link that is retargeted to another file that may be written, with the same
// text: the user approved the one it led to.
func TestW2_LinkRetargeted(t *testing.T) {
	tests := []struct {
		name, repoID, link, first, second string
	}{
		{"the user's", "", ".claude/CLAUDE.md", "dots/a.md", "dots/b.md"},
		{"a repository's", appID, "code/app/CLAUDE.md", "code/app/AGENTS.md", "code/app/docs/AGENTS.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.write(tt.first, oldText)
			f.write(tt.second, oldText)
			f.link(f.path(tt.first), tt.link)
			retarget := func(to string) {
				f.remove(tt.link)
				f.link(f.path(to), tt.link)
			}
			p := f.create(tt.repoID, f.change(tt.link, newText))
			retarget(tt.second)
			_, err := f.store.Apply(p.ID, f.env())
			wantErr(t, err, ErrStale)
			f.holds(tt.second, oldText)

			retarget(tt.first)
			f.apply(p.ID)
			f.write(tt.second, newText)
			retarget(tt.second)
			_, err = f.store.Undo(p.ID, f.env())
			wantErr(t, err, ErrStale)
			f.holds(tt.second, newText)
			f.holds(tt.first, newText)
		})
	}
}

// Two files in a directory that is made by the write of the first.
func TestW2_TwoFilesInADirectoryThatIsNotThere(t *testing.T) {
	const x, y = ".claude/rules/x.md", ".claude/rules/y.md"
	t.Run("apply", func(t *testing.T) {
		f := newFixture(t)
		p := f.create("", creation(PlaceClaudeRule, "x"), creation(PlaceClaudeRule, "y"))
		f.apply(p.ID)
		f.holds(x, newText)
		f.holds(y, newText)
	})
	t.Run("undo of removals", func(t *testing.T) {
		f := newFixture(t)
		f.write(x, oldText)
		f.write(y, oldText)
		p := f.create("", f.removal(x), f.removal(y))
		f.apply(p.ID)
		f.remove(".claude/rules")
		f.undo(p.ID)
		f.holds(x, oldText)
		f.holds(y, oldText)
	})
	t.Run("a link made in its place", func(t *testing.T) {
		f := newFixture(t)
		p := f.create("", creation(PlaceClaudeRule, "x"), creation(PlaceClaudeRule, "y"))
		f.store.beforeWrite = func(i int) {
			if i == 1 {
				f.must(os.Rename(f.path(".claude/rules"), f.path("outside/rules")))
				f.link("../outside/rules", ".claude/rules")
			}
		}
		_, err := f.store.Apply(p.ID, f.env())
		wantErr(t, err, ErrStale)
		f.holds("outside/rules/y.md", "")
	})
}
