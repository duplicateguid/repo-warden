package instructions

import (
	"path/filepath"
	"regexp"
	"strings"
)

var (
	// importPattern matches an "@path" at the start of a line or after a space;
	// a backslash escapes a space in the path.
	importPattern = regexp.MustCompile(`(?:^|\s)@((?:\\ |[^\s"'` + "`" + `])+)`)
	codeSpan      = regexp.MustCompile("`[^`\n]*`")
	htmlComment   = regexp.MustCompile(`(?s)<!--.*?-->`)
	fencePattern  = regexp.MustCompile("^\\s*(```|~~~)")
	trailingPunct = ".,;:!?)]}>"
	homeRefPrefix = "~/"
)

// proseLines returns text without fenced blocks, code spans and comments,
// which imports are not read from.
func proseLines(text string) []string {
	var lines []string
	fence := ""
	for _, line := range strings.Split(text, "\n") {
		if match := fencePattern.FindStringSubmatch(line); match != nil {
			switch fence {
			case "":
				fence = match[1]
			case match[1]:
				fence = ""
			}
			continue
		}
		if fence == "" {
			lines = append(lines, line)
		}
	}
	prose := htmlComment.ReplaceAllString(strings.Join(lines, "\n"), "")
	return strings.Split(codeSpan.ReplaceAllString(prose, " "), "\n")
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
		for _, match := range importPattern.FindAllStringSubmatch(line, -1) {
			ref := strings.ReplaceAll(strings.TrimRight(match[1], trailingPunct), `\ `, " ")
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

// meant reports whether the reference is taken for an import: it names a
// file, or looks like the name of one that is missing. A word with a dot in it
// that names a directory is no import.
func (i Import) meant() bool {
	return i.Exists || filepath.Ext(i.Ref) != "" && !i.dir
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
