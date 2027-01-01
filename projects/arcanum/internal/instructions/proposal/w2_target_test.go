package proposal

import (
	"os"
	"syscall"
	"testing"
)

const agentsPath = "code/app/AGENTS.md"

// TestW2_LinksAtProposalTime covers where a listed name may lead.
func TestW2_LinksAtProposalTime(t *testing.T) {
	tests := []struct {
		name, repoID, path string
		setUp              func(f *fixture)
		// real is the file that changes, and empty where the draft is refused.
		real string
		held string
	}{
		{"a link inside the repository", appID, "code/app/CLAUDE.md", func(f *fixture) {
			f.write(agentsPath, oldText)
			f.link("AGENTS.md", "code/app/CLAUDE.md")
		}, agentsPath, "code/app"},
		{"a directory link inside the repository", appID, "code/app/.claude/rules/x.md", func(f *fixture) {
			f.write("code/app/shared/x.md", oldText)
			f.link("../shared", "code/app/.claude/rules")
		}, "code/app/shared/x.md", "code/app"},
		{"out of the repository", appID, agentsPath, func(f *fixture) {
			f.write("outside/x.md", oldText)
			f.link(f.path("outside/x.md"), agentsPath)
		}, "", ""},
		{"out to the user's own file", appID, agentsPath, func(f *fixture) {
			f.write(".claude/CLAUDE.md", oldText)
			f.link("../../.claude/CLAUDE.md", agentsPath)
		}, "", ""},
		{"out to another tracked repository", appID, agentsPath, func(f *fixture) {
			f.write("dots/AGENTS.md", oldText)
			f.link(f.path("dots/AGENTS.md"), agentsPath)
		}, "", ""},
		{"out and back in", appID, agentsPath, func(f *fixture) {
			f.write("code/app/x.md", oldText)
			f.link(f.path("code/app/x.md"), "outside/back.md")
			f.link(f.path("outside/back.md"), agentsPath)
		}, "", ""},
		{"into .git", appID, agentsPath, func(f *fixture) {
			f.write("code/app/.git/x.md", oldText)
			f.link(".git/x.md", agentsPath)
		}, "", ""},
		{"by way of a link in .git", appID, agentsPath, func(f *fixture) {
			f.write("code/app/x.md", oldText)
			f.link("../x.md", "code/app/.git/l.md")
			f.link(".git/l.md", agentsPath)
		}, "", ""},
		{"to settings", appID, agentsPath, func(f *fixture) {
			f.write("code/app/.claude/settings.json", oldText)
			f.link(".claude/settings.json", agentsPath)
		}, "", ""},
		{"to a skill", appID, agentsPath, func(f *fixture) {
			f.write("code/app/.claude/skills/x/a.md", oldText)
			f.link(".claude/skills/x/a.md", agentsPath)
		}, "", ""},
		{"into a repository inside it", appID, agentsPath, func(f *fixture) {
			f.write("code/app/sub/x.md", oldText)
			f.write("code/app/sub/.git", "gitdir: elsewhere\n")
			f.link("sub/x.md", agentsPath)
		}, "", ""},

		{"the user's file", "", ".claude/CLAUDE.md", func(f *fixture) {
			f.write(".claude/CLAUDE.md", oldText)
		}, ".claude/CLAUDE.md", ""},
		{"the user's link into a tracked repository", "", ".claude/rules/x.md", func(f *fixture) {
			f.write("dots/rules/x.md", oldText)
			f.link(f.path("dots/rules/x.md"), ".claude/rules/x.md")
		}, "dots/rules/x.md", "dots"},
		{"the user's directory link into one", "", ".claude/rules/x.md", func(f *fixture) {
			f.write("dots/rules/x.md", oldText)
			f.link("../dots/rules", ".claude/rules")
		}, "dots/rules/x.md", "dots"},
		{"the user's link elsewhere", "", ".claude/CLAUDE.md", func(f *fixture) {
			f.write("outside/x.md", oldText)
			f.link("../outside/x.md", ".claude/CLAUDE.md")
		}, "", ""},
		{"the user's link into the .git of one", "", ".claude/CLAUDE.md", func(f *fixture) {
			f.write("dots/.git/x.md", oldText)
			f.link("../dots/.git/x.md", ".claude/CLAUDE.md")
		}, "", ""},
		{"the user's link to a skill in one", "", ".claude/CLAUDE.md", func(f *fixture) {
			f.write("dots/skills/x/a.md", oldText)
			f.link("../dots/skills/x/a.md", ".claude/CLAUDE.md")
		}, "", ""},
		{"a repository that sends the user's link on", "", ".claude/rules/x.md", func(f *fixture) {
			f.write(agentsPath, oldText)
			f.link("../../code/app/AGENTS.md", "dots/rules/x.md")
			f.link("../dots/rules", ".claude/rules")
		}, "", ""},
		{"a repository that sends the user's link back", "", ".claude/rules/x.md", func(f *fixture) {
			f.write(".claude/CLAUDE.md", oldText)
			f.link("../../.claude/CLAUDE.md", "dots/rules/x.md")
			f.link("../dots/rules", ".claude/rules")
		}, "", ""},
		{"an untracked repository that sends it on", "", ".claude/rules/x.md", func(f *fixture) {
			f.mkdir("outside/.git")
			f.write("dots/x.md", oldText)
			f.link("../../dots/x.md", "outside/rules/x.md")
			f.link("../outside/rules", ".claude/rules")
		}, "", ""},
		{"the user's link to settings in the tool's directory", "", ".claude/CLAUDE.md", func(f *fixture) {
			f.write(".claude/settings.json", oldText)
			f.link("settings.json", ".claude/CLAUDE.md")
		}, "", ""},
		{"the user's link to a skill in the tool's directory", "", ".claude/CLAUDE.md", func(f *fixture) {
			f.write(".claude/skills/x/a.md", oldText)
			f.link("skills/x/a.md", ".claude/CLAUDE.md")
		}, "", ""},
		// The links under a tool's directory are the user's, also where a tracked
		// repository holds that directory.
		{"a link under a tool's directory in a repository", "", ".claude/rules/x.md", func(f *fixture) {
			f.remove(".claude")
			f.write(agentsPath, oldText)
			f.link("../../../code/app/AGENTS.md", "dots/claude/rules/x.md")
			f.link("dots/claude", ".claude")
		}, agentsPath, "code/app"},
		{"a tool's directory that is a link", "", ".claude/CLAUDE.md", func(f *fixture) {
			f.remove(".claude")
			f.write("dots/claude/CLAUDE.md", oldText)
			f.link("dots/claude", ".claude")
		}, "dots/claude/CLAUDE.md", "dots"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			tt.setUp(f)
			p, err := f.store.Create(draft(tt.repoID, f.change(tt.path, newText)), f.env())
			if tt.real == "" {
				wantErr(t, err, ErrRefused)
				return
			}
			f.must(err)
			f.apply(p.ID)
			f.holds(tt.real, newText)
			f.holds(tt.path, newText) // a link stays one
			if tt.held == "" && len(f.held) != 0 || tt.held != "" && (len(f.held) != 1 || f.held[0] != f.path(tt.held)) {
				t.Errorf("held %q, want %q", f.held, tt.held)
			}
			f.undo(p.ID)
			f.holds(tt.real, oldText)
		})
	}
}

// swaps are what can be put in the place of a file between the proposal and the
// write. Each leaves the file's name holding the old text or nothing to compare,
// so that only W-2 stands in the way.
var swaps = []struct {
	name string
	swap func(f *fixture)
}{
	{"by a link out of the repository", func(f *fixture) {
		f.write("outside/x.md", oldText)
		f.remove("code/app/docs/AGENTS.md")
		f.link(f.path("outside/x.md"), "code/app/docs/AGENTS.md")
	}},
	{"by a link into .git", func(f *fixture) {
		f.write("code/app/.git/x.md", oldText)
		f.remove("code/app/docs/AGENTS.md")
		f.link("../.git/x.md", "code/app/docs/AGENTS.md")
	}},
	{"its directory by a link out", func(f *fixture) {
		f.rename("code/app/docs", "outside/docs")
		f.link(f.path("outside/docs"), "code/app/docs")
	}},
	{"its directory by a link into .git", func(f *fixture) {
		f.rename("code/app/docs", "code/app/.git/docs")
		f.link(".git/docs", "code/app/docs")
	}},
	{"by a FIFO", func(f *fixture) {
		f.remove("code/app/docs/AGENTS.md")
		f.must(syscall.Mkfifo(f.path("code/app/docs/AGENTS.md"), 0o644))
	}},
	{"by a directory", func(f *fixture) {
		f.remove("code/app/docs/AGENTS.md")
		f.mkdir("code/app/docs/AGENTS.md")
	}},
}

func checkUntouched(f *fixture) {
	f.t.Helper()
	for _, rel := range []string{
		"outside/x.md", "code/app/.git/x.md", "outside/docs/AGENTS.md", "code/app/.git/docs/AGENTS.md",
	} {
		if _, err := os.Stat(f.path(rel)); err == nil {
			f.holds(rel, oldText)
		}
	}
	f.noLeftovers()
}

func TestW2_TargetSwappedBetweenProposalAndApply(t *testing.T) {
	for _, tt := range swaps {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.write("code/app/docs/AGENTS.md", oldText)
			p := f.create(appID, f.change("code/app/docs/AGENTS.md", newText))
			env := f.env() // the report is older than the swap
			tt.swap(f)
			for _, env := range []Env{env, f.env()} {
				_, err := f.store.Apply(p.ID, env)
				if err == nil {
					t.Error("it was applied")
				}
			}
			checkUntouched(f)
			f.status(p.ID, StatusOpen)
		})
	}
}

// An instruction file's name does not make a file in .git one: the swap is refused
// as not allowed, and not only as another file than was approved.
func TestW2_AFileSwappedForALinkIntoGit(t *testing.T) {
	f := newFixture(t)
	f.write(agentsPath, oldText)
	p := f.create(appID, f.change(agentsPath, newText))
	env := f.env() // the report is older than the swap
	f.write("code/app/.git/AGENTS.md", oldText)
	f.remove(agentsPath)
	f.link(".git/AGENTS.md", agentsPath)

	_, err := f.store.Apply(p.ID, env)
	wantErr(t, err, ErrRefused)
	f.holds("code/app/.git/AGENTS.md", oldText)
	f.status(p.ID, StatusOpen)
}

// Here the swap happens after everything was checked, just before the write.
func TestW2_TargetSwappedDuringApply(t *testing.T) {
	for _, tt := range swaps {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.write("code/app/docs/AGENTS.md", oldText)
			p := f.create(appID, f.change("code/app/docs/AGENTS.md", newText))
			f.store.beforeWrite = func(int) { tt.swap(f) }
			if _, err := f.store.Apply(p.ID, f.env()); err == nil {
				t.Error("it was applied")
			}
			checkUntouched(f)
			f.status(p.ID, StatusOpen)
			if left := f.copies(); len(left) != 0 {
				t.Errorf("copies left: %q", left)
			}
		})
	}
}

func TestW2_ParentSwappedBeforeANewFile(t *testing.T) {
	f := newFixture(t)
	f.mkdir(".claude/rules")
	p := f.create("", creation(PlaceClaudeRule, "x"))
	f.store.beforeWrite = func(int) {
		f.rename(".claude/rules", ".claude/was")
		f.link("../outside", ".claude/rules")
	}
	_, err := f.store.Apply(p.ID, f.env())
	wantErr(t, err, ErrStale)
	f.holds("outside/x.md", "")
	f.holds(".claude/was/x.md", "")
}

func TestW2_UndoIsCheckedToo(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/docs/AGENTS.md", oldText)
	p := f.create(appID, f.change("code/app/docs/AGENTS.md", newText))
	f.apply(p.ID)
	f.rename("code/app/docs", "outside/docs")
	f.link(f.path("outside/docs"), "code/app/docs")
	_, err := f.store.Undo(p.ID, f.env())
	wantErr(t, err, ErrRefused)
	f.holds("outside/docs/AGENTS.md", newText)

	// A link inside the repository, to a file that holds the same text.
	f.remove("code/app/docs")
	f.write("code/app/other/AGENTS.md", newText)
	f.link("other", "code/app/docs")
	_, err = f.store.Undo(p.ID, f.env())
	wantErr(t, err, ErrStale)
	f.holds("code/app/other/AGENTS.md", newText)
}

func TestW2_AHardLinkIsNotWrittenThrough(t *testing.T) {
	f := newFixture(t)
	f.write("outside/x.md", oldText)
	f.must(os.Link(f.path("outside/x.md"), f.path(agentsPath)))
	p := f.create(appID, f.change(agentsPath, newText))
	f.apply(p.ID)
	f.holds(agentsPath, newText)
	f.holds("outside/x.md", oldText)
}

func TestW2_AFileThatIsNotWritable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may write anything")
	}
	f := newFixture(t)
	f.write(agentsPath, oldText)
	f.must(os.Chmod(f.path(agentsPath), 0o444))
	p := f.create(appID, f.change(agentsPath, newText))
	_, err := f.store.Apply(p.ID, f.env())
	wantErr(t, err, ErrRefused)
	f.holds(agentsPath, oldText)
	f.status(p.ID, StatusOpen)
}

func TestW2_PlacesThatAreLinks(t *testing.T) {
	f := newFixture(t)
	f.link("../../outside/new.md", agentsPath)
	_, err := f.store.Create(draft(appID, creation(PlaceRepoAgents, "")), f.env())
	wantErr(t, err, ErrRefused)
	f.remove(agentsPath)
	f.link("docs/new.md", agentsPath)
	_, err = f.store.Create(draft(appID, creation(PlaceRepoAgents, "")), f.env())
	wantErr(t, err, ErrRefused)

	// A directory of rules that is a link into a tracked repository is the user's.
	f.mkdir("dots/rules")
	f.link("../dots/rules", ".claude/rules")
	p := f.create("", creation(PlaceClaudeRule, "x"))
	f.apply(p.ID)
	f.holds("dots/rules/x.md", newText)
	if len(f.held) != 1 || f.held[0] != f.path("dots") {
		t.Errorf("held %q", f.held)
	}
}

func TestW2_LinksThatGoRound(t *testing.T) {
	f := newFixture(t)
	f.link("b.md", "outside/a.md")
	f.link("a.md", "outside/b.md")
	_, _, err := follow(f.home, "outside/a.md")
	wantErr(t, err, ErrRefused)
	f.write("outside/file", "x")
	for _, rel := range []string{"outside/file/x.md", "gone/../x.md"} {
		_, _, err := follow(f.home, rel)
		wantErr(t, err, ErrRefused)
	}
	a := f.env().area()
	_, _, err = a.locate(appID, f.path("code/app")+"/docs/../AGENTS.md")
	wantErr(t, err, ErrRefused)
}

// A racing program puts a link in the place of the directory, or of the file, again
// and again. Whatever comes of the apply and the undo, nothing outside changes.
func TestW2_RacingSwaps(t *testing.T) {
	const dir, file = "code/app/docs", "code/app/docs/AGENTS.md"
	races := map[string]func(f *fixture){
		"the directory": func(f *fixture) {
			_ = os.Rename(f.path(dir), f.path("code/app/was"))
			_ = os.Symlink(f.path("outside"), f.path(dir))
			_ = os.Remove(f.path(dir))
			_ = os.Rename(f.path("code/app/was"), f.path(dir))
		},
		"the file": func(f *fixture) {
			_ = os.Symlink(f.path("outside/AGENTS.md"), f.path("code/app/link"))
			_ = os.Rename(f.path("code/app/link"), f.path(file))
			_ = os.WriteFile(f.path("code/app/plain"), []byte(oldText), 0o644)
			_ = os.Rename(f.path("code/app/plain"), f.path(file))
		},
	}
	for name, race := range races {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.write(file, oldText)
			f.write("outside/AGENTS.md", oldText)
			env := f.env()
			p := f.create(appID, f.change(file, newText))
			stop, stopped := make(chan struct{}), make(chan struct{})
			go func() {
				defer close(stopped)
				for {
					select {
					case <-stop:
						return
					default:
						race(f)
					}
				}
			}()
			for range 300 {
				if _, err := f.store.Apply(p.ID, env); err == nil {
					// Undone or not, the next round needs an open proposal.
					_, _ = f.store.Undo(p.ID, env)
				}
				f.tamper(p.ID, func(p *Proposal) { p.Status = StatusOpen })
			}
			close(stop)
			<-stopped
			f.holds("outside/AGENTS.md", oldText)
		})
	}
}

// The user is shown the file that really changes, also where the link is not the
// file itself but on the way to it.
func TestW2_TheRealFileIsNamedWhereALinkIsOnTheWay(t *testing.T) {
	tests := []struct {
		name, repoID, path, real string
		setUp                    func(f *fixture)
	}{
		{"a tool's directory that is a link", "", ".claude/CLAUDE.md", "~/dots/claude/CLAUDE.md", func(f *fixture) {
			f.remove(".claude")
			f.write("dots/claude/CLAUDE.md", oldText)
			f.link("dots/claude", ".claude")
		}},
		{"a tracked repository's path that is a link", appID, agentsPath, "~/code/real/AGENTS.md", func(f *fixture) {
			f.write(agentsPath, oldText)
			f.rename("code/app", "code/real")
			f.link("real", "code/app")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			tt.setUp(f)
			p := f.create(tt.repoID, f.change(tt.path, newText))
			check := func() {
				t.Helper()
				d, err := f.store.Detail(p.ID, f.env())
				f.must(err)
				if got := d.Changes[0].RealPath; got != tt.real {
					t.Errorf("%s: realPath = %q, want %q", d.Status, got, tt.real)
				}
			}
			check()
			f.apply(p.ID)
			check()
		})
	}
}

// The directory a write starts from is replaced by a link while it is opened.
func TestW2_RootSwappedWhileItIsOpened(t *testing.T) {
	const app, was = "code/app", "code/was"
	away := func(f *fixture) {
		f.rename(app, was)
		f.link(f.path("outside"), app)
	}
	tests := []struct {
		name string
		back func(f *fixture)
	}{
		{"and put back", func(f *fixture) {
			f.remove(app)
			f.rename(was, app)
		}},
		{"and left", func(*fixture) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.write(agentsPath, oldText)
			f.write("outside/AGENTS.md", oldText)
			p := f.create(appID, f.change(agentsPath, newText))
			env := f.env()
			open := openRoot
			t.Cleanup(func() { openRoot = open })
			openRoot = func(base string) (*os.Root, error) {
				away(f)
				defer tt.back(f)
				return open(base)
			}
			_, err := f.store.Apply(p.ID, env)
			wantErr(t, err, ErrStale)
			f.holds("outside/AGENTS.md", oldText)
			f.status(p.ID, StatusOpen)
		})
	}
}

// Another directory that holds the same, and no link: the one that was checked
// has been moved away, and is not written in.
func TestW2_DirectoryReplacedDuringApply(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/docs/AGENTS.md", oldText)
	p := f.create(appID, f.change("code/app/docs/AGENTS.md", newText))
	f.store.beforeWrite = func(int) {
		f.rename("code/app/docs", "code/app/was")
		f.write("code/app/docs/AGENTS.md", oldText)
	}
	_, err := f.store.Apply(p.ID, f.env())
	wantErr(t, err, ErrStale)
	f.holds("code/app/was/AGENTS.md", oldText)
	f.holds("code/app/docs/AGENTS.md", oldText)
	f.status(p.ID, StatusOpen)
}
