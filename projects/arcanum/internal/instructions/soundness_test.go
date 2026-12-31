package instructions

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// findingsOf lists the findings for the fixture's repository and any others,
// as "kind repository: text".
func (f fixture) findingsOf(others ...RepoInput) []string {
	opts := Options{Home: f.home, Repos: append([]RepoInput{{ID: "app", Path: f.repo}}, others...), Now: func() time.Time { return testNow }}
	var texts []string
	for _, found := range Evaluate(context.Background(), Discover(context.Background(), opts)) {
		texts = append(texts, fmt.Sprintf("%s %s: %s", found.Kind, found.RepoID, found.Text))
	}
	return texts
}

func TestWholeText(t *testing.T) {
	cases := []struct {
		name, text, want string
		cut              bool
	}{
		{"not cut", "a\n@docs/guide.m", "a\n@docs/guide.m", false},
		{"last line", "a\n@docs/guide.m", "a\n", true},
		{"one line", "@docs/guide.m", "", true},
		{"open comment", "a\n<!-- x -->\nb\n<!--\n@gone.md\ntask x\n", "a\n<!-- x -->\nb\n", true},
		{"closed comment", "a\n<!-- x -->\nb\nc", "a\n<!-- x -->\nb\n", true},
	}
	for _, tc := range cases {
		if got := wholeText(tc.text, tc.cut); got != tc.want {
			t.Errorf("%s: %q", tc.name, got)
		}
	}
}

// TestAFileCutAtTheLimitGivesNoFalseFinding: of a file larger than what is
// read, the line and the comment that the limit cuts are not judged, and the
// file is not compared with another.
func TestAFileCutAtTheLimitGivesNoFalseFinding(t *testing.T) {
	fill := func(end string) string {
		return strings.Repeat("words of text\n", (MaxReadBytes-len(end))/14) + strings.Repeat("x", (MaxReadBytes-len(end))%14)
	}
	cases := map[string]func(f fixture){
		"import": func(f fixture) {
			f.write("code/app/docs/guide.md", "g")
			f.write("code/app/CLAUDE.md", fill("\n@docs/guide.m")+"\n@docs/guide.md\n")
		},
		"comment": func(f fixture) {
			f.write("code/app/CLAUDE.md", fill("\n<!--\n@gone.md\n")+"\n<!--\n@gone.md\n@also/gone.md\n-->\n")
		},
		"task": func(f fixture) {
			f.write("code/app/Taskfile.yml", "version: '3'\ntasks:\n  build: {}\n")
			f.write("code/app/CLAUDE.md", fill("\nRun `task bui")+"\nRun `task build` first.\n")
		},
		"drift": func(f fixture) {
			text := fill("")
			f.write("code/app/CLAUDE.md", text+"@AGENTS.md\n")
			f.write("code/app/AGENTS.md", text+"more\n")
		},
	}
	for name, build := range cases {
		f := newFixture(t)
		f.write("code/app/.git/HEAD", "ref")
		build(f)
		if found := f.findingsOf(); len(found) > 0 {
			t.Errorf("%s: %q", name, found)
		}
	}
}

// TestFrontmatterThatIsNotReadIsNotTakenForNone: a rule whose frontmatter is
// over a limit may be scoped to paths. It is not said to load always, which
// would count it in what every session starts with.
func TestFrontmatterThatIsNotReadIsNotTakenForNone(t *testing.T) {
	long := strings.Repeat("a", maxGlobBytes+1)
	cases := []struct {
		name, text string
		unread     bool
		paths      []string
	}{
		{"over the size", "---\npaths: \"*.go\"\n# " + strings.Repeat("c", maxFrontmatterBytes) + "\n---\n", true, nil},
		{"never closed in what is read", "---\npaths: \"*.go\"\n" + strings.Repeat("# c\n", maxFrontmatterBytes/4+1), true, nil},
		{"one long glob", "---\npaths: \"" + long + "/*.go\"\n---\n", true, nil},
		{"a long glob among others", "---\npaths: [\"*.go\", \"" + long + "\"]\n---\n", true, []string{"*.go"}},
		{"merged mapping", "---\nbase: &b {paths: \"*.go\"}\n<<: *b\n---\n", true, nil},
		{"read", "---\npaths: \"*.go\"\n---\n", false, []string{"*.go"}},
		{"none", "body\n", false, nil},
		{"not a mapping", "---\n- a\n---\n", false, nil},
		{"unclosed and short", "---\npaths: a", false, nil},
	}
	for _, tc := range cases {
		fm := parseFrontmatter(newMeter(scopeBudget), []byte(tc.text))
		if fm.unread != tc.unread || !slices.Equal(fm.Paths, tc.paths) {
			t.Errorf("%s: unread %v, paths %q", tc.name, fm.unread, fm.Paths)
		}
	}
	f := newFixture(t)
	f.write(".claude/rules/big.md", cases[0].text+strings.Repeat("word ", 8000))
	f.write(".claude/rules/small.md", "always\n")
	report := f.discover()
	if big := f.file(report, ".claude/rules/big.md"); big.Loads != LoadsPaths || big.LoadedAtStart(ToolClaude) {
		t.Errorf("the rule that was not read loads %q", big.Loads)
	}
	if small := f.file(report, ".claude/rules/small.md"); small.Loads != LoadsAlways {
		t.Errorf("the rule without frontmatter loads %q", small.Loads)
	}
}

// TestARepositoryCannotChangeWhatIsSaidOfAnother: importing a file of another
// repository, or of the user, adds nothing to what the report says of that
// file. Otherwise a cloned repository could hide the other's findings or make
// some up, whichever of the two is looked through first.
func TestARepositoryCannotChangeWhatIsSaidOfAnother(t *testing.T) {
	build := func(hostile bool) (fixture, []RepoInput) {
		f := newFixture(t)
		f.write("code/app/.git/HEAD", "ref")
		f.write("code/victim/.git/HEAD", "ref")
		f.write("code/victim/.github/copilot-instructions.md", "c")
		// Copilot's own files are not read for imports by their owners.
		f.write("code/victim/.github/instructions/a.instructions.md", "---\napplyTo: \"**\"\n---\nUse @types/node.js here.\n")
		f.write(".copilot/instructions/u.instructions.md", "---\napplyTo: \"**\"\n---\nUse @types/node.js here.\n")
		f.write(".claude/projects/"+projectSlug(f.path("code/victim"))+"/a.jsonl", "x")
		f.write(".claude/rules/big.md", rulePaths("*.go")+strings.Repeat("word ", 8000))
		f.write("code/app/CLAUDE.md", "x")
		if hostile {
			f.write("code/app/CLAUDE.md", "@../victim/.github/copilot-instructions.md @~/.claude/rules/big.md\n"+
				"@../victim/.github/instructions/a.instructions.md @~/.copilot/instructions/u.instructions.md\n")
			f.link(f.path("code/victim/.github/copilot-instructions.md"), "code/app/CLAUDE.local.md")
		}
		return f, []RepoInput{{ID: "app", Path: f.repo}, {ID: "victim", Path: f.path("code/victim")}}
	}
	for _, victimFirst := range []bool{false, true} {
		var seen [2][]string
		for i, hostile := range []bool{false, true} {
			f, repos := build(hostile)
			if victimFirst {
				slices.Reverse(repos)
			}
			report := Discover(context.Background(), Options{Home: f.home, Repos: repos, Now: func() time.Time { return testNow }})
			for _, found := range Evaluate(context.Background(), report) {
				if found.RepoID != "app" {
					seen[i] = append(seen[i], string(found.Kind)+" "+found.RepoID+": "+found.Text)
				}
			}
			for _, repo := range report.Repos {
				if repo.RepoID == "app" && len(repo.FileIDs) > 2 {
					t.Errorf("hostile %v: the importing repository lists %d files as its own", hostile, len(repo.FileIDs))
				}
			}
			if f.file(report, ".claude/rules/big.md").LoadedAtStart(ToolClaude) {
				t.Errorf("hostile %v: the user's scoped rule is said to load at the start", hostile)
			}
			if tools := f.file(report, "code/victim/.github/copilot-instructions.md").Tools; !slices.Equal(tools, []Tool{ToolCopilot}) {
				t.Errorf("hostile %v, victim first %v: the other repository's file is read by %v", hostile, victimFirst, tools)
			}
		}
		if len(seen[0]) == 0 || !slices.Equal(seen[0], seen[1]) {
			t.Errorf("victim first %v: findings %q without the import, %q with it", victimFirst, seen[0], seen[1])
		}
	}
}

// TestWhatIsOutsideARepositoryGivesOneAnswer: a Taskfile include, a linked
// directory and a linked workflows directory that lead out of the repository
// change nothing in the report, whether or not their target exists.
func TestWhatIsOutsideARepositoryGivesOneAnswer(t *testing.T) {
	cases := map[string]func(f fixture){
		"include": func(f fixture) {
			f.write("code/app/Taskfile.yml", "version: '3'\nincludes:\n  probe: "+f.path("secret/Taskfile.yml")+"\ntasks:\n  a: {}\n")
			f.write("code/app/CLAUDE.md", "Run `task probe` and `task probe:x`.\n")
		},
		"linked directory": func(f fixture) {
			f.link(f.path("secret"), "code/app/out")
			f.write("code/app/CLAUDE.md", "x")
			f.write("code/app/.claude/rules/r.md", rulePaths("out/*.yml"))
		},
		"workflows": func(f fixture) {
			f.link(f.path("secret"), "code/app/.github/workflows")
		},
	}
	for name, build := range cases {
		var seen [2][]string
		for i, exists := range []bool{false, true} {
			f := newFixture(t)
			f.write("code/app/.git/HEAD", "ref")
			if exists {
				f.write("secret/Taskfile.yml", "version: '3'\ntasks:\n  default: {}\n")
				f.write("secret/ci.yml", "on: push\n")
			}
			build(f)
			seen[i] = f.findingsOf()
		}
		if !slices.Equal(seen[0], seen[1]) {
			t.Errorf("%s: %q with nothing there, and %q with something", name, seen[0], seen[1])
		}
	}
}

// TestANamespaceAloneIsNotSaidToBeUndefined: "task docs" runs the default task
// of the Taskfile included as docs, which may be remote or not readable.
func TestANamespaceAloneIsNotSaidToBeUndefined(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/.git/HEAD", "ref")
	f.write("code/app/Taskfile.yml", "version: '3'\nincludes:\n  docs: https://example.com/Taskfile.yml\n  gen: '{{.DIR}}/Taskfile.yml'\ntasks:\n  a: {}\n")
	f.write("code/app/CLAUDE.md", "Run `task docs`, `task gen` and `task nothing`.\n")
	found := f.findingsOf()
	if len(found) != 1 || !strings.Contains(found[0], "task nothing") {
		t.Errorf("findings %q", found)
	}
}

// TestTaskLookupsArePaidForByTheirBytes: an alias is looked up by all of its
// bytes, and the Taskfiles above a directory are found once for the directory.
func TestTaskLookupsArePaidForByTheirBytes(t *testing.T) {
	f := newFixture(t)
	long := strings.Repeat("n", 4000)
	f.write("code/app/Taskfile.yml", "version: '3'\ntasks:\n  a:\n    aliases: ["+strings.Repeat(long+", ", 30)+"b]\n")
	deep := "code/app/" + strings.Repeat(strings.Repeat("d", 100)+"/", 7)
	f.mkdir(deep)
	s := testScope(scopeBudget, f.repo)
	if defined, told := s.tasks.defines(s.tasks.chain(f.repo, f.repo), "b"); !defined || !told {
		t.Fatalf("defined %v, told %v", defined, told)
	}
	if least := 30 * len(long) / lookupShare; s.m.spent < least {
		t.Errorf("30 aliases of 4000 bytes spent %d, want at least %d", s.m.spent, least)
	}
	dir := strings.TrimSuffix(f.path(deep), string(os.PathSeparator))
	before := s.m.spent
	first := s.tasks.chain(f.repo, dir)
	built := s.m.spent - before
	before = s.m.spent
	var again []string
	used := allocated(func() { again = s.tasks.chain(f.repo, dir) })
	if !slices.Equal(first, []string{f.path("code/app/Taskfile.yml")}) || !slices.Equal(first, again) {
		t.Errorf("chains %q and %q", first, again)
	}
	if built < 7*(partCost+400/chainShare) || s.m.spent != before || used > 1<<10 {
		t.Errorf("building spent %d; asking again spent %d and allocated %d", built, s.m.spent-before, used)
	}
	if out := testScope(100, f.repo); out.tasks.chain(f.repo, dir) != nil || !out.m.over() {
		t.Error("a chain was built without budget")
	}
}

func TestEndsOfLeavesSetsAlone(t *testing.T) {
	cases := map[string][]string{
		"**/*.{ts,tsx}": {"ts", "tsx"},
		"{p,[x{a,b]c}":  {""},
		"src/*.go":      {".go"},
	}
	for pattern, want := range cases {
		if got := endsOf(pattern); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", pattern, got, want)
		}
	}
}

// TestDriftComparesARepositorysOwnFiles: a file of another repository that a
// rule imports is not one of the main files that should agree.
func TestDriftComparesARepositorysOwnFiles(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/.git/HEAD", "ref")
	f.write("code/b/.git/HEAD", "ref")
	f.write("code/app/CLAUDE.md", "one\n")
	f.write("code/b/CLAUDE.md", "two\n")
	f.write("code/app/.claude/rules/r.md", "@../../../b/CLAUDE.md\n")
	if found := f.findingsOf(RepoInput{ID: "b", Path: f.path("code/b")}); len(found) != 0 {
		t.Errorf("findings %q", found)
	}
}

// TestRulesLeaveAPartialRepositoryAlone: of a repository that was not looked
// through, nothing is said that a file not seen could make untrue.
func TestRulesLeaveAPartialRepositoryAlone(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/.git/HEAD", "ref")
	f.write("code/app/CLAUDE.md", "one\n")
	f.write("code/app/AGENTS.md", "two\n")
	f.write("code/b/.git/HEAD", "ref")
	f.write("code/b/.github/copilot-instructions.md", "c")
	f.write(".claude/projects/"+projectSlug(f.path("code/b"))+"/a.jsonl", "x")
	opts := Options{Home: f.home, Repos: []RepoInput{{ID: "app", Path: f.repo}, {ID: "b", Path: f.path("code/b")}}, Now: func() time.Time { return testNow }}
	report := Discover(context.Background(), opts)
	kinds := func(r Report) []string {
		var kinds []string
		for _, found := range Evaluate(context.Background(), r) {
			kinds = append(kinds, string(found.Kind)+" "+found.RepoID)
		}
		return kinds
	}
	if got, want := kinds(report), []string{"wrong_tool b", "drift app"}; !slices.Equal(got, want) {
		t.Fatalf("findings %q, want %q", got, want)
	}
	for i := range report.Repos {
		report.Repos[i].Partial = true
	}
	if got := kinds(report); len(got) != 0 {
		t.Errorf("findings %q for partial repositories", got)
	}
}

// TestHonestGlobsAreNotSaidToMatchNothing: globs that the program cannot read
// as the tools do, and globs for directories that are not looked in, give no
// finding.
func TestHonestGlobsAreNotSaidToMatchNothing(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/.git/HEAD", "ref")
	f.write("code/app/CLAUDE.md", "x")
	f.write("code/app/app/[slug]/CLAUDE.md", "See @docs/v1.2 for more.")
	f.write("code/app/app/[slug]/.claude/rules/nested.md", "x")
	f.mkdir("code/app/app/[slug]/docs/v1.2")
	f.write("code/app/app/[slug]/page.tsx", "")
	f.write("code/app/app/(group)/page.tsx", "")
	f.write("code/app/internal/worktrees/a.go", "")
	f.write("code/app/node_modules/x/index.js", "")
	f.write("code/app/a.test.ts", "")
	globs := []string{`app/\\[slug\\]/*.tsx`, "*.@(test|spec).ts", "a.test.{t..u}s", "internal/worktrees/*.go", "node_modules/**", "app/", "app/(group)/*.tsx"}
	f.write("code/app/.claude/rules/r.md", "---\npaths:\n  - '"+strings.Join(globs, "'\n  - '")+"'\n  - 'gone/*.go'\n---\n")
	found := f.findingsOf()
	if len(found) != 1 || !strings.Contains(found[0], "gone/*.go") {
		t.Errorf("findings %q", found)
	}
}

// TestALinkedMakefileGivesOneAnswer: a Makefile or a Taskfile that is a link
// out of the repository counts the same whether it leads to a file, to a
// directory or nowhere.
func TestALinkedMakefileGivesOneAnswer(t *testing.T) {
	var seen []string
	for _, target := range []string{"nothing", "file", "dir"} {
		f := newFixture(t)
		f.write("code/app/.git/HEAD", "ref")
		f.write("secret/file", "x")
		f.mkdir("secret/dir")
		f.link(f.path("secret/"+target), "code/app/Makefile")
		f.link(f.path("secret/"+target), "code/app/Taskfile.yml")
		// A link at the deepest level of the rules that are walked.
		f.link(f.path("secret/"+target), "code/app/.claude/rules/1/2/3/4/5/6/7/8/l")
		f.write("code/app/Taskfile.yaml", "version: '3'\ntasks:\n  a: {}\n")
		f.write("code/app/sub/CLAUDE.md", "Run `task zz`.\n")
		seen = append(seen, strings.Join(f.findingsOf(), "\n"))
	}
	if seen[0] != seen[1] || seen[1] != seen[2] {
		t.Errorf("answers differ: %q", seen)
	}
}
