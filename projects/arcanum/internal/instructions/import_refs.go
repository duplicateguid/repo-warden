package instructions

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	// importPattern matches an "@path" at the start of a line or after a space;
	// a backslash escapes a space in the path.
	importPattern = regexp.MustCompile(`(?:^|\s)@((?:\\ |[^\s"'` + "`" + `])+)`)
	// codeSpan is a code span within one line, as the task rule reads one.
	codeSpan    = regexp.MustCompile("`[^`\n]*`")
	htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	listMarker  = regexp.MustCompile(`^[ \t]*(?:[-+*]|\d{1,9}[.)])(?:[ \t]+|$)`)
	fenceOpener = regexp.MustCompile("^[ \t]*(`{3,}|~{3,})(.*)$")
	// blockStart matches a line that no code span reaches into from above.
	blockStart    = regexp.MustCompile(`^[ \t]*(?:#{1,6}(?:[ \t]|$)|\||(?:[-+*]|\d{1,9}[.)])[ \t])`)
	heading       = regexp.MustCompile(`^ {0,3}#{1,6}(?:[ \t]|$)`)
	trailingPunct = ".,;:!?)]}>"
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
	lines = strings.Split(htmlComment.ReplaceAllString(strings.Join(lines, "\n"), ""), "\n")
	return withoutSpans(lines)
}

// withoutSpans removes code spans, which may run over several lines of one
// block but not from one block into another.
func withoutSpans(lines []string) []string {
	var out []string
	start := 0
	flush := func(end int) {
		if end > start {
			block := stripSpans(strings.Join(lines[start:end], "\n"))
			out = append(out, strings.Split(block, "\n")...)
		}
		start = end
	}
	for i, line := range lines {
		text := strings.TrimLeft(line, " \t")
		switch {
		case strings.TrimSpace(text) == "":
			flush(i)
			start = i + 1
		case (text[0] == '#' || text[0] == '|' || strings.IndexByte(listStarts, text[0]) >= 0) && blockStart.MatchString(line):
			flush(i)
			if text[0] == '#' && heading.MatchString(line) {
				flush(i + 1)
			}
		}
	}
	flush(len(lines))
	return out
}

// stripSpans replaces each code span of block with a space. A span runs from a
// string of backticks to the next one of the same length; a string with no such
// partner is text. The work is linear in the length of block.
func stripSpans(block string) string {
	runs := backtickRuns(block)
	closer := closers(block, runs)
	var out strings.Builder
	kept := 0
	for i := 0; i < len(runs); i++ {
		end := closer[i]
		if end < 0 {
			continue
		}
		_, _ = out.WriteString(block[kept:opening(block, runs[i])])
		_ = out.WriteByte(' ')
		kept, i = runs[end][1], end
	}
	_, _ = out.WriteString(block[kept:])
	return out.String()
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
			ref := refOf(match[1])
			if ref == "" || len(ref) > maxPathBytes || seen[ref] {
				continue
			}
			// A copy, so that the reference does not keep the whole text.
			ref = strings.Clone(ref)
			seen[ref] = true
			imported, ok := c.importOf(from, ref)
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

// refOf is the path that a matched reference names: without the punctuation
// that follows it and without a "#" part, which points inside the file.
func refOf(match string) string {
	path, _, _ := strings.Cut(strings.TrimRight(match, trailingPunct), "#")
	return strings.ReplaceAll(strings.TrimRight(path, trailingPunct), `\ `, " ")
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
