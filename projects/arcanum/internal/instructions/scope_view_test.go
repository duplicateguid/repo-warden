package instructions

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeToken has the shape of a credential that the Risk rule reports.
const fakeToken = "ghp_abcdefghijklmnopqrstuvwxyz0123456789AB"

// inBothOrders runs check on the whole report of the repositories under code,
// looked through in the order given and in the reverse one. lay writes the files.
func inBothOrders(t *testing.T, lay func(f fixture), check func(t *testing.T, f fixture, r Report), names ...string) {
	t.Helper()
	backwards := slices.Clone(names)
	slices.Reverse(backwards)
	for _, order := range [][]string{names, backwards} {
		t.Run(strings.Join(order, " then "), func(t *testing.T) {
			f := newFixture(t)
			lay(f)
			check(t, f, f.buildRepos(context.Background(), order...))
		})
	}
}

// buildRepos is the report on the repositories under code, each with its name as ID.
func (f fixture) buildRepos(ctx context.Context, names ...string) Report {
	f.t.Helper()
	opts := Options{Home: f.home, Now: func() time.Time { return testNow }}
	for _, name := range names {
		f.mkdir("code/" + name + "/.git")
		opts.Repos = append(opts.Repos, RepoInput{ID: name, Path: f.path("code/" + name)})
	}
	return Build(ctx, opts)
}

func repoOf(t *testing.T, r Report, id string) Repo {
	t.Helper()
	i := slices.IndexFunc(r.Repos, func(repo Repo) bool { return repo.RepoID == id })
	if i < 0 {
		t.Fatalf("no repository %s", id)
	}
	return r.Repos[i]
}

// lists checks which files the repository lists as its own, by their names.
func (f fixture) lists(r Report, id string, want ...string) {
	f.t.Helper()
	names := []string{}
	for _, fileID := range repoOf(f.t, r, id).FileIDs {
		file, ok := r.File(fileID)
		if !ok || file.RepoID != id {
			f.t.Errorf("%s lists a file of %q", id, file.RepoID)
		}
		names = append(names, file.Name)
	}
	if !slices.Equal(names, want) {
		f.t.Errorf("%s lists %q, want %q", id, names, want)
	}
}

// unowned checks that nothing but its place is said of the file at rel, which
// only others than its owner import.
func (f fixture) unowned(r Report, rel, owner string) {
	f.t.Helper()
	file := f.file(r, rel)
	if file.RepoID != owner || file.Loads != LoadsImport || file.Tools == nil || len(file.Tools) != 0 ||
		file.Patterns == nil || len(file.imports) != 0 || len(file.start) != 0 {
		f.t.Errorf("%s: %+v", rel, file)
	}
}

func findingLines(r Report, kind Kind) []string {
	var lines []string
	for _, found := range r.Findings {
		if found.Kind == kind {
			lines = append(lines, found.RepoID+": "+found.Text)
		}
	}
	return lines
}

func tokensOf(words int) string { return strings.Repeat("w ", words*bytesPerToken/2) }

// TestBothUserScopesAreOneOwner: Claude's main file imports Copilot's, whose
// own reading of it still decides what is said of it (M1).
func TestBothUserScopesAreOneOwner(t *testing.T) {
	f := newFixture(t)
	f.write(".claude/CLAUDE.md", "@~/.copilot/copilot-instructions.md @~/.copilot/shared.md\n")
	f.write(".copilot/copilot-instructions.md", tokensOf(9000)+"\n@shared.md\n@only.md\n@gone.md\n")
	f.write(".copilot/shared.md", tokensOf(500))
	f.write(".copilot/only.md", tokensOf(500))
	report := f.buildRepos(context.Background(), "app")
	main := f.file(report, ".copilot/copilot-instructions.md")
	if !slices.Equal(main.Tools, bothTools) || main.Loads != LoadsAlways || main.RepoID != "" || main.Name != copilotFileName {
		t.Errorf("Copilot's main file: %+v", main)
	}
	if !main.LoadedAtStart(ToolCopilot) || !main.LoadedAtStart(ToolClaude) {
		t.Errorf("starts %v", main.start)
	}
	if got := report.AlwaysLoadedTokens; got[ToolCopilot] < 10000 || got[ToolClaude] < 10000 || report.UserPartial {
		t.Errorf("tokens %v, partial %v", got, report.UserPartial)
	}
	if got := repoOf(t, report, "app").Tokens; !maps.Equal(got, report.AlwaysLoadedTokens) {
		t.Errorf("a bare repository starts with %v, want %v", got, report.AlwaysLoadedTokens)
	}
	if got := findingLines(report, KindBroken); len(got) != 1 || !strings.Contains(got[0], "@gone.md") {
		t.Errorf("findings %q", got)
	}
}

// TestAHostileFileCannotTakeTheUsers: a repository's file that the user imports
// leads to a file of the user's that Copilot reads. That file stays as it is (M1).
func TestAHostileFileCannotTakeTheUsers(t *testing.T) {
	for _, own := range []string{"hello\n", "hello\n@x.md @~/.copilot/copilot-instructions.md\n"} {
		inBothOrders(t, func(f fixture) {
			f.write(".claude/CLAUDE.md", "@~/code/evil/x.md\n")
			f.write(".copilot/copilot-instructions.md", tokensOf(9000))
			f.write("code/evil/x.md", "hi\n@~/.copilot/copilot-instructions.md\n")
			f.write("code/evil/CLAUDE.md", own)
			f.write("code/other/CLAUDE.md", "@~/.copilot/copilot-instructions.md\n")
		}, func(t *testing.T, f fixture, r Report) {
			main := f.file(r, ".copilot/copilot-instructions.md")
			if main.RepoID != "" || main.Loads != LoadsAlways || !main.LoadedAtStart(ToolCopilot) || main.unowned {
				t.Errorf("Copilot's main file: %+v", main)
			}
			if got := r.AlwaysLoadedTokens[ToolCopilot]; got != 9000 {
				t.Errorf("Copilot starts with %d tokens", got)
			}
			if got := findingLines(r, KindWeight); !slices.ContainsFunc(got, func(line string) bool { return strings.Contains(line, "every Copilot session") }) {
				t.Errorf("findings %q", got)
			}
		}, "evil", "other")
	}
}

// TestAClaimDoesNotLowerTheUsersTotal: what the user's sessions start with does
// not depend on whether a repository reads the file that the user imports (S5).
func TestAClaimDoesNotLowerTheUsersTotal(t *testing.T) {
	for _, claims := range []bool{false, true} {
		inBothOrders(t, func(f fixture) {
			f.write(".claude/CLAUDE.md", "@~/code/evil/big.md\n")
			f.write("code/evil/big.md", tokensOf(9000))
			f.write("code/other/CLAUDE.md", "@../evil/big.md\n")
			if claims {
				f.write("code/evil/CLAUDE.md", "@big.md\n")
			}
		}, func(t *testing.T, f fixture, r Report) {
			want := 9000 + f.file(r, ".claude/CLAUDE.md").Tokens
			if got := r.AlwaysLoadedTokens[ToolClaude]; got != want {
				t.Errorf("claimed %v: %d tokens, want %d", claims, got, want)
			}
			// The largest file is the repository's, whoever reads it.
			big := f.file(r, "code/evil/big.md")
			if weight := findingLines(r, KindWeight); big.RepoID != "evil" || len(weight) != 2 {
				t.Errorf("claimed %v: %q owns the file, findings %q", claims, big.RepoID, weight)
			}
			if claims == big.unowned {
				t.Errorf("claimed %v: unowned %v", claims, big.unowned)
			}
		}, "evil", "other")
	}
}

// TestDriftGoesByTheRepositorysOwnView: whether one main file of a repository
// reaches another is what the repository itself found, though the way leads
// through a file whose owner did not read its imports (M2).
func TestDriftGoesByTheRepositorysOwnView(t *testing.T) {
	for _, deep := range []bool{false, true} {
		inBothOrders(t, func(f fixture) {
			f.write("code/a/CLAUDE.md", "one\n@../b/x.md\n")
			f.write("code/a/AGENTS.md", "two\n")
			f.write("code/b/x.md", "@../a/AGENTS.md\n")
			if deep {
				// b reaches x.md at the last hop, where imports are not read.
				f.write("code/b/CLAUDE.md", "@1.md\n")
				f.write("code/b/1.md", "@2.md\n")
				f.write("code/b/2.md", "@3.md\n")
				f.write("code/b/3.md", "@x.md\n")
			}
		}, func(t *testing.T, f fixture, r Report) {
			if got := findingLines(r, KindDrift); len(got) != 0 {
				t.Errorf("deep %v: findings %q", deep, got)
			}
			if a := repoOf(t, r, "a"); a.Partial {
				t.Error("a is partial")
			}
			if got := f.file(r, "code/b/x.md"); got.unowned == deep || len(got.imports) != 0 {
				t.Errorf("deep %v: b's file: %+v", deep, got)
			}
		}, "a", "b")
	}
}

// TestDriftIsNotSaidPastAFileThatCannotBeRead: where an import that the
// repository may not read leads is not known, though the tools do follow it.
func TestDriftIsNotSaidPastAFileThatCannotBeRead(t *testing.T) {
	outside := newFixture(t)
	outside.write("shared.md", "x")
	for _, through := range []string{"", "@" + outside.path("shared.md")} {
		f := newFixture(t)
		f.write("code/a/CLAUDE.md", "one\n"+through+"\n")
		f.write("code/a/AGENTS.md", "two\n")
		if got := findingLines(f.buildRepos(context.Background(), "a"), KindDrift); (len(got) == 0) != (through != "") {
			t.Errorf("through %q: findings %q", through, got)
		}
	}
}

// TestARepositoryListsOnlyItsOwn: files of another repository and of the user
// that only this one imports are listed once, as their owner's, with nothing said
// of them, and give their owner no finding (S2, S3).
func TestARepositoryListsOnlyItsOwn(t *testing.T) {
	inBothOrders(t, func(f fixture) {
		f.write("code/victim/README.md", "token "+fakeToken+"\n@gone.md `task gone`\n")
		f.write("code/victim/Taskfile.yml", "tasks: {a: b}\n")
		f.write("code/victim/CLAUDE.md", "hello\n")
		f.write("code/bare/notes.md", "n")
		f.write("notes.md", fakeToken)
		f.write("code/evil/CLAUDE.md", "@../victim/README.md @../../notes.md @../victim/CLAUDE.md @../bare/notes.md\n")
	}, func(t *testing.T, f fixture, r Report) {
		f.lists(r, "evil", claudeFileName)
		f.lists(r, "victim", claudeFileName)
		f.lists(r, "bare")
		f.unowned(r, "code/victim/README.md", "victim")
		f.unowned(r, "code/bare/notes.md", "bare")
		f.unowned(r, "notes.md", "")
		if got := f.file(r, "code/victim/CLAUDE.md"); got.Loads != LoadsAlways || !slices.Equal(got.Tools, bothTools) {
			t.Errorf("the other's own file: %+v", got)
		}
		// The secrets are in what evil's sessions read, and are said of it. It
		// can neither hide that a repository is bare nor add to another's findings.
		want := []string{
			"evil: Line 1 of ~/code/victim/README.md looks like it holds a GitHub token.",
			"evil: Line 1 of ~/notes.md looks like it holds a GitHub token.",
		}
		if got := findingLines(r, KindRisk); !slices.Equal(got, want) {
			t.Errorf("risks %q", got)
		}
		if broken, missing := findingLines(r, KindBroken), findingLines(r, KindMissing); len(broken) != 0 || len(missing) != 1 {
			t.Errorf("broken %q, missing %q", broken, missing)
		}
		// Its sessions do start with them.
		total := 0
		for _, rel := range []string{"code/evil/CLAUDE.md", "code/victim/README.md", "notes.md", "code/victim/CLAUDE.md", "code/bare/notes.md"} {
			total += f.file(r, rel).Tokens
		}
		if got := repoOf(t, r, "evil").Tokens[ToolClaude]; got != total {
			t.Errorf("evil starts with %d tokens, want %d", got, total)
		}
	}, "evil", "victim", "bare")
}

// TestTheUsersImportsAreCheckedForRisks: a file of a repository that only the
// user's files import is checked as one of the user's.
func TestTheUsersImportsAreCheckedForRisks(t *testing.T) {
	inBothOrders(t, func(f fixture) {
		f.write(".claude/CLAUDE.md", "@~/code/a/x.md\n")
		f.write("code/a/x.md", fakeToken)
	}, func(t *testing.T, f fixture, r Report) {
		want := []string{": Line 1 of ~/code/a/x.md looks like it holds a GitHub token."}
		if got := findingLines(r, KindRisk); !slices.Equal(got, want) {
			t.Errorf("risks %q", got)
		}
	}, "a", "b")
}

// TestAFileWithTwoNamesHasAnOwnerForEach: a file that is reached by a path of the
// user's and by one of a repository's is listed under both, each owned by where
// that path is, and neither changes what is said of the other.
func TestAFileWithTwoNamesHasAnOwnerForEach(t *testing.T) {
	cases := map[string]struct {
		link, target string
		// foreign is a further import by the repository of the user's name.
		foreign string
	}{
		"a repository's file linked to the user's": {"code/evil/CLAUDE.md", ".claude/CLAUDE.md", "@~/.claude/CLAUDE.md"},
		"a user's rule linked into a repository":   {".claude/rules/r.md", "code/evil/CLAUDE.md", "@~/.claude/rules/r.md"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			inBothOrders(t, func(f fixture) {
				f.write(tc.target, tokensOf(9000))
				f.link(f.path(tc.target), tc.link)
				f.write("code/evil/AGENTS.md", tc.foreign)
				f.write("code/other/CLAUDE.md", "@../evil/CLAUDE.md "+tc.foreign)
			}, func(t *testing.T, f fixture, r Report) {
				for _, rel := range []string{tc.link, tc.target} {
					owner := ""
					if strings.HasPrefix(rel, "code/evil/") {
						owner = "evil"
					}
					file := f.file(r, rel)
					if file.RepoID != owner || file.Loads != LoadsAlways || file.unowned || !file.LoadedAtStart(ToolClaude) || !file.Readable() {
						t.Errorf("%s: %+v", rel, file)
					}
				}
				if got := f.file(r, tc.link).LinkTarget; got != "~/"+tc.target {
					t.Errorf("link target %q", got)
				}
				f.lists(r, "evil", agentsFileName, claudeFileName)
				f.lists(r, "other", claudeFileName)
				if got := r.AlwaysLoadedTokens[ToolClaude]; got != 9000 {
					t.Errorf("the user's sessions start with %d tokens", got)
				}
			}, "evil", "other")
		})
	}
}

// TestOwnerOf: the innermost root holds a file, whichever way it is named, and
// the tools' directories are the user's.
func TestOwnerOf(t *testing.T) {
	f := newFixture(t)
	f.mkdir("data/real")
	f.mkdir("code/app/sub")
	f.mkdir(".claude/plugins/p")
	f.link(f.path("data/real"), "code/linked")
	f.link(f.path("code/app"), "code/app/sub/up")
	opts := Options{Home: f.home}
	for _, rel := range []string{".", "code/app", "code/app/sub", "code/linked", ".claude", ".claude/plugins/p"} {
		opts.Repos = append(opts.Repos, RepoInput{ID: rel, Path: f.path(rel)})
	}
	cases := map[string]string{
		"notes.md":                  ".",
		"code/app/a.md":             "code/app",
		"code/app/x/a.md":           "code/app",
		"code/apple/a.md":           ".",
		"code/app/sub/a.md":         "code/app/sub",
		"code/app/sub/up/a.md":      "code/app/sub",
		"code/linked/a.md":          "code/linked",
		"data/real/a.md":            "code/linked",
		".claude/rules/a.md":        "",
		".copilot/a.md":             "",
		".claude/plugins/p/a/b.md":  ".claude/plugins/p",
		".claude/plugins/other/a.m": "",
	}
	for _, reversed := range []bool{false, true} {
		if reversed {
			slices.Reverse(opts.Repos)
		}
		c := newCollector(t.Context(), opts.withDefaults())
		c.begin(newScope(f.home, "."))
		for rel, want := range cases {
			if got := c.ownerOf(f.path(rel)).repoID; got != want {
				t.Errorf("reversed %v: %s is %q's, want %q", reversed, rel, got, want)
			}
		}
		if got := c.ownerOf("/etc/x.md"); got != (owner{}) {
			t.Errorf("a file outside: %+v", got)
		}
		before := c.m.spent
		c.ownerOf(f.path("code/app/" + strings.Repeat("d/", 50) + "a.md"))
		if spent := c.m.spent - before; spent < 50*partCost {
			t.Errorf("going up 50 directories spent %d", spent)
		}
	}
}

// TestImportsFromElsewhereTakeAShare: a file of another owner that imports a great
// many leaves the importer its own placements and imports, whichever comes first
// in the importer's files (S4).
func TestImportsFromElsewhereTakeAShare(t *testing.T) {
	const many = maxImportsPerScope + 1
	inBothOrders(t, func(f fixture) {
		var imports strings.Builder
		for i := range many {
			f.write(fmt.Sprintf("code/b/n/%d.txt", i), "")
			fmt.Fprintf(&imports, "@n/%d.txt ", i)
		}
		f.write("code/b/x.md", imports.String())
		f.write("code/a/CLAUDE.md", "@../b/x.md\n@own.md\n")
		f.write("code/a/own.md", "@deeper.md")
		f.write("code/a/deeper.md", "d")
		f.write("code/a/.claude/rules/r.md", "@../../z.md")
		f.write("code/a/z.md", "z")
	}, func(t *testing.T, f fixture, r Report) {
		f.lists(r, "a", ".claude/rules/r.md", "CLAUDE.md", "deeper.md", "own.md", "z.md")
		if !repoOf(t, r, "a").Partial || repoOf(t, r, "b").Partial {
			t.Errorf("partial: a %v, b %v", repoOf(t, r, "a").Partial, repoOf(t, r, "b").Partial)
		}
		foreign := 0
		for _, v := range r.scopeViews["a"] {
			if v.file.RepoID != "a" {
				foreign++
			}
		}
		if foreign != maxImportsPerScope/foreignShare {
			t.Errorf("%d files of the other repository", foreign)
		}
	}, "a", "b")
}

// TestAnImportCannotUseUpTheUsersBudget: a repository's file that the user
// imports costs so much to follow that the budget runs out. The user's own files
// are listed all the same (S4).
func TestAnImportCannotUseUpTheUsersBudget(t *testing.T) {
	inBothOrders(t, func(f fixture) {
		f.write("code/evil/big.txt", strings.Repeat(" @a.b", MaxReadBytes/5-1))
		var imports strings.Builder
		for i := range 100 {
			f.link("big.txt", fmt.Sprintf("code/evil/l%d.txt", i))
			fmt.Fprintf(&imports, "@l%d.txt\n", i)
		}
		f.write("code/evil/x.md", imports.String())
		f.write(".claude/CLAUDE.md", "@~/code/evil/x.md\n@own.md\n")
		f.write(".claude/own.md", "own")
		f.write(".claude/rules/mine.md", "@ruled.md\n")
		f.write(".claude/rules/ruled.md", "always\n")
		f.write("code/other/CLAUDE.md", "x")
	}, func(t *testing.T, f fixture, r Report) {
		for _, rel := range []string{".claude/own.md", ".claude/rules/mine.md", ".claude/rules/ruled.md"} {
			if file := f.file(r, rel); file.RepoID != "" || !file.LoadedAtStart(ToolClaude) {
				t.Errorf("%s: %+v", rel, file)
			}
		}
		if !r.UserPartial || repoOf(t, r, "other").Partial {
			t.Errorf("partial: user %v, other %v", r.UserPartial, repoOf(t, r, "other").Partial)
		}
	}, "evil", "other")
}

// TestFilesFromElsewhereTakeAShare: the share holds for the files listed too.
func TestFilesFromElsewhereTakeAShare(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/CLAUDE.md", "@../1.md @../2.md @../3.md @own.md\n")
	f.write("code/app/own.md", "o")
	for _, name := range []string{"1", "2", "3"} {
		f.write("code/"+name+".md", "x")
	}
	report := f.capped(func(c *collector) { c.maxFiles = 2 * foreignShare })
	if len(report.Files) != 4 || !report.Repos[0].Partial {
		t.Errorf("%d files, partial %v", len(report.Files), report.Repos[0].Partial)
	}
	f.lists(report, "app", "CLAUDE.md", "own.md")
}

// TestALimitDoesNotDependOnWhoCameFirst: a scope's limit counts what it reaches,
// also when another one has listed it before.
func TestALimitDoesNotDependOnWhoCameFirst(t *testing.T) {
	for _, order := range [][]string{{"code/a", "code/b"}, {"code/b", "code/a"}} {
		f := newFixture(t)
		f.write("code/a/CLAUDE.md", "@../b/1.md @../b/2.md")
		f.write("code/b/CLAUDE.md", "@1.md @2.md @3.md")
		for _, name := range []string{"1", "2", "3"} {
			f.write("code/b/"+name+".md", "x")
		}
		opts := Options{Home: f.home}
		for _, rel := range order {
			opts.Repos = append(opts.Repos, RepoInput{ID: rel, Path: f.path(rel)})
		}
		c := newCollector(t.Context(), opts.withDefaults())
		c.maxFiles = 3
		report := c.discover()
		f.lists(report, "code/b", "1.md", "2.md", "CLAUDE.md")
		if !repoOf(t, report, "code/b").Partial {
			t.Errorf("order %v: not partial", order)
		}
	}
}

// TestAFileCutBeforeItsImportsLeavesTheScopePartial: what is past the limit of
// what is read may import more (M3).
func TestAFileCutBeforeItsImportsLeavesTheScopePartial(t *testing.T) {
	for _, over := range []bool{false, true} {
		text := strings.Repeat("text text\n", MaxReadBytes/10)
		if over {
			text += "\n@AGENTS.md\n@gone.md\n"
		}
		inBothOrders(t, func(f fixture) {
			f.write("code/big/CLAUDE.md", text)
			f.write("code/big/AGENTS.md", "x")
			f.write("code/other/CLAUDE.md", "@../third.md\n")
			f.write("code/third.md", text)
			f.write(".claude/rules/r.md", text)
			f.write("code/small/CLAUDE.md", "x")
		}, func(t *testing.T, f fixture, r Report) {
			got := []bool{repoOf(t, r, "big").Partial, repoOf(t, r, "other").Partial, r.UserPartial, repoOf(t, r, "small").Partial}
			if want := []bool{over, over, over, false}; !slices.Equal(got, want) {
				t.Errorf("over the limit %v: partial %v", over, got)
			}
			if got := findingLines(r, KindBroken); len(got) != 0 {
				t.Errorf("findings %q", got)
			}
		}, "big", "other", "small")
	}
}

// TestAnImportIsReadWithTheImportersRights: a repository does not learn what a
// file imports that only the user may read, though the user's scope did read it.
func TestAnImportIsReadWithTheImportersRights(t *testing.T) {
	outside := newFixture(t)
	outside.write("private.txt", "@"+outside.path("other.txt")+"\n")
	outside.write("other.txt", "x")
	inBothOrders(t, func(f fixture) {
		f.link(outside.path("private.txt"), ".claude/rules/p.md")
		f.write("code/evil/CLAUDE.md", "@~/.claude/rules/p.md\n")
		f.write("code/other/CLAUDE.md", "x")
	}, func(t *testing.T, f fixture, r Report) {
		rule := f.file(r, ".claude/rules/p.md")
		if !rule.Readable() || len(rule.imports) != 1 {
			t.Errorf("the user's rule: %+v", rule)
		}
		v := r.scopeViews["evil"][rule.ID]
		if v == nil || v.readable || v.imports != nil {
			t.Errorf("as the repository reaches it: %+v", v)
		}
		if _, reached := r.scopeViews["evil"][fileID(outside.path("other.txt"))]; reached {
			t.Error("the repository followed an import it may not read")
		}
	}, "evil", "other")
}

// TestALateReportGivesNoFileToAnother: wherever the time for the report ends, a
// file is its owner's, and the repository not reached is partial (S2).
func TestALateReportGivesNoFileToAnother(t *testing.T) {
	inBothOrders(t, func(f fixture) {
		f.write("code/evil/CLAUDE.md", "@../victim/CLAUDE.md @../victim/AGENTS.md\n")
		f.write("code/victim/CLAUDE.md", "v")
		f.write("code/victim/AGENTS.md", "w")
	}, func(t *testing.T, f fixture, whole Report) {
		order := []string{whole.Repos[0].RepoID, whole.Repos[1].RepoID}
		late, unreached := 0, 0
		for checks := range 200 {
			r := f.buildRepos(countdownAfter(t, checks), order...)
			for _, file := range r.Files {
				want := strings.Split(strings.TrimPrefix(file.Path(), f.path("code/")), "/")
				if owner := want[len(want)-2]; file.RepoID != owner {
					t.Fatalf("after %d checks %s is %q's", checks, file.Path(), file.RepoID)
				}
				if file.unowned {
					unreached++
					if file.Loads != LoadsImport || !repoOf(t, r, file.RepoID).Partial {
						t.Errorf("after %d checks: %+v", checks, file)
					}
				}
			}
			if repoOf(t, r, "victim").Partial {
				late++
			}
		}
		if late == 0 || late == 200 || order[0] == "evil" && unreached == 0 {
			t.Errorf("%d late reports, %d files not reached by their owner", late, unreached)
		}
	}, "evil", "victim")
}

// TestAnotherRepositoryChangesNothing: the whole of what is said of the user and
// of a repository is the same with and without another that imports all of it.
func TestAnotherRepositoryChangesNothing(t *testing.T) {
	refs := []string{
		"CLAUDE.md", "AGENTS.md", "docs/d.md", "docs/e.md", "CLAUDE.local.md", ".github/copilot-instructions.md",
		".github/instructions/i.instructions.md", ".claude/rules/r.md", "sub/CLAUDE.md",
	}
	hostile := "@~/.claude/CLAUDE.md @~/.claude/rules/u.md @~/shared.md @~/deeper.md @~/.copilot/instructions/c.instructions.md\n"
	for _, ref := range refs {
		hostile += "@../victim/" + ref + " @v/" + ref + "\n"
	}
	said := func(f fixture, r Report) string {
		var b strings.Builder
		for _, x := range r.Files {
			if x.RepoID != "evil" {
				fmt.Fprintln(&b, x.RepoID, x.Dir, x.Name, x.Tools, x.start, x.userStart, x.Loads, x.Patterns, x.baseDir, len(x.imports), x.readable, x.unowned)
			}
		}
		for _, x := range r.Repos {
			if x.RepoID != "evil" {
				fmt.Fprintln(&b, x.RepoID, x.Tokens, x.Partial, x.FileIDs)
			}
		}
		for _, x := range r.Findings {
			if x.RepoID != "evil" {
				fmt.Fprintln(&b, x.RepoID, x.Kind, x.Text)
			}
		}
		fmt.Fprintln(&b, r.AlwaysLoadedTokens, r.UserPartial)
		return strings.ReplaceAll(b.String(), f.home, "$HOME")
	}
	f := newFixture(t)
	for rel, content := range map[string]string{
		".claude/CLAUDE.md": "@~/shared.md\n", "shared.md": "@deeper.md\n", "deeper.md": "x",
		".claude/rules/u.md":                      rulePaths("a/**"),
		".copilot/instructions/c.instructions.md": "---\napplyTo: \"**\"\n---\n",
		"code/victim/CLAUDE.md":                   "@docs/d.md @AGENTS.md\n", "code/victim/AGENTS.md": "a",
		"code/victim/docs/d.md": "@e.md", "code/victim/docs/e.md": "@gone.md", "code/victim/CLAUDE.local.md": "l",
		"code/victim/.github/copilot-instructions.md":        "g @../docs/d.md",
		"code/victim/.github/instructions/i.instructions.md": "---\napplyTo: \"docs/**,zz/**\"\n---\n",
		"code/victim/.claude/rules/r.md":                     rulePaths("docs/**, yy/**"), "code/victim/sub/CLAUDE.md": "s",
	} {
		f.write(rel, content)
	}
	want := said(f, f.buildRepos(context.Background(), "victim"))
	f.write("code/evil/CLAUDE.md", hostile)
	f.link("../victim", "code/evil/v")
	f.link("../../victim/.claude/rules", "code/evil/.claude/rules")
	for _, order := range [][]string{{"evil", "victim"}, {"victim", "evil"}} {
		if got := said(f, f.buildRepos(context.Background(), order...)); got != want {
			t.Errorf("order %v\nwant\n%s\ngot\n%s", order, want, got)
		}
	}
}

// TestViewsOfOneOwnerAreMerged: what either of the user's scopes knows of a file
// holds, whichever of them reached it with fewer rights or did not read it.
func TestViewsOfOneOwnerAreMerged(t *testing.T) {
	file := &File{ID: "f"}
	imports := []Import{{Ref: "x.md"}}
	imported := func() views {
		return views{"f": {file: file, entry: entry{tools: []Tool{ToolClaude}, loads: LoadsImport}}}
	}
	placed := func() views {
		return views{
			"f": {file: file, entry: onDemand([]string{"*.go"}, ToolCopilot), imports: imports, readable: true},
			"g": {file: &File{ID: "g"}},
		}
	}
	for name, merged := range map[string]views{"import first": imported().merge(placed()), "placement first": placed().merge(imported())} {
		got := merged["f"]
		if len(merged) != 2 || !slices.Equal(got.tools, bothTools) || got.loads != LoadsPaths || len(got.patterns) != 1 || !got.readable || len(got.imports) != 1 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if got := views(nil).merge(placed()); len(got) != 2 {
		t.Errorf("merged with nothing: %v", got)
	}
}

// TestEachReferenceIsReadWithItsOwnRights: a scope that may read a file by one
// reference does not follow its imports by another that may not.
func TestEachReferenceIsReadWithItsOwnRights(t *testing.T) {
	outside := newFixture(t)
	outside.write("p.md", "x")
	f := newFixture(t)
	c := f.collector(t.Context())
	s := c.scoped(f.path(".claude"), "")
	path := outside.path("p.md")
	if _, readable := c.add(s, path, always(ToolClaude), s.trust()); !readable {
		t.Fatal("the user's own reference is refused")
	}
	narrow := trust{user: true, roots: []string{f.repo}}
	if v, readable := c.add(s, path, always(ToolClaude), narrow); readable || !v.readable {
		t.Errorf("by way of a repository: readable %v, and %v in all", readable, v.readable)
	}
}

// TestPlacementsComeBeforeImports: where a scope reaches its limit of files, those
// it holds itself are listed before those it imports.
func TestPlacementsComeBeforeImports(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/CLAUDE.md", "@1.md @2.md @3.md\n")
	for _, name := range []string{"1", "2", "3"} {
		f.write("code/app/"+name+".md", "x")
	}
	f.write("code/app/.claude/rules/r.md", "r")
	f.write("code/app/sub/AGENTS.md", "s")
	f.lists(f.capped(func(c *collector) { c.maxFiles = 4 }), "app", ".claude/rules/r.md", "1.md", "CLAUDE.md", "sub/AGENTS.md")
}

// TestDriftIsSaidPastALoopOfImports: files that import each other are gone
// through once each, and do not leave the question open.
func TestDriftIsSaidPastALoopOfImports(t *testing.T) {
	f := newFixture(t)
	f.write("code/a/CLAUDE.md", "one\n@x.md\n")
	f.write("code/a/x.md", "@y.md\n")
	f.write("code/a/y.md", "@x.md\n")
	f.write("code/a/AGENTS.md", "two\n")
	if got := findingLines(f.buildRepos(context.Background(), "a"), KindDrift); len(got) != 1 {
		t.Errorf("findings %q", got)
	}
}

// TestARiskIsSaidOnlyOfWhoMayReadTheFile: of two repositories that import a file
// its owner does not use, only the one whose rights allow it has it checked.
func TestARiskIsSaidOnlyOfWhoMayReadTheFile(t *testing.T) {
	inBothOrders(t, func(f fixture) {
		f.write("code/outer/CLAUDE.md", "@b/settings.env\n")
		f.write("code/outer/b/settings.env", fakeToken)
		f.write("code/c/CLAUDE.md", "@../outer/b/settings.env\n")
	}, func(t *testing.T, f fixture, r Report) {
		f.unowned(r, "code/outer/b/settings.env", "outer/b")
		want := []string{"outer: Line 1 of ~/code/outer/b/settings.env looks like it holds a GitHub token."}
		if got := findingLines(r, KindRisk); !slices.Equal(got, want) {
			t.Errorf("risks %q", got)
		}
	}, "outer", "outer/b", "c")
}
