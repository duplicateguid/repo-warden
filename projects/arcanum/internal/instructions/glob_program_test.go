package instructions

import (
	"math/rand/v2"
	"strings"
	"testing"
)

// randomText is n characters of the alphabet.
func randomText(r *rand.Rand, alphabet []string, n int) string {
	var b strings.Builder
	for range n {
		b.WriteString(alphabet[r.IntN(len(alphabet))])
	}
	return b.String()
}

// TestGlobProgramsAgreeWithTheExpressions: wherever a glob gets a program, the
// regular expression that globs were matched with before says the same of
// every path.
func TestGlobProgramsAgreeWithTheExpressions(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	globChars := []string{"a", "b", "a", "/", "/", "*", "*", "**/", "?", "[", "]", "{", "}", ",", "!", "-", ".", "^", "é", "\\"}
	pathChars := []string{"a", "b", "a", "/", ".", "-", "é", "[", ",", "\\", "^", "!", "{", "}"}
	compiled, compared := 0, 0
	for range 30000 {
		pattern := randomText(r, globChars, 1+r.IntN(12))
		program, ok := compileGlob(pattern)
		if !ok {
			continue
		}
		compiled++
		expr, err := globMatcher(pattern)
		if err != nil {
			t.Fatalf("%q has a program, and no expression: %v", pattern, err)
		}
		for range 40 {
			path := randomText(r, pathChars, r.IntN(10))
			if r.IntN(3) == 0 {
				// A path made from the glob matches more often.
				path = strings.NewReplacer("*", "a", "?", "b", "{", "", "}", "", ",", "", "[", "", "]", "").Replace(pattern)
			}
			m := newMeter(scopeBudget)
			got, told := program.match(m, path)
			if want := expr.MatchString(path); got != want || !told {
				t.Fatalf("%q on %q: %v, told %v, and the expression says %v", pattern, path, got, told, want)
			}
			compared++
		}
	}
	if compiled < 10000 {
		t.Errorf("only %d globs got a program", compiled)
	}
	t.Logf("%d globs, %d paths", compiled, compared)
}

func TestGlobProgramsRefuseWhatTheyCannotRead(t *testing.T) {
	refused := []string{"a}b", "{a,b", "{a,{b}", "[!]a]", "[z-a]", "[a[b]", "a\xffb", "}", `a\[b`, "*.@(a|b).ts", "x+(a)", "a.{1..3}"}
	for _, pattern := range refused {
		if _, ok := compileGlob(pattern); ok {
			t.Errorf("%q has a program", pattern)
		}
	}
	accepted := map[string]string{
		"": "", "[": "[", "[]": "[]", "a,b": "a,b", "{a,b}": "b", "{,a}": "", "{a,{b,c}}d": "cd",
		"{id}": "{id}", "{}": "{}", "{{a,b}}": "{b}", "{x,{y}}": "{y}", "{[,]}": "{,}", "a/{*}.go": "a/{b}.go",
		"[a-c]x": "bx", "app/(group)/*.tsx": "app/(group)/x.tsx", "a..b": "a..b", "[!a]": "/", "[^a]": "b", "**": "a/b/c", "**/x": "x", "a/**/b": "a/b", "***": "abc", "é?": "éé",
	}
	for pattern, path := range accepted {
		program, ok := compileGlob(pattern)
		if !ok {
			t.Errorf("%q has no program", pattern)
			continue
		}
		if matched, told := program.match(newMeter(scopeBudget), path); !matched || !told {
			t.Errorf("%q does not match %q", pattern, path)
		}
	}
}

// TestAGlobCostsItsSteps: matching is paid for by the instructions gone
// through, so that a glob which keeps many ways open costs more than one that
// does not, and none costs more than its length for each character.
func TestAGlobCostsItsSteps(t *testing.T) {
	path := strings.Repeat("a", 250)
	cases := []struct {
		pattern string
		atLeast int
		atMost  int
	}{
		{"**/*.go", 250, 3 * 250},
		{"b*", 0, 2},
		{"*" + strings.Repeat("?", 200) + "z", 250 * 100 / globStepShare, 250 * 4 * 202 / globStepShare},
		{"*" + strings.Repeat("a", 200) + "z", 250 * 100 / globStepShare, 250 * 4 * 202 / globStepShare},
		{"{" + strings.Repeat("a*b,", 15) + "b}", 250, 250 * 100 / globStepShare},
		// A set is gone through for each character it is tried on.
		{"*[" + strings.Repeat("Z", 1000) + "]", 250 * 1000 / globStepShare, 250 * 1010 / globStepShare * 2},
	}
	for _, tc := range cases {
		program, ok := compileGlob(tc.pattern)
		if !ok {
			t.Fatalf("%.20q has no program", tc.pattern)
		}
		m := newMeter(scopeBudget)
		var matched, told bool
		used := allocated(func() { matched, told = program.match(m, path) })
		if matched || !told || m.spent < tc.atLeast || m.spent > tc.atMost {
			t.Errorf("%.20q: matched %v, told %v, spent %d, want %d to %d", tc.pattern, matched, told, m.spent, tc.atLeast, tc.atMost)
		}
		if used > 1<<10 {
			t.Errorf("%.20q: a match allocated %d bytes", tc.pattern, used)
		}
		if tc.atLeast == 0 {
			continue
		}
		if matched, told := program.match(newMeter(m.spent-1), path); matched || told {
			t.Errorf("%.20q without budget: matched %v, told %v", tc.pattern, matched, told)
		}
	}
}
