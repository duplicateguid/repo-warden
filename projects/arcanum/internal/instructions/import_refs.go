package instructions

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	// importPattern matches an "@path" at the start of a line, after a space, a
	// "|" of a table or an HTML tag, with any emphasis or brackets that open
	// there; a backslash escapes a space in the path.
	importPattern = regexp.MustCompile(`(?:^|\s|\||<[^<>]*>)[*_~(\[{]*@((?:\\ |[^\s"'` + "`" + `])+)`)
	// codeSpan is a code span within one line, as the task rule reads one.
	codeSpan    = regexp.MustCompile("`[^`\n]*`")
	listMarker  = regexp.MustCompile(`^[ \t]*(?:[-+*]|\d{1,9}[.)])(?:[ \t]+|$)`)
	fenceOpener = regexp.MustCompile("^[ \t]*(`{3,}|~{3,})(.*)$")
	// blockStart matches a line that no code span reaches into from above.
	blockStart    = regexp.MustCompile(`^[ \t]*(?:#{1,6}(?:[ \t]|$)|\||(?:[-+*]|\d{1,9}[.)])[ \t])`)
	heading       = regexp.MustCompile(`^ {0,3}#{1,6}(?:[ \t]|$)`)
	trailingPunct = ".,;:!?)]}>"
	// tailMarks are what emphasis, a table cell, a hard line break and an
	// ellipsis put right after a reference.
	tailMarks = trailingPunct + `*_~|\…`
	// markupStarts begin what HTML or a Markdown link puts right after one.
	markupStarts  = []string{"<", "&", "](", "]["}
	homeRefPrefix = "~/"
	// pathPrefixes start a reference that can only be meant as a path.
	pathPrefixes = []string{homeRefPrefix, "./", "../", "/"}
	// importExtensions are those of files that instructions are written in or
	// import. A missing reference with another one is taken for a mention, such
	// as a handle or the name of a package.
	importExtensions = append([]string{".json", ".yaml", ".yml", ".toml"}, textExtensions...)
)

const (
	// codeIndent is how many columns past the text around it make a line code.
	codeIndent = 4
	tabWidth   = 4
	// listStarts are the bytes a list item can start with.
	listStarts = "-+*0123456789"
)

// blocks walks the lines of a Markdown text and tells code from prose.
type blocks struct {
	// fence is the opening fence while inside a fenced block, and fenceColumn
	// the column it is at.
	fence       string
	fenceColumn int
	// items holds the text column of each list item that is still open.
	items []int
	// boundary reports that no paragraph is open, so that an indented line
	// is code rather than the continuation of one.
	boundary bool
}

// prose returns the line, or an empty one for a line of code or a fence.
func (b *blocks) prose(line string) string {
	column := indentColumn(line)
	if b.fence != "" {
		b.closeFence(line, column)
		return ""
	}
	if strings.TrimSpace(line) == "" {
		b.boundary = true
		return ""
	}
	// The first byte of the text spares most lines the patterns.
	first := strings.TrimLeft(line, " \t")[0]
	marker, isHeading := "", first == '#' && heading.MatchString(line)
	if strings.IndexByte(listStarts, first) >= 0 {
		marker = listMarker.FindString(line)
	}
	if b.boundary || marker != "" || isHeading {
		b.closeItems(column)
	}
	if b.boundary && column >= b.textColumn()+codeIndent {
		return ""
	}
	b.boundary = isHeading
	if marker != "" {
		b.items = append(b.items, itemColumn(line, marker))
	}
	if (marker != "" || first == '`' || first == '~') && b.openFence(line[len(marker):], column+len(marker)) {
		return ""
	}
	return line
}

// openFence starts a fenced block if text opens one. A backtick fence has no
// backtick after it, or it would be a code span.
func (b *blocks) openFence(text string, column int) bool {
	match := fenceOpener.FindStringSubmatch(text)
	if match == nil || match[1][0] == '`' && strings.Contains(match[2], "`") {
		return false
	}
	b.fence, b.fenceColumn = match[1], column
	return true
}

// closeFence ends the fenced block at a fence of the same character, at least
// as long as the opening one and with nothing after it.
func (b *blocks) closeFence(line string, column int) {
	text := strings.TrimSpace(line)
	if column < b.fenceColumn+codeIndent && strings.HasPrefix(text, b.fence) && strings.Trim(text, b.fence[:1]) == "" {
		b.fence, b.boundary = "", true
	}
}

// closeItems ends the list items that a line at column is not part of.
func (b *blocks) closeItems(column int) {
	for len(b.items) > 0 && b.items[len(b.items)-1] > column {
		b.items = b.items[:len(b.items)-1]
	}
}

func (b *blocks) textColumn() int {
	if len(b.items) == 0 {
		return 0
	}
	return b.items[len(b.items)-1]
}

// itemColumn is where the text of a list item starts. After more spaces than
// make code, or none, it is one past the marker.
func itemColumn(line, marker string) int {
	bare := len(strings.TrimRight(marker, " \t"))
	if len(marker) == len(line) || len(marker)-bare > codeIndent {
		return bare + 1
	}
	return len(marker)
}

func indentColumn(line string) int {
	column := 0
	for _, r := range line {
		switch r {
		case ' ':
			column++
		case '\t':
			column += tabWidth - column%tabWidth
		default:
			return column
		}
	}
	return column
}

// proseLines returns text without code blocks, code spans and comments, which
// imports are not read from.
func proseLines(text string) []string {
	var b blocks
	b.boundary = true
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = b.prose(line)
	}
	prose := strings.Join(lines, "\n")
	return strings.Split(withoutInline(prose, codeSpans(prose, lines)), "\n")
}

// codeSpans lists where a code span of text, which lines make up, would start
// and end for each string of backticks that would open one, in order. A span may
// run over several lines of one block but not from one block into another.
func codeSpans(text string, lines []string) [][2]int {
	var spans [][2]int
	// from is where the open block starts in text, and at where the line does.
	from, at := 0, 0
	flush := func(end int) {
		if end > from {
			spans, from = appendSpans(spans, text[from:end], from), end
		}
	}
	for _, line := range lines {
		next := at + len(line) + 1
		body := strings.TrimLeft(line, " \t")
		switch {
		case strings.TrimSpace(body) == "":
			flush(at)
			from = next
		case (body[0] == '#' || body[0] == '|' || strings.IndexByte(listStarts, body[0]) >= 0) && blockStart.MatchString(line):
			flush(at)
			if body[0] == '#' && heading.MatchString(line) {
				flush(at + len(line))
			}
		}
		at = next
	}
	flush(len(text))
	return spans
}

// appendSpans adds the spans of block, which is at offset of its text. A span
// runs from a string of backticks to the next one of the same length; a string
// with no such partner is text. The work is linear in the length of block.
func appendSpans(spans [][2]int, block string, offset int) [][2]int {
	runs := backtickRuns(block)
	for i, end := range closers(block, runs) {
		if end >= 0 {
			spans = append(spans, [2]int{offset + opening(block, runs[i]), offset + runs[end][1]})
		}
	}
	return spans
}

// withoutInline removes comments from text, and puts a space for each code span,
// in one pass from the left, so that the one that starts first wins, as Markdown
// has it: a "<!--" in a span opens no comment, and a backtick in a comment opens
// no span.
func withoutInline(text string, spans [][2]int) string {
	var out strings.Builder
	comments := commentFinder{opens: finder{text, commentOpen, -1}, closes: finder{text, commentClose, -1}}
	kept := 0
	for {
		for len(spans) > 0 && spans[0][0] < kept {
			spans = spans[1:]
		}
		start, end, found := comments.from(kept)
		switch {
		case found && (len(spans) == 0 || start < spans[0][0]):
			_, _ = out.WriteString(text[kept:start])
			kept = end
		case len(spans) > 0:
			_, _ = out.WriteString(text[kept:spans[0][0]])
			_ = out.WriteByte(' ')
			kept = spans[0][1]
		default:
			_, _ = out.WriteString(text[kept:])
			return out.String()
		}
	}
}

// commentFinder finds the comments of a text from the left.
type commentFinder struct{ opens, closes finder }

// from is where the first comment at or after pos starts and ends. A "<!--"
// with no "-->" after it is text.
func (c *commentFinder) from(pos int) (start, end int, found bool) {
	size := len(c.opens.text)
	if start = c.opens.from(pos); start == size {
		return 0, 0, false
	}
	if end = c.closes.from(start + len(commentOpen)); end == size {
		return 0, 0, false
	}
	return start, end + len(commentClose), true
}

// finder finds a string at or after positions that never go back, so that the
// text is gone through once.
type finder struct {
	text, sought string
	// at is the last place found, the length of text for none and -1 before
	// the first search.
	at int
}

func (f *finder) from(pos int) int {
	if f.at < pos {
		f.at = len(f.text)
		if i := strings.Index(f.text[pos:], f.sought); i >= 0 {
			f.at = pos + i
		}
	}
	return f.at
}

// backtickRuns is where each string of backticks in block starts and ends.
func backtickRuns(block string) [][2]int {
	var runs [][2]int
	for i := 0; i < len(block); i++ {
		if block[i] != '`' {
			continue
		}
		start := i
		for i+1 < len(block) && block[i+1] == '`' {
			i++
		}
		runs = append(runs, [2]int{start, i + 1})
	}
	return runs
}

// closers is, for each string of backticks, the index of the one that would
// close a span it opens, or -1.
func closers(block string, runs [][2]int) []int {
	closer := make([]int, len(runs))
	next := map[int]int{}
	for i := len(runs) - 1; i >= 0; i-- {
		j, ok := next[runs[i][1]-opening(block, runs[i])]
		if !ok {
			j = -1
		}
		closer[i] = j
		next[runs[i][1]-runs[i][0]] = i
	}
	return closer
}

// opening is where a string of backticks starts as the opening of a span: a
// backslash before it makes the first backtick text.
func opening(block string, run [2]int) int {
	slashes := 0
	for slashes < run[0] && block[run[0]-slashes-1] == '\\' {
		slashes++
	}
	return run[0] + slashes%2
}

const (
	commentOpen  = "<!--"
	commentClose = "-->"
)

// wholeText is the part of a file's text that can be judged when the file was
// cut at the limit of what is read: the last line may lack its end, and so may
// a comment, whose text would be taken for prose. Both are left out.
func wholeText(text string, cut bool) string {
	if !cut {
		return text
	}
	text = text[:strings.LastIndexByte(text, '\n')+1]
	if open := strings.LastIndex(text, commentOpen); open > strings.LastIndex(text, commentClose) {
		text = text[:open]
	}
	return text
}

// parseImports lists the imports in text, as written in a file at from. A
// reference with no file there and no extension is taken to be a mention, and
// so is one longer than a path can be. The list ends where the scope is stopped.
func (c *collector) parseImports(from, text string) []Import {
	var imports []Import
	seen := map[string]bool{}
	for _, line := range proseLines(text) {
		if !strings.Contains(line, "@") {
			continue
		}
		for _, match := range importPattern.FindAllStringSubmatch(line, -1) {
			imported, ok := c.matchedImport(from, match[1], seen)
			if !ok {
				return imports
			}
			if imported.meant() {
				imports = append(imports, imported)
			}
		}
	}
	return imports
}

// matchedImport is the import that a match of importPattern makes in a file at
// from, or none for one in seen or one that is a mention. A reference that leads
// nowhere is looked up again without what Markdown or HTML may have put after
// it, and is a mention if that is no file either: the report cannot tell which
// of the two was meant. It fails once the scope is stopped.
func (c *collector) matchedImport(from, match string, seen map[string]bool) (Import, bool) {
	ref := refOf(match, trailingPunct)
	if !unseen(ref, seen) {
		return Import{}, true
	}
	// A copy, so that the reference does not keep the whole text.
	ref = strings.Clone(ref)
	seen[ref] = true
	imported, ok := c.importOf(from, ref)
	bare := refOf(withoutMarkup(match), tailMarks)
	if !ok || imported.Exists || imported.dir || bare == ref {
		return imported, ok
	}
	if !unseen(bare, seen) {
		return Import{}, true
	}
	found, ok := c.importOf(from, strings.Clone(bare))
	if !ok || !found.Exists {
		// Not noted in seen: the same path with nothing after it is judged by
		// itself.
		return Import{}, ok
	}
	seen[found.Ref] = true
	return found, true
}

func unseen(ref string, seen map[string]bool) bool {
	return ref != "" && len(ref) <= maxPathBytes && !seen[ref]
}

// withoutMarkup is match up to the first thing that HTML or a link starts with.
func withoutMarkup(match string) string {
	for _, start := range markupStarts {
		match, _, _ = strings.Cut(match, start)
	}
	return match
}

// refOf is the path that a matched reference names: without the characters of
// tail that follow it and without a "#" part, which points inside the file.
func refOf(match, tail string) string {
	path, _, _ := strings.Cut(strings.TrimRight(match, tail), "#")
	return strings.ReplaceAll(strings.TrimRight(path, tail), `\ `, " ")
}

// meant reports whether the reference is taken for an import: it names a
// file, or looks like the name of one that is missing. A word with a dot in it
// that names a directory is no import.
func (i Import) meant() bool {
	return i.Exists || !i.dir && looksLikeFile(i.Ref)
}

// looksLikeFile reports whether a reference to nothing is still the name of a
// file: a path with an extension, or a name with that of a text file. A handle,
// the name of a package and a version number are neither.
func looksLikeFile(ref string) bool {
	ext := filepath.Ext(ref)
	if ext == "" {
		return false
	}
	explicit := slices.ContainsFunc(pathPrefixes, func(prefix string) bool { return strings.HasPrefix(ref, prefix) })
	return explicit || slices.Contains(importExtensions, strings.ToLower(ext))
}

// importOf is the import that ref makes in a file at from. It fails once the
// scope is stopped, when whether the file exists cannot be told.
func (c *collector) importOf(from, ref string) (Import, bool) {
	if c.stopped() {
		return Import{}, false
	}
	path := c.importPath(from, ref)
	at := c.w.walk(path)
	if !c.m.report(len(ref) + len(path)) {
		return Import{}, false
	}
	return Import{Ref: ref, Path: path, Exists: at.regular, resolved: at.resolved, dir: at.dir}, true
}

func (c *collector) importPath(from, ref string) string {
	if rest, ok := strings.CutPrefix(ref, homeRefPrefix); ok {
		return filepath.Join(c.opts.Home, rest)
	}
	if filepath.IsAbs(ref) {
		return filepath.Clean(ref)
	}
	return filepath.Join(filepath.Dir(from), ref)
}
