package instructions

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMeterRefusesOnceSpent(t *testing.T) {
	cases := []struct {
		name   string
		limit  int
		spends []int
		want   []bool
		spent  int
	}{
		{"within", 10, []int{4, 6}, []bool{true, true}, 10},
		{"over", 10, []int{4, 7}, []bool{true, false}, 4},
		{"stays refused for less", 10, []int{11, 1, 0}, []bool{false, false, false}, 0},
		{"nothing to spend", 0, []int{0, 1, 0}, []bool{true, false, false}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newMeter(tc.limit)
			for i, n := range tc.spends {
				if got := m.spend(n); got != tc.want[i] {
					t.Errorf("spend %d (number %d) = %v", n, i, got)
				}
			}
			if m.spent != tc.spent || m.over() != slices.Contains(tc.want, false) {
				t.Errorf("spent %d, over %v", m.spent, m.over())
			}
		})
	}
	var none *meter
	if !none.spend(1<<40) || none.over() || !none.call("x") {
		t.Error("no meter is no limit")
	}
}

// TestCallsAreNotMadeWithoutBudget gives each call one unit less than it costs.
func TestCallsAreNotMadeWithoutBudget(t *testing.T) {
	f := newFixture(t)
	f.write("a.md", "content")
	f.link("a.md", "l.md")
	path := f.path("a.md")
	short := func() *meter { return newMeter(callCost + len(path) - 1) }
	calls := map[string]func(m *meter) error{
		"lstat":    func(m *meter) error { _, err := m.lstat(path); return err },
		"readlink": func(m *meter) error { _, err := m.readlink(path); return err },
		"open":     func(m *meter) error { _, _, err := m.open(path); return err },
		"readFile": func(m *meter) error { _, _, err := m.readFile(path); return err },
		"readDir": func(m *meter) error {
			if entries, complete := m.readDir(path, 10); entries != nil || complete {
				return nil
			}
			return errOverBudget
		},
	}
	for name, call := range calls {
		m := short()
		if err := call(m); !errors.Is(err, errOverBudget) || m.calls != 0 || !m.over() {
			t.Errorf("%s: error %v after %d calls", name, err, m.calls)
		}
	}
	paid := newMeter(callCost + len(path) + len("content") - 1)
	if _, _, err := paid.readFile(path); !errors.Is(err, errOverBudget) || paid.calls != 1 {
		t.Errorf("content read without budget: %v", err)
	}
	enough := newMeter(callCost + len(path) + len("content"))
	if data, cut, err := enough.readFile(path); string(data) != "content" || cut || err != nil || enough.over() {
		t.Errorf("readFile = %q, %v, %v", data, cut, err)
	}
	if target, err := newMeter(scopeBudget).readlink(f.path("l.md")); target != "a.md" || err != nil {
		t.Errorf("readlink = %q, %v", target, err)
	}
}

func TestReadDirIsBounded(t *testing.T) {
	f := newFixture(t)
	const files = 2*dirBatch + 30
	for i := range files {
		f.write(fmt.Sprintf("d/%05d", i), "")
	}
	f.mkdir("d/sub")
	f.link("sub", "d/link")
	dir := f.path("d")
	listing := callCost + len(dir)
	cases := []struct {
		name     string
		limit    int
		budget   int
		want     int
		complete bool
	}{
		{"all", maxDirEntries, scopeBudget, files + 2, true},
		{"as many as there are", files + 2, scopeBudget, files + 2, false},
		{"limited", 10, scopeBudget, 10, false},
		{"limited past a batch", dirBatch + 5, scopeBudget, dirBatch + 5, false},
		{"no limit left", 0, scopeBudget, 0, false},
		{"budget for three", maxDirEntries, listing + 3*(entryCost+5), 3, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newMeter(tc.budget)
			entries, complete := m.readDir(dir, tc.limit)
			if len(entries) != tc.want || complete != tc.complete {
				t.Fatalf("%d entries, complete %v", len(entries), complete)
			}
			if !slices.IsSortedFunc(entries, func(a, b dirEntry) int { return strings.Compare(a.name, b.name) }) {
				t.Error("entries are not in order")
			}
			if m.spent > tc.budget {
				t.Errorf("spent %d of %d", m.spent, tc.budget)
			}
		})
	}
	entries, _ := newMeter(scopeBudget).readDir(dir, maxDirEntries)
	last := entries[len(entries)-2:]
	if !last[0].isLink() || last[0].name != "link" || !last[1].mode.IsDir() || entries[0].isLink() {
		t.Errorf("types = %+v", last)
	}
	if entries, complete := newMeter(scopeBudget).readDir(f.path("d/00000"), 10); entries != nil || complete {
		t.Error("a file was listed")
	}
}

// guarded are the calls that reach the file system, which only meter.go may
// make: there they are counted.
var guarded = map[string][]string{
	"os":            {"Lstat", "Stat", "ReadDir", "Readlink", "Open", "OpenFile", "ReadFile", "DirFS", "OpenRoot"},
	"path/filepath": {"EvalSymlinks", "Glob", "Walk", "WalkDir"},
}

// unmetered are the files that may make them all the same, each with its reason.
var unmetered = map[string]string{
	"meter.go":    "counts them",
	"sessions.go": "lists only the user's own projects directory, by name and time",
	"setup.go":    "looks only in the tools' own user directories, and reads one capped file there",
}

func TestTheFileSystemIsReachedThroughTheMeter(t *testing.T) {
	sources, err := filepath.Glob("*.go")
	if err != nil || len(sources) < 20 {
		t.Fatalf("sources = %d, %v", len(sources), err)
	}
	for _, source := range sources {
		if strings.HasSuffix(source, "_test.go") || unmetered[source] != "" {
			continue
		}
		for _, problem := range unmeteredCalls(t, source) {
			t.Error(problem)
		}
	}
	if got := unmeteredCalls(t, "meter.go"); len(got) == 0 {
		t.Error("the guard finds no call in meter.go, where they are")
	}
}

// unmeteredCalls lists the uses of a guarded function in a source file.
func unmeteredCalls(t *testing.T, source string) []string {
	t.Helper()
	files := token.NewFileSet()
	parsed, err := parser.ParseFile(files, source, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string][]string{}
	for _, spec := range parsed.Imports {
		path := strings.Trim(spec.Path.Value, `"`)
		name := filepath.Base(path)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		names[name] = guarded[path]
	}
	var problems []string
	ast.Inspect(parsed, func(node ast.Node) bool {
		sel, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if pkg, ok := sel.X.(*ast.Ident); ok && slices.Contains(names[pkg.Name], sel.Sel.Name) {
			problems = append(problems, fmt.Sprintf("%s uses %s.%s", files.Position(sel.Pos()), pkg.Name, sel.Sel.Name))
		}
		return true
	})
	if len(names["."]) != 0 {
		problems = append(problems, source+" dot-imports a guarded package")
	}
	return problems
}

func TestTheGuardSeesACall(t *testing.T) {
	source := filepath.Join(t.TempDir(), "a.go")
	text := "package p\n\nimport (\n\tfs \"os\"\n\t\"path/filepath\"\n)\n\nvar _, _ = fs.Stat(\"x\")\nvar _ = filepath.Join\nvar _ = filepath.EvalSymlinks\n"
	if err := os.WriteFile(source, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	got := unmeteredCalls(t, source)
	if len(got) != 2 || !strings.Contains(got[0], "fs.Stat") || !strings.Contains(got[1], "filepath.EvalSymlinks") {
		t.Errorf("problems = %v", got)
	}
}
