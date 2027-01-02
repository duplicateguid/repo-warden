package proposal

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestUnified(t *testing.T) {
	const head = "--- a/f\n+++ b/f\n"
	tests := []struct{ name, old, new, want string }{
		{"the same", "a\n", "a\n", ""},
		{"a line in the middle", "1\n2\n3\n4\n5\n6\n7\n8\n9\n", "1\n2\n3\n4\nx\n6\n7\n8\n9\n",
			"@@ -2,7 +2,7 @@\n 2\n 3\n 4\n-5\n+x\n 6\n 7\n 8\n"},
		{"two hunks", "a\n1\n2\n3\n4\n5\n6\n7\nb\n", "A\n1\n2\n3\n4\n5\n6\n7\nB\n",
			"@@ -1,4 +1,4 @@\n-a\n+A\n 1\n 2\n 3\n@@ -6,4 +6,4 @@\n 5\n 6\n 7\n-b\n+B\n"},
		{"close changes in one hunk", "a\n1\n2\nb\n", "A\n1\n2\nB\n", "@@ -1,4 +1,4 @@\n-a\n+A\n 1\n 2\n-b\n+B\n"},
		{"repeated lines", "x\nx\n", "x\nx\nx\n", "@@ -1,2 +1,3 @@\n x\n x\n+x\n"},
		{"the newline at the end", "a\n", "a", "@@ -1,1 +1,1 @@\n-a\n+a\n\\ No newline at end of file\n"},
		{"a moved line", "a\nb\nc\n", "b\nc\na\n", "@@ -1,3 +1,3 @@\n-a\n b\n c\n+a\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := tt.want
			if want != "" {
				want = head + want
			}
			if got := unified("f", tt.old, tt.new, false, false); got != want {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// patched applies the spans of a diff to x.
func patched(x, y []string, spans []span) string {
	var out strings.Builder
	at := 0
	for _, s := range spans {
		out.WriteString(strings.Join(x[at:s.x0], ""))
		out.WriteString(strings.Join(y[s.y0:s.y1], ""))
		at = s.x1
	}
	out.WriteString(strings.Join(x[at:], ""))
	return out.String()
}

func TestChangedLeadsFromOneTextToTheOther(t *testing.T) {
	random := rand.New(rand.NewSource(1))
	text := func(lines, words int) string {
		var out strings.Builder
		for range random.Intn(lines) {
			_, _ = fmt.Fprintln(&out, random.Intn(words))
		}
		return out.String()
	}
	for i := range 3000 {
		old, new := text(12, 1+i%20), text(12, 1+i%20)
		x, y := splitLines(old), splitLines(new)
		if got := patched(x, y, changed(x, y)); got != new {
			t.Fatalf("from %q to %q: got %q", old, new, got)
		}
	}
}

func TestUnifiedIsQuickOnHostileTexts(t *testing.T) {
	var up, down, same strings.Builder
	for i := range 45000 {
		up.WriteString(strconv.Itoa(i) + "\n")
		down.WriteString(strconv.Itoa(45000-i) + "\n")
	}
	same.WriteString(strings.Repeat("\n", MaxFileBytes))
	start := time.Now()
	for _, old := range []string{up.String(), down.String(), same.String()} {
		_ = unified("f", old, up.String(), false, false)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("took %v", took)
	}
}
