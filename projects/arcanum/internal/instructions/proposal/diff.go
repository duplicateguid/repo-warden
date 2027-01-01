package proposal

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

const (
	// diffContext is how many unchanged lines are shown around a change.
	diffContext = 3
	noFile      = "/dev/null"
	noNewline   = "\n\\ No newline at end of file\n"
)

// unified returns a unified diff of the texts of the file called name, or nothing
// when they are the same. created and removed say that there is no old or no new
// file.
//
// Lines that occur once in both texts are taken for the same line, and the lines
// around them compared (as the patience diff does). That gives readable diffs, not
// always the shortest, in a time that hardly depends on how the texts differ.
func unified(name, old, new string, created, removed bool) string {
	x, y := splitLines(old), splitLines(new)
	spans := changed(x, y)
	if len(spans) == 0 {
		return ""
	}
	from, to := headerName("a/"+name), headerName("b/"+name)
	if created {
		from = noFile
	}
	if removed {
		to = noFile
	}
	var out strings.Builder
	_, _ = fmt.Fprintf(&out, "--- %s\n+++ %s\n", from, to)
	for len(spans) > 0 {
		n := 1
		for n < len(spans) && spans[n].x0-spans[n-1].x1 <= 2*diffContext {
			n++
		}
		writeHunk(&out, x, y, spans[:n])
		spans = spans[n:]
	}
	return out.String()
}

// headerName quotes a name that would not stay on its line, or would not be seen
// for what it is, as a repository can name its files anything.
func headerName(name string) string {
	if strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return strconv.Quote(name)
	}
	return name
}

// splitLines cuts the text after each newline.
func splitLines(text string) []string {
	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// span says that the lines x0 to x1 of the old text became y0 to y1 of the new one.
type span struct{ x0, x1, y0, y1 int }

// pair is a line of the old text and the same line of the new one.
type pair struct{ x, y int }

// changed lists where the texts differ.
func changed(x, y []string) []span {
	var spans []span
	at := pair{}
	for _, next := range append(anchors(x, y), pair{len(x), len(y)}) {
		for at.x < len(x) && at.y < len(y) && x[at.x] == y[at.y] {
			at.x, at.y = at.x+1, at.y+1
		}
		if next.x < at.x || next.y < at.y {
			continue // among the lines just passed
		}
		end := next
		for end.x > at.x && end.y > at.y && x[end.x-1] == y[end.y-1] {
			end.x, end.y = end.x-1, end.y-1
		}
		if end != at {
			spans = append(spans, span{at.x, end.x, at.y, end.y})
		}
		at = next
	}
	return spans
}

// anchors pairs the lines that occur once in each text, leaving out those that
// changed places.
func anchors(x, y []string) []pair {
	inX, inY := uniqueLines(x), uniqueLines(y)
	var pairs []pair
	for i, line := range x {
		if _, ok := inX[line]; !ok {
			continue
		}
		if j, ok := inY[line]; ok {
			pairs = append(pairs, pair{i, j})
		}
	}
	return increasing(pairs)
}

// uniqueLines gives where each line is that occurs once.
func uniqueLines(lines []string) map[string]int {
	where := make(map[string]int, len(lines))
	repeated := map[string]bool{}
	for i, line := range lines {
		if _, ok := where[line]; ok {
			repeated[line] = true
		}
		where[line] = i
	}
	for line := range repeated {
		delete(where, line)
	}
	return where
}

// increasing returns the longest part of pairs, which are in the order of x, that
// is in the order of y too.
func increasing(pairs []pair) []pair {
	// ends[n] is the pair with the least y that ends a run of n+1, and before the
	// one that comes before each pair in its run.
	var ends []int
	before := make([]int, len(pairs))
	for i, p := range pairs {
		n, _ := slices.BinarySearchFunc(ends, p.y, func(end, y int) int { return pairs[end].y - y })
		before[i] = -1
		if n > 0 {
			before[i] = ends[n-1]
		}
		if n == len(ends) {
			ends = append(ends, i)
		} else {
			ends[n] = i
		}
	}
	if len(ends) == 0 {
		return nil
	}
	run := make([]pair, len(ends))
	for i, n := ends[len(ends)-1], len(run)-1; n >= 0; i, n = before[i], n-1 {
		run[n] = pairs[i]
	}
	return run
}

// writeHunk writes spans that are close to each other, with the lines around them.
func writeHunk(out *strings.Builder, x, y []string, spans []span) {
	first, last := spans[0], spans[len(spans)-1]
	lead := min(diffContext, first.x0)
	trail := min(diffContext, len(x)-last.x1)
	x0, x1 := first.x0-lead, last.x1+trail
	y0, y1 := first.y0-lead, last.y1+trail
	_, _ = fmt.Fprintf(out, "@@ -%s +%s @@\n", lineRange(x0, x1), lineRange(y0, y1))
	at := x0
	for _, s := range spans {
		writeLines(out, " ", x[at:s.x0])
		writeLines(out, "-", x[s.x0:s.x1])
		writeLines(out, "+", y[s.y0:s.y1])
		at = s.x1
	}
	writeLines(out, " ", x[at:x1])
}

// lineRange is how a hunk's header gives the lines from start up to end. An empty
// range is named by the line before it.
func lineRange(start, end int) string {
	if start == end {
		return fmt.Sprintf("%d,0", start)
	}
	return fmt.Sprintf("%d,%d", start+1, end-start)
}

func writeLines(out *strings.Builder, mark string, lines []string) {
	for _, line := range lines {
		out.WriteString(mark)
		if text, ended := strings.CutSuffix(line, "\n"); ended {
			out.WriteString(text + "\n")
		} else {
			out.WriteString(line + noNewline)
		}
	}
}
