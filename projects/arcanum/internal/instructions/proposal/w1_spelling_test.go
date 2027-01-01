package proposal

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	longS    = "\u017f" // is an s to a file system that ignores case
	nonJoint = "\u200c" // is nothing to one that normalises Unicode
)

// sameName is the rule of the file system that lenient stands in for. It takes more
// for one name than foldName does, so that what is refused here is refused for what
// the disk says and not for how the name is spelled: wide letters, as where names
// are compared in form KC, and short names, as on FAT.
func sameName(a, b string) bool {
	plain := func(name string) string {
		name = strings.Map(func(r rune) rune {
			if r >= '\uff01' && r <= '\uff5e' {
				return r - 0xfee0
			}
			return r
		}, name)
		// The one letter that the tests have in two Unicode forms.
		name = strings.ReplaceAll(name, "e\u0301", "\u00e9")
		return strings.Replace(foldName(name), "git~1", gitName, 1)
	}
	return plain(a) == plain(b)
}

// lenient makes the package look names up as a file system that goes by sameName
// does. The files themselves stay on the ordinary one, which has to hold no two of
// one name. Every decision is then the real one, on any disk, with no mount.
func lenient(t *testing.T) {
	t.Helper()
	list := readNames
	var find func(path string) (string, error)
	find = func(path string) (string, error) {
		if _, err := os.Lstat(path); err == nil {
			return path, nil
		}
		dir, err := find(filepath.Dir(path))
		if err != nil {
			return "", err
		}
		names, err := list(dir)
		if err != nil {
			return "", err
		}
		i := slices.IndexFunc(names, func(listed string) bool { return sameName(listed, filepath.Base(path)) })
		if i < 0 {
			return "", fs.ErrNotExist
		}
		return filepath.Join(dir, names[i]), nil
	}
	hook(t, &lstat, func(path string) (fs.FileInfo, error) {
		found, err := find(path)
		if err != nil {
			return nil, err
		}
		return os.Lstat(found)
	})
	hook(t, &readNames, func(dir string) ([]string, error) {
		found, err := find(dir)
		if err != nil {
			return nil, err
		}
		return list(found)
	})
	hook(t, &readlink, func(path string) (string, error) {
		found, err := find(path)
		if err != nil {
			return "", err
		}
		return os.Readlink(found)
	})
}

// protectedSpellings are paths in a repository that reach a protected file on a
// lenient file system. The first two were written in the review of P1a.
var protectedSpellings = []struct{ name, spelled, real string }{
	{"a skill, by a long s", "docs/" + longS + "KILL.md", "docs/SKILL.md"},
	{"the repository's .git, by a hidden character", ".g" + nonJoint + "it/AGENTS.md", ".git/AGENTS.md"},
	{"a skill, in wide letters", "docs/ＳＫＩＬＬ.md", "docs/SKILL.md"},
	{".git, by its short name", "GIT~1/AGENTS.md", ".git/AGENTS.md"},
	{".git, in wide letters", ".ｇｉｔ/hooks/AGENTS.md", ".git/hooks/AGENTS.md"},
	{"skills", "ｓkills/x/notes.md", "skills/x/notes.md"},
	{"an agent", ".claude/ａgents/a.md", ".claude/agents/a.md"},
	{"a hook", "ｈooks/h.md", "hooks/h.md"},
	{"memory", "docs/ＭEMORY.md", "docs/MEMORY.md"},
	{"a command of an agent's directory", ".ｃlaude/commands/c.md", ".claude/commands/c.md"},
	{"another program's directory", "．windsurf/workflows/w.md", ".windsurf/workflows/w.md"},
	{"a part of an agent's directory", ".ｃlaude/output-styles/CLAUDE.md", ".claude/output-styles/CLAUDE.md"},
}

// swapName puts the file at the protected name, in the place of the other spelling.
func (f *fixture) swapName(spelled, real, text string) {
	f.t.Helper()
	f.remove("code/app/" + strings.Split(spelled, "/")[0])
	f.write("code/app/"+real, text)
}

func TestW1_SpellingsOfProtectedNames(t *testing.T) {
	for _, tt := range protectedSpellings {
		for _, remove := range []bool{false, true} {
			name := tt.name + ", changed"
			if remove {
				name = tt.name + ", removed"
			}
			t.Run(name, func(t *testing.T) {
				f := newFixture(t)
				f.write(claudePath, "@"+tt.spelled+"\n")
				f.write("code/app/"+tt.spelled, oldText)
				env := f.env() // lists the file by the spelling of the import
				c := f.change("code/app/"+tt.spelled, newText)
				if remove {
					c = f.removal("code/app/" + tt.spelled)
				}
				// Where nothing else has the name, the file is an ordinary one, if its
				// name does not give it away.
				p, before := f.store.Create(draft(appID, c), env)

				f.swapName(tt.spelled, tt.real, oldText)
				lenient(t)
				if _, err := lstat(f.path("code/app/" + tt.spelled)); err != nil {
					t.Fatalf("the file system does not take the spelling: %v", err)
				}
				_, err := f.store.Create(draft(appID, c), env)
				wantErr(t, err, ErrRefused)
				wantErr(t, Writable(env, appID, c.FileID), ErrRefused)
				if before == nil {
					_, err = f.store.Apply(p.ID, env)
					wantErr(t, err, ErrRefused)
					f.status(p.ID, StatusOpen)
				}
				f.holds("code/app/"+tt.real, oldText)
				f.noLeftovers()
			})
		}
	}
}

// What was written to an ordinary file is not taken back in a protected one.
func TestW1_SpellingsOfProtectedNames_Undo(t *testing.T) {
	for _, tt := range protectedSpellings {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.write(claudePath, "@"+tt.spelled+"\n")
			f.write("code/app/"+tt.spelled, oldText)
			p, err := f.store.Create(draft(appID, f.change("code/app/"+tt.spelled, newText)), f.env())
			if errors.Is(err, ErrRefused) {
				t.Skip("refused for its name alone")
			}
			f.must(err)
			f.apply(p.ID)
			f.swapName(tt.spelled, tt.real, newText)
			lenient(t)
			_, err = f.store.Undo(p.ID, f.env())
			wantErr(t, err, ErrRefused)
			f.holds("code/app/"+tt.real, newText)
		})
	}
}

// The name on the disk is the odd one, and the protected name leads to it: a program
// that looks for that finds the file.
func TestW1_AProtectedNameThatIsSpelledOddlyOnTheDisk(t *testing.T) {
	for _, tt := range protectedSpellings {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.write(claudePath, "@"+tt.spelled+"\n")
			f.remove("code/app/.git")
			f.write("code/app/"+tt.spelled, oldText)
			env := f.env()
			lenient(t)
			_, err := f.store.Create(draft(appID, f.change("code/app/"+tt.spelled, newText)), env)
			wantErr(t, err, ErrRefused)
			f.holds("code/app/"+tt.spelled, oldText)
		})
	}
}

// Links and roots lead to protected names by other spellings too.
func TestW2_SpellingsInLinksAndRoots(t *testing.T) {
	const notes = "code/app/.git/notes.md"
	t.Run("a link into .git", func(t *testing.T) {
		f := newFixture(t)
		f.write(notes, oldText)
		f.write(agentsPath, oldText)
		env := f.env()
		f.remove(agentsPath)
		f.link("GIT~1/notes.md", agentsPath)
		lenient(t)
		_, err := f.store.Create(draft(appID, f.change(agentsPath, newText)), env)
		wantErr(t, err, ErrRefused)
		f.holds(notes, oldText)
	})
	t.Run("the user's link to a skill", func(t *testing.T) {
		f := newFixture(t)
		f.write("dots/docs/SKILL.md", oldText)
		f.write(".claude/CLAUDE.md", oldText)
		env := f.env()
		f.remove(".claude/CLAUDE.md")
		f.link("../dots/docs/ＳＫＩＬＬ.md", ".claude/CLAUDE.md")
		lenient(t)
		_, err := f.store.Create(draft("", f.change(".claude/CLAUDE.md", newText)), env)
		wantErr(t, err, ErrRefused)
		f.holds("dots/docs/SKILL.md", oldText)
	})
	t.Run("a root in .git", func(t *testing.T) {
		f := newFixture(t)
		f.mkdir("dots/.git/inner")
		lenient(t)
		for _, rel := range []string{"dots/GIT~1/inner", "dots/.ｇｉｔ/inner", "dots/.git"} {
			if root, ok := resolvedRoot(f.path(rel), map[string]string{}); ok {
				t.Errorf("%s is a root, at %s", rel, root)
			}
		}
	})
}

// An ordinary file that is named in another way than the disk does stays one, and
// every write of it can be undone (W-4).
func TestW1_OrdinaryFilesInOtherSpellings(t *testing.T) {
	const spelled, real = "code/app/Docs/ＳTYLE.md", "code/app/docs/Style.md"
	setUp := func(t *testing.T) (*fixture, Env) {
		f := newFixture(t)
		f.write(claudePath, "@Docs/ＳTYLE.md\n")
		f.write(spelled, oldText)
		env := f.env()
		f.remove("code/app/Docs")
		f.write(real, oldText)
		lenient(t)
		return f, env
	}
	t.Run("changed", func(t *testing.T) {
		f, env := setUp(t)
		p, err := f.store.Create(draft(appID, f.change(spelled, newText)), env)
		f.must(err)
		if p.Changes[0].Real != f.path(real) {
			t.Errorf("real = %q", p.Changes[0].Real)
		}
		d, err := f.store.Detail(p.ID, env)
		f.must(err)
		if d.Changes[0].RealPath != "" {
			t.Errorf("shown as reached by a link to %q", d.Changes[0].RealPath)
		}
		_, err = f.store.Apply(p.ID, env)
		f.must(err)
		f.holds(real, newText)
		f.undo(p.ID)
		f.holds(real, oldText)
	})
	t.Run("removed", func(t *testing.T) {
		f, env := setUp(t)
		p, err := f.store.Create(draft(appID, f.removal(spelled)), env)
		f.must(err)
		_, err = f.store.Apply(p.ID, env)
		f.must(err)
		f.holds(real, "")
		f.undo(p.ID)
		f.holds(real, oldText)
	})
	t.Run("the root", func(t *testing.T) {
		f, _ := setUp(t)
		if root, ok := resolvedRoot(f.path("CODE/Ａpp"), map[string]string{}); !ok || root != f.path("code/app") {
			t.Errorf("root = %q, %v", root, ok)
		}
	})
}

func TestW1_HardLinksAreNotSpellings(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/SKILL.md", oldText)
	f.must(os.Link(f.path("code/app/SKILL.md"), f.path(agentsPath)))
	p := f.create(appID, f.change(agentsPath, newText))
	f.apply(p.ID)
	f.holds(agentsPath, newText)
	f.holds("code/app/SKILL.md", oldText)
}

func TestDiskName(t *testing.T) {
	failing := errors.New("broken")
	tests := []struct {
		name, ask string
		files     []string
		names     func(string) ([]string, error)
		want      string
	}{
		{"as it is", "a.md", []string{"a.md"}, nil, "a.md"},
		{"in another case", "A.md", []string{"a.md"}, nil, "a.md"},
		{"a protected name in another case", "skill.md", []string{"SKILL.md"}, nil, "SKILL.md"},
		{"a protected name", "ＳKILL.md", []string{"SKILL.md"}, nil, "SKILL.md"},
		{"oddly on the disk", "ＳKILL.md", []string{"ＳKILL.md"}, nil, "skill.md"},
		{"one of two hard links", "A.md", []string{"a.md", "b.md"}, nil, ""},
		{"a directory that cannot be listed", "A.md", []string{"a.md"},
			func(string) ([]string, error) { return nil, fs.ErrPermission }, "A.md"},
		{"a protected name in one", "ＳKILL.md", []string{"SKILL.md"},
			func(string) ([]string, error) { return nil, fs.ErrPermission }, "skill.md"},
		{"a directory that cannot be read", "a.md", []string{"a.md"},
			func(string) ([]string, error) { return nil, failing }, ""},
		{"a name that is not listed", "a.md", []string{"a.md"},
			func(string) ([]string, error) { return nil, nil }, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for i, name := range tt.files {
				var err error
				if i == 0 {
					err = os.WriteFile(filepath.Join(dir, name), nil, 0o600)
				} else {
					err = os.Link(filepath.Join(dir, tt.files[0]), filepath.Join(dir, name))
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			lenient(t)
			if tt.names != nil {
				hook(t, &readNames, tt.names)
			}
			info, err := lstat(filepath.Join(dir, tt.ask))
			if err != nil {
				t.Fatal(err)
			}
			got, err := diskName(dir, tt.ask, info)
			if got != tt.want || (err != nil) != (tt.want == "") {
				t.Errorf("diskName = %q, %v, want %q", got, err, tt.want)
			}
			if err != nil {
				wantErr(t, err, ErrRefused)
			}
		})
	}
	t.Run("a protected name that cannot be looked for", func(t *testing.T) {
		dir := t.TempDir()
		info, err := os.Lstat(dir)
		if err != nil {
			t.Fatal(err)
		}
		hook(t, &lstat, func(string) (fs.FileInfo, error) { return nil, failing })
		_, err = diskName(filepath.Dir(dir), filepath.Base(dir), info)
		wantErr(t, err, ErrRefused)
	})
}

// A name that nothing has yet can only be judged by how it is spelled.
func TestW1_NamesOfFilesThatAreNotThere(t *testing.T) {
	tests := map[string]bool{
		"docs/" + longS + "KILL.md": false, ".g" + nonJoint + "it/AGENTS.md": false,
		nonJoint + ".windsurf/workflows/w.md": false, "docs/s\u212aill.md": false,
		".git./AGENTS.md": false, ".git /AGENTS.md": false, "\u00adskills/x/a.md": false,
		"commands/CLAUDE" + nonJoint + ".md": false, ".cla" + nonJoint + "ude/x.md": false,
		"．windsurf/workflows/w.md": false, "\u2024windsurf/w.md": false, "\ufe52windsurf/x/w.md": false,
		nonJoint + "．git/AGENTS.md": false, "docs/a．b/c.md": true, "．github/instructions/a.instructions.md": true,
		"docs/SKILL\ufe0f.md": false, ".g\u034fit/AGENTS.md": false,
		"docs/résumé.md": true, "docs/می" + nonJoint + "خواهم.md": true, "straße/a.md": true,
	}
	for path, want := range tests {
		if got := isInstructionPath(path); got != want {
			t.Errorf("isInstructionPath(%q) = %v, want %v", path, got, want)
		}
	}
}

// The same on a disk that is lenient itself. It is skipped on any other: run the
// tests with TMPDIR on such a disk to have it.
func TestW1_SpellingsOnALenientDisk(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/docs/Style.md", oldText)
	if _, err := os.Lstat(f.path("code/app/DOCS/" + longS + "tyle.md")); err != nil {
		t.Skip("this disk takes names as they are spelled")
	}
	f.write("code/app/docs/SKILL.md", oldText)
	f.write("code/app/.git/AGENTS.md", oldText)
	const skill, git, style = "docs/" + longS + "KILL.md", ".g" + nonJoint + "it/AGENTS.md", "DOCS/" + longS + "tyle.md"
	f.write(claudePath, "@"+skill+"\n@"+git+"\n@"+style+"\n")
	for _, rel := range []string{skill, git} {
		_, err := f.store.Create(draft(appID, f.change("code/app/"+rel, newText)), f.env())
		wantErr(t, err, ErrRefused)
		_, _, err = follow(f.path("code/app"), rel)
		f.must(err)
	}
	f.holds("code/app/docs/SKILL.md", oldText)
	f.holds("code/app/.git/AGENTS.md", oldText)
	for _, c := range []Change{f.change("code/app/"+style, newText), f.removal("code/app/" + style)} {
		p := f.create(appID, c)
		f.apply(p.ID)
		f.undo(p.ID)
		f.holds("code/app/docs/Style.md", oldText)
	}
}

// A directory whose name starts with what form KC takes for a dot is the hidden
// one to such a file system, so it is judged as that.
func TestW1_ADotInAnotherForm(t *testing.T) {
	for _, dot := range []string{"\uff0e", "\u2024", "\ufe52"} {
		t.Run(fmt.Sprintf("%U", []rune(dot)[0]), func(t *testing.T) {
			rel := "code/app/" + dot + "windsurf/workflows/w.md"
			f := newFixture(t)
			f.write(claudePath, "@"+dot+"windsurf/workflows/w.md\n")
			f.write(rel, oldText)
			_, err := f.store.Create(draft(appID, f.change(rel, newText)), f.env())
			wantErr(t, err, ErrRefused)
			f.holds(rel, oldText)
		})
	}
}

// The directory of another repository is known by its .git, however the file
// system lets that be spelled.
func TestW2_ARepositoryInsideByAnotherSpellingOfGit(t *testing.T) {
	const inner = "code/app/sub/AGENTS.md"
	f := newFixture(t)
	f.write(claudePath, "@sub/AGENTS.md\n")
	f.write(inner, oldText)
	f.mkdir("code/app/sub/.GIT")
	env := f.env()
	lenient(t)
	_, err := f.store.Create(draft(appID, f.change(inner, newText)), env)
	wantErr(t, err, ErrRefused)
	f.holds(inner, oldText)
}

// A root is a path from /. The empty one of a tool with no directory, and a
// relative one, would otherwise be taken from there.
func TestResolvedRoot_NotAbsolute(t *testing.T) {
	for _, path := range []string{"", ".", strings.TrimPrefix(t.TempDir(), separator)} {
		if root, ok := resolvedRoot(path, map[string]string{}); ok {
			t.Errorf("resolvedRoot(%q) = %q", path, root)
		}
	}
}

func TestInGit(t *testing.T) {
	tests := map[string]bool{
		"a/.git/b": true, "a/.GIT": true, "a/.g" + nonJoint + "it/b": true,
		"a/.git./b": true, "a/\uff0egit/b": true, "a/git/b": false, "a/.github/b": false,
	}
	for path, want := range tests {
		if got := inGit(path); got != want {
			t.Errorf("inGit(%q) = %v, want %v", path, got, want)
		}
	}
}

// A name that folds to the protected one makes the two hard links only if it is a
// name of the same file.
func TestHasHardLink(t *testing.T) {
	dir := t.TempDir()
	write := func(name string) {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.md")
	write("SKILL.md")
	write("b.md")
	if err := os.Link(filepath.Join(dir, "b.md"), filepath.Join(dir, "MEMORY.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "hooks"), 0o700); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, of, protected string
		names               []string
		want                bool
	}{
		{"another file has the name", "a.md", "SKILL.md", []string{"a.md", "SKILL.md"}, false},
		{"a hard link", "b.md", "MEMORY.md", []string{"b.md", "MEMORY.md"}, true},
		{"a directory", "hooks", "hooks", []string{"hooks"}, false},
		{"a name that is gone", "a.md", "SKILL.md", []string{"skill.md."}, false},
		{"not listed", "b.md", "MEMORY.md", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info, err := os.Lstat(filepath.Join(dir, tt.of))
			if err != nil {
				t.Fatal(err)
			}
			if got := hasHardLink(dir, tt.protected, tt.names, info); got != tt.want {
				t.Errorf("hasHardLink = %v, want %v", got, tt.want)
			}
		})
	}
}

// A FIFO that took the place of a directory has no writer to wait for.
func TestReadNames_DoesNotWaitForAFIFO(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dir")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := readNames(path)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, syscall.ENOTDIR) {
			t.Errorf("err = %v, want ENOTDIR", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("readNames waits for the FIFO")
	}
}
