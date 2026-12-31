package instructions

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// These tests give the YAML readers texts that were costly to decode. They
// count what was charged and what was allocated, which do not depend on the
// machine, instead of timing the work.

// allocated is the memory work asks for, in bytes.
func allocated(work func()) uint64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	work()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// perByte is the most memory reading a byte of YAML may take: the parser's own
// tree takes some 250.
const perByte = 400

func frontmatterOf(block string) []byte { return []byte("---\n" + block + "---\nbody\n") }

func TestFrontmatterCostsWhatItsBytesDo(t *testing.T) {
	list := func(item string, n int) string { return "[" + strings.Repeat(item+",", n) + "]" }
	cases := []struct {
		name  string
		block string
		paths int
	}{
		{"a key repeated", strings.Repeat("a: b\n", 3000), 0},
		{"paths repeated", "paths: a\npaths: b\n" + strings.Repeat("a: b\n", 3000), 0},
		{"many globs", "paths: " + list("a", 5000) + "\n", maxPatterns},
		{"an alias repeated", "x: &x " + list("g", 100) + "\npaths: " + list("*x", 4000) + "\n", 0},
		{"a long text repeated", "x: &x \"" + strings.Repeat("a,", 4000) + "\"\npaths: " + list("*x", 2000) + "\n", 0},
		{"a long text of globs", "x: &x \"" + strings.Repeat("a,", 4000) + "\"\npaths: *x\n", maxPatterns},
		{"commas only", "x: &x \"" + strings.Repeat(",", 8000) + "\"\npaths: " + list("*x", 2000) + "\n", 0},
		{"long globs", "paths: [\"" + strings.Repeat("a", maxGlobBytes+1) + "\", b]\n", 1},
		{"a merged mapping", "x: &x {paths: a}\n<<: *x\n", 0},
		{"too large", "paths: a\n" + strings.Repeat("# c\n", maxFrontmatterBytes/4), 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := frontmatterOf(tc.block)
			m := newMeter(scopeBudget)
			var fm frontmatter
			used := allocated(func() { fm = parseFrontmatter(m, data) })
			if len(fm.Paths) != tc.paths {
				t.Errorf("%d globs, want %d", len(fm.Paths), tc.paths)
			}
			// The parse, a unit or two for each node, and what is kept.
			kept := maxPatterns * (keepCost + reportCost*maxGlobBytes + maxFrontmatterBytes)
			if limit := (yamlCost+3)*len(data) + kept; m.spent > limit || m.over() {
				t.Errorf("spent %d for %d bytes, want at most %d", m.spent, len(data), limit)
			}
			if limit := uint64(perByte * len(data)); used > limit {
				t.Errorf("allocated %d bytes for %d, want at most %d", used, len(data), limit)
			}
			// Without the budget for it, nothing is read.
			if got := parseFrontmatter(newMeter(len(tc.block)), data); len(got.Paths)+len(got.ApplyTo) != 0 {
				t.Errorf("without budget: %d globs", len(got.Paths))
			}
		})
	}
}

// TestGlobsOfAFileAreBoundedInTheReport: what the report lists of a file's
// frontmatter is bounded and paid for, however it is written.
func TestGlobsOfAFileAreBoundedInTheReport(t *testing.T) {
	f := newFixture(t)
	glob := strings.Repeat("g", maxGlobBytes)
	block := "x: &x \"" + glob + "\"\npaths: [" + strings.Repeat("*x,", 3000) + "]\n"
	const rules = 30
	for i := range rules {
		f.write(fmt.Sprintf("code/app/.claude/rules/%02d.md", i), string(frontmatterOf(block)))
	}
	report, m := f.discoverWith(scopeBudget)
	bytes := 0
	for _, file := range report.Files {
		if len(file.Patterns) > maxPatterns {
			t.Fatalf("%s lists %d globs", file.Name, len(file.Patterns))
		}
		for _, pattern := range file.Patterns {
			bytes += len(pattern)
		}
	}
	if bytes == 0 || reportCost*bytes > m.spent {
		t.Errorf("%d bytes of globs listed for %d units", bytes, m.spent)
	}
	report, m = f.discoverWith(scopeBudget / 64)
	bytes = 0
	for _, file := range report.Files {
		for _, pattern := range file.Patterns {
			bytes += len(pattern)
		}
	}
	if !m.over() || !report.Repos[0].Partial || reportCost*bytes > scopeBudget/64 {
		t.Errorf("a small budget: over %v, %d bytes of globs", m.over(), bytes)
	}
}

func TestMalformedYAMLIsRefused(t *testing.T) {
	texts := []string{
		"", "a: [", "? ? ? ?", "&a *a", "*a", "a: &a\n  b: *a", "- - - -", "{{{{", "\x00\x01", "a:\n\t- b", "%YAML 9.9\n---\na",
		strings.Repeat("[", 20000), strings.Repeat("- ", 20000) + "a", strings.Repeat("a: ", 500), "'", "\"\\x", "!!binary =",
		"a: !!merge b", "<<: 1", "? [a, b]\n: c", "--- |\n\ttext", strings.Repeat("&a ", 100) + "b",
		strings.Repeat("x", maxYAMLBytes+1),
	}
	for _, text := range texts {
		m := newMeter(scopeBudget)
		root, ok := parseYAML(m, []byte(text))
		if ok && root == nil {
			t.Errorf("%.20q parsed to nothing", text)
		}
		list, _ := pairs(m, root)
		for _, pair := range list {
			if pair.value == nil {
				t.Errorf("%.20q: %q has no value", text, pair.key)
			}
			_, _ = scalars(m, pair.value, maxPatterns)
		}
		_ = parseFrontmatter(m, frontmatterOf(text+"\n"))
		if len(text) > maxYAMLBytes && (ok || m.spent != 0) {
			t.Errorf("an oversized text was parsed, for %d units", m.spent)
		}
	}
}

// taskRepo is a repository whose CLAUDE.md names tasks, with the Taskfiles
// given by path from its root.
func taskRepo(t *testing.T, names string, taskfiles map[string]string) (fixture, Report) {
	f := newFixture(t)
	f.write("code/app/.git/HEAD", "ref")
	f.write("code/app/CLAUDE.md", names)
	for rel, text := range taskfiles {
		f.write("code/app/"+rel, text)
	}
	return f, f.untimed()
}

// untimed is discover with a clock that stands still, so that only the work
// counts, however slow the machine.
func (f fixture) untimed() Report {
	return f.capped(func(c *collector) { c.clock = tickingClock(0) })
}

// brokenRun runs the Broken rule alone, and gives its findings and its meter.
func brokenRun(t *testing.T, report Report, budget int) ([]Finding, *evaluation) {
	t.Helper()
	e := newEvaluation(t.Context(), report, flat(budget))
	e.clock = tickingClock(0)
	return brokenFindings(e), e
}

func TestTaskfilesCostWhatTheirBytesDo(t *testing.T) {
	const size = 100 << 10
	const known = "tasks: {x: y}\n"
	fill := func(part string) string { return strings.Repeat(part, size/len(part)) }
	long := strings.Repeat("n", 1000)
	cases := []struct {
		name      string
		taskfiles map[string]string
		// undefined is whether "task gone" is reported, and "task x" is not.
		undefined bool
		// over is whether the Taskfiles ask for more work than the budget gives.
		over bool
		// walks is whether each of many includes is looked for on its own, which
		// costs more than the bytes of the Taskfile do.
		walks bool
	}{
		{"a key repeated", map[string]string{"Taskfile.yml": fill("a: b\n") + known}, true, false, false},
		{"a task repeated", map[string]string{"Taskfile.yml": "tasks:\n  x: y\n" + fill("  a: b\n")}, true, false, false},
		{"a wildcard repeated", map[string]string{"Taskfile.yml": "tasks:\n  x: y\n" + fill("  a*: b\n")}, true, false, false},
		{"aliases repeated", map[string]string{
			"Taskfile.yml": "x: &x {aliases: [" + strings.Repeat("a,", 100) + "]}\ntasks:\n  x: y\n" + fill("  a: *x\n")[:4000],
		}, true, false, false},
		{"many aliases repeated", map[string]string{
			"Taskfile.yml": "x: &x {aliases: [" + strings.Repeat("a*,", 2000) + "]}\ntasks:\n" + fill("  a: *x\n"),
		}, false, true, false},
		{"a long namespace over many tasks", map[string]string{
			"Taskfile.yml": known + "includes:\n  " + long + ": sub.yml\n", "sub.yml": "tasks:\n" + fill("  t: x\n"),
		}, true, false, false},
		{"namespaces over many tasks", map[string]string{
			"Taskfile.yml": known + "includes:\n  n: {taskfile: sub.yml, aliases: [" + strings.Repeat("\""+long+"\",", maxIncludeAliases) + "]}\n",
			"sub.yml":      "tasks:\n" + fill("  t: x\n"),
		}, true, false, false},
		{"too many namespaces", map[string]string{
			"Taskfile.yml": known + "includes:\n  n: {taskfile: sub.yml, aliases: [" + strings.Repeat("a,", maxIncludeAliases+1) + "]}\n",
			"sub.yml":      known,
		}, false, false, false},
		{"namespaces repeated", map[string]string{
			"Taskfile.yml": known + "x: &x {taskfile: \"" + strings.Repeat("d/", maxPathBytes/2-8) + "\", aliases: [" + strings.Repeat("a,", maxIncludeAliases) + "]}\nincludes:\n" + fill("  n: *x\n"),
			"sub.yml":      known,
		}, true, false, true},
		{"an include repeated", map[string]string{
			"Taskfile.yml": known + "includes:\n" + fill("  m: sub.yml\n")[:20000], "sub.yml": "tasks: {a: b}\n",
		}, true, false, false},
		{"a long path repeated", map[string]string{
			"Taskfile.yml": known + "x: &x \"" + strings.Repeat("d/", maxPathBytes/2-8) + "t.yml\"\nincludes:\n" + fill("  n: *x\n"),
		}, true, false, true},
		{"includes of itself", map[string]string{"Taskfile.yml": known + "includes:\n  n: {taskfile: Taskfile.yml, flatten: true}\n"}, false, false, false},
		{"merged tasks", map[string]string{"Taskfile.yml": "x: &x {a: b}\ntasks:\n  <<: *x\n"}, false, false, false},
		{"merged aliases", map[string]string{"Taskfile.yml": "x: &x {aliases: [gone]}\ntasks:\n  x: y\n  a: {<<: *x}\n"}, false, false, false},
		{"too large", map[string]string{"Taskfile.yml": known + strings.Repeat("# c\n", maxYAMLBytes/4)}, false, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, report := taskRepo(t, "`task x` `task gone`\n", tc.taskfiles)
			bytes := 0
			for _, text := range tc.taskfiles {
				bytes += len(text)
			}
			var found []Finding
			var e *evaluation
			used := allocated(func() { found, e = brokenRun(t, report, brokenBudget) })
			m := e.use(KindBroken, "app").m
			if undefined := len(found) == 1 && strings.Contains(found[0].Text, "task gone"); undefined != tc.undefined {
				t.Errorf("findings = %v", found)
			}
			if !tc.undefined && len(found) != 0 {
				t.Errorf("findings from a Taskfile that cannot be read in full: %v", found)
			}
			if m.over() != tc.over || slices.Contains(e.unchecked(), "app") != tc.over {
				t.Errorf("over = %v, unchecked %v, after %d units", m.over(), e.unchecked(), m.spent)
			}
			// Reading and parsing each Taskfile once, a few units for each node, the
			// lookups of two names, and a sixteenth of the budget for the aliases
			// and for finding the included files.
			if limit := (yamlCost+8)*bytes + brokenBudget/16; !tc.over && !tc.walks && m.spent > limit {
				t.Errorf("spent %d for %d bytes, want at most %d", m.spent, bytes, limit)
			}
			// What is not parsed is paid for before it takes memory: a unit pays for
			// no more than two bytes.
			limit := uint64(perByte*bytes) + 1<<20
			if tc.over || tc.walks {
				limit += 2 * brokenBudget
			}
			if used > limit {
				t.Errorf("allocated %d bytes for %d, want at most %d", used, bytes, limit)
			}
		})
	}
}

// TestALookupOfATaskIsPaidFor: Taskfiles that include each other give a lookup
// many ways to go, each of which is paid for.
func TestALookupOfATaskIsPaidFor(t *testing.T) {
	taskfiles := map[string]string{"s3.yml": "tasks: {a: b}\n"}
	for i, name := range []string{"Taskfile.yml", "s1.yml", "s2.yml"} {
		var includes strings.Builder
		for n := range 300 {
			fmt.Fprintf(&includes, "  n%d: {taskfile: s%d.yml, flatten: true}\n", n, i+1)
		}
		taskfiles[name] = "includes:\n" + includes.String()
	}
	_, report := taskRepo(t, "`task gone`\n", taskfiles)
	var found []Finding
	var e *evaluation
	used := allocated(func() { found, e = brokenRun(t, report, brokenBudget) })
	if use := e.use(KindBroken, "app"); len(found) != 0 || !use.m.over() || !slices.Contains(e.unchecked(), "app") {
		t.Errorf("findings %v, over %v, unchecked %v", found, use.m.over(), e.unchecked())
	}
	if used > 64<<20 {
		t.Errorf("allocated %d bytes", used)
	}
}

// TestATaskfileIsReadOnce: the Taskfile at the root serves every directory
// below it, and is paid for once.
func TestATaskfileIsReadOnce(t *testing.T) {
	taskfile := "tasks:\n" + strings.Repeat("  build: x\n", 4000)
	spent := func(dirs int) int {
		f := newFixture(t)
		f.write("code/app/.git/HEAD", "ref")
		f.write("code/app/Taskfile.yml", taskfile)
		for i := range dirs {
			f.write(fmt.Sprintf("code/app/pkg%03d/AGENTS.md", i), "`task build` `task gone`\n")
		}
		found, e := brokenRun(t, f.untimed(), brokenBudget)
		if len(found) != dirs {
			t.Fatalf("%d findings for %d directories", len(found), dirs)
		}
		return e.use(KindBroken, "app").m.spent
	}
	one, many := spent(1), spent(41)
	if one < yamlCost*len(taskfile) {
		t.Fatalf("spent %d for a Taskfile of %d bytes", one, len(taskfile))
	}
	if each := (many - one) / 40; each > one/20 {
		t.Errorf("%d units for each further directory, of %d for the first", each, one)
	}
}

// TestTaskfilesOutsideTheRepositoryAreNotRead: an include or a link that leads
// out of the repository tells nothing of the file there.
func TestTaskfilesOutsideTheRepositoryAreNotRead(t *testing.T) {
	cases := []struct {
		name  string
		setup func(f fixture)
	}{
		{"an include", func(f fixture) { f.write("code/app/Taskfile.yml", "includes:\n  o: "+f.path("secret.yml")+"\n") }},
		{"a flattened include", func(f fixture) {
			f.write("code/app/Taskfile.yml", "includes:\n  o: {taskfile: ../../secret.yml, flatten: true}\n")
		}},
		{"a link", func(f fixture) { f.link(f.path("secret.yml"), "code/app/Taskfile.yml") }},
		{"the git directory", func(f fixture) {
			f.write("code/app/.git/config.yml", "tasks: {known: x}\n")
			f.write("code/app/Taskfile.yml", "includes:\n  o: .git/config.yml\n")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.write("code/app/.git/HEAD", "ref")
			f.write("secret.yml", "tasks: {known: x}\n")
			f.write("code/app/CLAUDE.md", "`task o:known` `task o:other` `task known` `task other`\n")
			tc.setup(f)
			for _, finding := range Evaluate(t.Context(), f.discover()) {
				if strings.Contains(finding.Text, "o:") || tc.name != "an include" && tc.name != "the git directory" {
					t.Errorf("finding %q tells what the file outside defines", finding.Text)
				}
			}
		})
	}
}
