package instructions

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// findingTexts returns the texts of the report's findings of a kind.
func findingTexts(r Report, kind Kind) []string {
	texts := []string{}
	for _, finding := range Evaluate(context.Background(), r) {
		if finding.Kind == kind {
			texts = append(texts, finding.Text)
		}
	}
	return texts
}

// ruleCase is a repository and home to lay out, and what a rule should say.
type ruleCase struct {
	name  string
	files map[string]string
	links map[string]string
	want  []string
}

func runRuleCases(t *testing.T, kind Kind, cases []ruleCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			for rel, content := range tc.files {
				f.write(rel, content)
			}
			for rel, target := range tc.links {
				f.link(target, rel)
			}
			got := findingTexts(f.discover(), kind)
			want := tc.want
			if want == nil {
				want = []string{}
			}
			// A temporary directory differs from run to run.
			for i := range got {
				got[i] = strings.ReplaceAll(got[i], f.home, "$HOME")
			}
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("findings = %q, want %q", got, want)
			}
		})
	}
}

func rulePaths(patterns string) string { return "---\npaths: \"" + patterns + "\"\n---\nbody\n" }

func TestBrokenLinksAndImports(t *testing.T) {
	runRuleCases(t, KindBroken, []ruleCase{
		{
			name:  "dangling link",
			links: map[string]string{"code/app/CLAUDE.md": "nowhere.md"},
			want:  []string{"CLAUDE.md is a symlink to $HOME/code/app/nowhere.md, which does not exist."},
		},
		{
			name:  "link to a file",
			files: map[string]string{"code/app/AGENTS.md": "a"},
			links: map[string]string{"code/app/CLAUDE.md": "AGENTS.md"},
		},
		{
			name:  "missing imports",
			files: map[string]string{".claude/CLAUDE.md": "@gone.md", "code/app/CLAUDE.md": "see @docs/no.md and @here.md", "code/app/here.md": "h"},
			want: []string{
				"CLAUDE.md imports @docs/no.md, which does not exist.",
				"~/.claude/CLAUDE.md imports @gone.md, which does not exist.",
			},
		},
	})
}

func TestBrokenGlobs(t *testing.T) {
	const rule = "code/app/.claude/rules/r.md"
	miss := func(pattern string) string {
		return ".claude/rules/r.md applies to \"" + pattern + "\", which matches no file."
	}
	runRuleCases(t, KindBroken, []ruleCase{
		{name: "nested match", files: map[string]string{rule: rulePaths("src/**/*.go"), "code/app/src/a.go": ""}},
		{name: "braces and classes", files: map[string]string{rule: rulePaths("src/*.{ts,tsx}, v[0-9]/?.md"), "code/app/src/a.tsx": "", "code/app/v1/a.md": ""}},
		{name: "hidden directory", files: map[string]string{rule: rulePaths(".github/**"), "code/app/.github/x": ""}},
		{name: "negation and bad class", files: map[string]string{rule: rulePaths("!src/**, [z-a]")}},
		{name: "user rule", files: map[string]string{".claude/rules/u.md": rulePaths("nothing/**")}},
		{
			name:  "star stays in one directory",
			files: map[string]string{rule: rulePaths("*.go, **/*.go, /src/**"), "code/app/src/a.go": ""},
			want:  []string{miss("*.go")},
		},
		{
			name: "skipped directories do not count",
			files: map[string]string{
				rule: rulePaths("**/*.js"), "code/app/node_modules/a.js": "",
				"code/app/.claude/worktrees/w/b.js": "",
			},
			want: []string{miss("**/*.js")},
		},
		{
			name:  "linked directory and a loop",
			files: map[string]string{rule: rulePaths("lib/*.go"), "shared/a.go": ""},
			links: map[string]string{"code/app/lib": "../../shared", "shared/loop": "."},
		},
		{
			name: "applyTo below a subdirectory",
			files: map[string]string{
				"code/app/sub/.github/instructions/a.instructions.md": "---\napplyTo: \"*.py,*.rb\"\n---\n",
				"code/app/sub/x.py": "", "code/app/y.rb": "",
			},
			want: []string{"sub/.github/instructions/a.instructions.md applies to \"*.rb\", which matches no file."},
		},
	})
}

func TestBrokenTasks(t *testing.T) {
	const (
		claude   = "code/app/CLAUDE.md"
		taskPath = "code/app/Taskfile.yml"
		tasks    = `version: "3"
includes:
  docs: ./docs
  remote: https://example.com/t.yml
  lib: {taskfile: lib.yml, aliases: [l]}
tasks:
  build: {aliases: [b], cmds: [go build]}
  test: go test
  "start:*": echo
`
	)
	miss := func(name string) string {
		return "CLAUDE.md names \"task " + name + "\", which the Taskfile does not define."
	}
	files := func(text string) map[string]string {
		return map[string]string{
			claude: text, taskPath: tasks,
			"code/app/docs/Taskfile.yml": "tasks:\n  serve: hugo\n",
			"code/app/lib.yml":           "tasks:\n  gen: x\n",
		}
	}
	runRuleCases(t, KindBroken, []ruleCase{
		{name: "defined", files: files("`task build` `task b` `task test X=1` `task :build` `task start:web` `task docs:serve` `task l:gen` `task lib:gen` `task remote:any`")},
		{name: "prose and flags", files: files("the task gone is done, `task --list` `task <name>` `task check-*` `a task gone` `cd web && task gone`")},
		{
			name:  "undefined",
			files: files("`task gone`\n\n```sh\n$ task build && task nope.\ntask gone\n```\n`task docs:no`"),
			want:  []string{miss("gone"), miss("nope"), miss("docs:no")},
		},
		{name: "no taskfile", files: map[string]string{claude: "`task gone`"}},
		{name: "unparsable taskfile", files: map[string]string{claude: "`task gone`", taskPath: "tasks: ["}},
		{name: "flattened remote include", files: map[string]string{claude: "`task gone`", taskPath: "includes:\n  r: {taskfile: \"{{.X}}\", flatten: true}\n"}},
		{
			name: "nested file uses its own and the root's",
			files: map[string]string{
				taskPath: "tasks:\n  root: x\n", "code/app/web/Taskfile.yml": "tasks:\n  dev: x\n",
				"code/app/web/CLAUDE.md": "`task dev` `task root` `task gone`",
			},
			want: []string{"web/CLAUDE.md names \"task gone\", which the Taskfile does not define."},
		},
	})
}

func TestGlobMatcher(t *testing.T) {
	cases := []struct {
		pattern, path string
		want          bool
	}{
		{"**", "a/b", true},
		{"a/**/b", "a/b", true},
		{"a**b", "a/b", false},
		{"a**b", "axxb", true},
		{"[!a].go", "b.go", true},
		{"[!a].go", "a.go", false},
		{"[x", "[x", true},
		{"a,b", "a,b", true},
		{"a.go", "axgo", false},
	}
	for _, tc := range cases {
		matcher, err := globMatcher(tc.pattern)
		if err != nil {
			t.Fatal(err)
		}
		if got := matcher.MatchString(tc.path); got != tc.want {
			t.Errorf("%q on %q = %v, want %v", tc.pattern, tc.path, got, tc.want)
		}
	}
}

func TestPartialTreeReportsNothing(t *testing.T) {
	tree := newEvalScope(scopeBudget, newFixture(t).path("absent")).tree
	if matchesNothing(t.Context(), tree, "", "*.go") {
		t.Error("an unreadable repository cannot be said to lack a file")
	}
}

func TestTaskWildcards(t *testing.T) {
	cases := []struct {
		pattern, name string
		want          bool
	}{
		{"build", "build", true},
		{"build", "builds", false},
		{"lint-*", "lint-go", true},
		{"lint-*", "lint-", true},
		{"lint-*", "lint", false},
		{"*", "anything", true},
		{"a*b*c", "a1b2c", true},
		{"a*b*c", "abc", true},
		{"a*b*c", "a1c", false},
		{"a*b*c", "a1b2", false},
		{"*:test", "go:test", true},
		{"*:test", "go:tests", false},
	}
	for _, tc := range cases {
		if got := matchesWildcard(tc.pattern, tc.name); got != tc.want {
			t.Errorf("%q matches %q = %v", tc.pattern, tc.name, got)
		}
	}
}
