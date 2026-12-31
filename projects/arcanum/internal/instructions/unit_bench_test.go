package instructions

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// BenchmarkUnit measures what a unit of work takes, in ns, on the costliest
// input known for each rate of meter.go: the work is done with a meter, and the
// time is divided by what it charged. A unit is meant to stay under about 100 ns
// on a current desktop. It is not a test, since time differs between machines;
// run it with
//
//	go test -run '^$' -bench Unit ./internal/instructions
//
// after changing a rate, or what a rate pays for.
func BenchmarkUnit(b *testing.B) {
	const size = 120 << 10
	fill := func(part string) string { return strings.Repeat(part, size/len(part)) }
	texts := map[string]string{
		"newlines": fill("\n"), "refs": fill("@a\n"), "spans": fill("`a`\n"), "comments": fill("<!--"),
		"tasks": fill("`task a` "), "fenced tasks": "```\n" + fill("task a;"),
		"marks":        "AKIA ASIA ghp_ github_pat_ glpat- sk-ant- sk- xox AIza npm_ -----BEGIN " + fill("A"),
		"marked lines": fill("sk-\n"), "dashes": "sk- AKIA ghp_ glpat- xox AIza npm_ " + fill("a-"),
	}
	yamls := map[string]string{
		"flow map": "{" + fill("a,") + "}", "empty keys": fill("a:\n"), "keys": fill("a: b\n"),
		"flow list": "[" + fill("a,") + "]", "list": fill("- a\n"), "nested": fill("- - - - a\n"),
	}
	for name, text := range yamls {
		b.Run("yaml/"+name, func(b *testing.B) {
			perUnit(b, func(m *meter) { parseYAML(m, []byte(text)) })
		})
	}
	c := newCollector(b.Context(), Options{Home: b.TempDir()}.withDefaults())
	for name, text := range texts {
		b.Run("imports/"+name, func(b *testing.B) {
			perUnit(b, func(m *meter) {
				c.m, c.w = m, newWalker(m)
				m.spend(importScanCost * len(text))
				c.parseImports("/nowhere/x.md", text)
			})
		})
		b.Run("tasks/"+name, func(b *testing.B) {
			perUnit(b, func(m *meter) {
				m.spend(taskScanCost * len(text))
				namedTasks(text)
			})
		})
		b.Run("risk/"+name, func(b *testing.B) {
			perUnit(b, func(m *meter) {
				m.spend(riskScanCost * len(text))
				for _, line := range strings.Split(text, "\n") {
					secretIn(m, line)
				}
			})
		})
	}
	benchmarkGlobs(b)
	benchmarkTaskLookups(b)
}

// perUnit runs work with a meter that has no limit to speak of, and reports
// the time for each unit it charged.
func perUnit(b *testing.B, work func(m *meter)) {
	b.Helper()
	units := 0
	for b.Loop() {
		m := newMeter(1 << 40)
		work(m)
		units += m.spent
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(max(units, 1)), "ns/unit")
}

func benchmarkGlobs(b *testing.B) {
	globs := map[string]string{
		"plain":        "**/nofile*",
		"alternatives": "**/*.{" + strings.Repeat("a,", maxGlobWork-3) + "b}x",
		"stars":        strings.Repeat("*a", maxGlobWork-1),
		"long":         strings.Repeat("a", maxGlobBytes-9) + "*/**/*.go",
		"classes":      strings.Repeat("[ab]", maxGlobBytes/4-1) + "*",
		"another end":  "**/*.zz",
		"questions":    "**/*" + strings.Repeat("?", 200) + "z?",
		"letters":      "**/*" + strings.Repeat("a", 200) + "z*",
	}
	root := b.TempDir()
	for i := range 500 {
		dir := filepath.Join(root, fmt.Sprintf("d%02d", i%20), strings.Repeat("a", 40), strings.Repeat("ab", 20))
		if err := os.MkdirAll(dir, 0o750); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%s%03d.go", strings.Repeat("a", 60), i)), nil, 0o600); err != nil {
			b.Fatal(err)
		}
	}
	for name, pattern := range globs {
		b.Run("glob/"+name, func(b *testing.B) {
			scope := testScope(1<<40, root)
			scope.tree.list(b.Context())
			units := 0
			for b.Loop() {
				before := scope.m.spent
				matchesNothing(b.Context(), scope.tree, "", pattern)
				units += scope.m.spent - before
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(max(units, 1)), "ns/unit")
		})
	}
	b.Run("glob/listing", func(b *testing.B) {
		perUnit(b, func(m *meter) {
			scope := newEvalScope(useKey{KindBroken, "app"}, &scopeUse{m: m}, root)
			scope.tree.list(b.Context())
		})
	})
}

func benchmarkTaskLookups(b *testing.B) {
	root := b.TempDir()
	var includes, tasks strings.Builder
	for i := range 200 {
		fmt.Fprintf(&includes, "  n%d: {taskfile: Taskfile.yml, aliases: [a%d, b%d]}\n", i, i, i)
		fmt.Fprintf(&tasks, "  t%d-*-*: x\n", i)
	}
	text := "includes:\n" + includes.String() + "tasks:\n" + tasks.String()
	file := filepath.Join(root, "Taskfile.yml")
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		b.Fatal(err)
	}
	b.Run("tasks/lookup", func(b *testing.B) {
		scope := testScope(1<<40, root)
		units := 0
		for b.Loop() {
			before := scope.m.spent
			scope.tasks.defines([]string{file}, "n1:n2:n3:n4:n5:gone")
			units += scope.m.spent - before
		}
		b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(max(units, 1)), "ns/unit")
	})
	b.Run("tasks/read", func(b *testing.B) {
		perUnit(b, func(m *meter) {
			scope := newEvalScope(useKey{KindBroken, "app"}, &scopeUse{m: m}, root)
			scope.tasks.defines([]string{file}, "gone")
		})
	})
}
