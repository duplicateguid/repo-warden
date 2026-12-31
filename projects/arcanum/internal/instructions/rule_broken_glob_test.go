package instructions

import "testing"

// How the two tools match "paths" and "applyTo", read on 2026-12-31:
//
//   - Claude Code, https://code.claude.com/docs/en/memory#path-specific-rules:
//     a pattern is relative to the directory that holds ".claude"; "[" starts a
//     bracket expression, and a literal one is written "\[" ; braces expand.
//     It also says that "*.md" matches at any depth and "/*.md" at the top only.
//   - GitHub Copilot,
//     https://docs.github.com/en/copilot/how-tos/configure-custom-instructions/add-repository-instructions:
//     patterns are separated by commas; "*.py" matches in one directory and
//     "**/*.py" at any depth. It says nothing about brackets or braces.
//
// Neither says what braces without a comma are. They are read as themselves, as
// a shell reads them. A "[...]" is a set, unless something is named just so.

// missingGlob is the finding for a pattern of the rule r.md.
func missingGlob(pattern string) []string {
	return []string{".claude/rules/r.md applies to \"" + pattern + "\", which matches no file."}
}

// globCase is a repository with one rule for the pattern, and the other files.
func globCase(name, pattern string, want []string, others ...string) ruleCase {
	files := map[string]string{"code/app/.claude/rules/r.md": "---\npaths: '" + pattern + "'\n---\nbody\n"}
	for _, other := range others {
		files["code/app/"+other] = ""
	}
	return ruleCase{name: name, files: files, want: want}
}

func TestBracesAndSetsThatAreNames(t *testing.T) {
	const page = "app/[slug]/page.tsx"
	runRuleCases(t, KindBroken, []ruleCase{
		globCase("braces without a comma", "app/{id}/page.tsx", nil, "app/{id}/page.tsx"),
		globCase("braces without a comma are not dropped", "app/{id}/page.tsx", missingGlob("app/{id}/page.tsx"), "app/id/page.tsx"),
		globCase("braces at the end", "app/{id}", nil, "app/{id}"),
		globCase("a directory named like a set", page, nil, page),
		globCase("the directory without the file", page, nil, "app/[slug]/layout.tsx"),
		globCase("a file named like a set", "pages/[id].tsx", nil, "pages/[id].tsx"),
		globCase("a set that matches", "v[0-9]/a", nil, "v1/a"),
		globCase("a set with no such name", page, missingGlob(page), "app/blog/page.tsx"),
		globCase("a set that is never closed", "a[/x", missingGlob("a[/x"), "b/x"),
	})
}

func TestSkippedDirectories(t *testing.T) {
	const (
		inSource   = "src/worktrees/a.wt"
		module     = "node_modules/m/a.wt"
		linkedTree = ".claude/worktrees/w/a.wt"
	)
	runRuleCases(t, KindBroken, []ruleCase{
		globCase("worktrees in the sources", "**/*.wt", nil, inSource),
		globCase("a star over them", "src/*/a.wt", nil, inSource),
		globCase("an alternative over them", "src/{worktrees,other}/a.wt", nil, inSource),
		globCase("named outright", "src/worktrees/*.wt", nil, inSource),
		globCase("named and empty", "src/worktrees/*.go", missingGlob("src/worktrees/*.go"), inSource),
		globCase("any depth over a linked worktree", "**/*.wt", nil, linkedTree),
		globCase("a star over a linked worktree", ".claude/*/w/a.wt", nil, linkedTree),
		globCase("an alternative over a linked worktree", ".claude/{worktrees,x}/w/a.wt", nil, linkedTree),
		globCase("any depth over modules", "**/*.wt", nil, module),
		globCase("an alternative over modules", "{node_modules,lib}/**", nil, module),
		globCase("a glob that stays outside", "src/**/*.wt", missingGlob("src/**/*.wt"), module, "src/a.go"),
		globCase("one directory only", "*.wt", missingGlob("*.wt"), module, linkedTree),
		globCase("git is not for matching", "**/*.wt", missingGlob("**/*.wt"), "a.go"),
		{
			name: "below a subdirectory",
			files: map[string]string{
				"code/app/sub/.github/instructions/a.instructions.md": "---\napplyTo: \"**/*.wt\"\n---\n",
				"code/app/node_modules/a.wt":                          "",
			},
			want: []string{"sub/.github/instructions/a.instructions.md applies to \"**/*.wt\", which matches no file."},
		},
	})
}

// TestRulingOutCostsItsBudget: a glob is not reported when the budget ends
// while the directories that were not looked in, or the names, are gone over.
func TestRulingOutCostsItsBudget(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/node_modules/a", "")
	f.write("code/app/src/b", "")
	for _, pattern := range []string{"lib/*.go", "x[ab]/*.go"} {
		tree := testScope(scopeBudget, f.repo).tree
		if !matchesNothing(t.Context(), tree, "", pattern) {
			t.Fatalf("%q was not ruled out", pattern)
		}
		g, ok := newGlob(pattern)
		if !ok {
			t.Fatalf("%q was refused", pattern)
		}
		tree.scope.m = newMeter(0)
		if tree.ruledOut(g, "", pattern) {
			t.Errorf("%q was ruled out without budget", pattern)
		}
		tree.skipped = nil
		if len(setParts(pattern)) > 0 && tree.ruledOut(g, "", pattern) {
			t.Errorf("%q was ruled out without budget for names", pattern)
		}
	}
}

// TestASkippedDirectoryThatCannotBeKept: without the budget to note it, the
// listing is partial, so that no glob is reported.
func TestASkippedDirectoryThatCannotBeKept(t *testing.T) {
	tree := testScope(scopeBudget, newFixture(t).repo).tree
	tree.scope.m = newMeter(0)
	tree.skip("", "node_modules")
	if !tree.partial || len(tree.skipped) != 0 {
		t.Errorf("partial %v, skipped %q", tree.partial, tree.skipped)
	}
}

// listCase is a repository with one rule whose paths are a list of the one
// pattern, and the other files.
func listCase(name, pattern string, want []string, others ...string) ruleCase {
	tc := globCase(name, pattern, want, others...)
	tc.files["code/app/.claude/rules/r.md"] = "---\npaths:\n  - '" + pattern + "'\n---\nbody\n"
	return tc
}

// TestAGlobThatNamesADirectory: a directory named outright is what the glob is
// for, though no file has that name.
func TestAGlobThatNamesADirectory(t *testing.T) {
	const file = "src/api/x.ts"
	runRuleCases(t, KindBroken, []ruleCase{
		globCase("a directory", "src/api", nil, file),
		globCase("from the root", "/src/api", nil, file),
		globCase("from here", "./src/api", nil, file),
		globCase("a directory with literal braces", "app/{id}", nil, "app/{id}/page.tsx"),
		globCase("no such directory", "src/web", missingGlob("src/web"), file),
		globCase("a directory further down only", "api", missingGlob("api"), file),
		globCase("no file in the directory", "src/api/*.go", missingGlob("src/api/*.go"), file),
		{
			name: "below a subdirectory",
			files: map[string]string{
				"code/app/sub/.claude/rules/r.md": rulePaths("src/api"),
				"code/app/sub/src/api/x.ts":       "",
			},
		},
	})
}

// TestAnItemOfAListIsOnePattern: its commas are part of it. As a tool may also
// read it as several, it is reported only if none of those matches either.
func TestAnItemOfAListIsOnePattern(t *testing.T) {
	const comma = "src/a,b.ts"
	runRuleCases(t, KindBroken, []ruleCase{
		listCase("a file with a comma", comma, nil, comma),
		listCase("reported once", comma, missingGlob(comma), "src/c.ts"),
		listCase("several that all match", "src/*.ts, lib/*.go", nil, "src/a.ts", "lib/a.go"),
		listCase("several of which one matches", "src/*.ts, lib/*.go", nil, "lib/a.go"),
		listCase("several that match nothing", "src/*.ts, lib/*.go", missingGlob("src/*.ts, lib/*.go"), "a.md"),
		listCase("a part that cannot be told", "!src/**, lib/*.go", nil, "a.md"),
		listCase("a comma at the end", "src/*.ts,", missingGlob("src/*.ts,"), "a.md"),
		globCase("a text is several", "src/*.ts, lib/*.go", missingGlob("lib/*.go"), "src/a.ts"),
	})
}
