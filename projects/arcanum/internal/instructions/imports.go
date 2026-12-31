package instructions

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	// maxImportDepth is Claude Code's limit of hops from the importing file.
	maxImportDepth = 4
	// maxImportsPerScope bounds the imports followed for the user's files or
	// for one repository.
	maxImportsPerScope = 1000
)

var (
	// importPattern matches an "@path" at the start of a line or after a space;
	// a backslash escapes a space in the path.
	importPattern  = regexp.MustCompile(`(?:^|\s)@((?:\\ |[^\s"'` + "`" + `])+)`)
	codeSpan       = regexp.MustCompile("`[^`\n]*`")
	htmlComment    = regexp.MustCompile(`(?s)<!--.*?-->`)
	fencePattern   = regexp.MustCompile("^\\s*(```|~~~)")
	trailingPunct  = ".,;:!?)]}>"
	homeRefPrefix  = "~/"
	copilotImports = []string{claudeFileName, agentsFileName, copilotFileName}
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

// expand reads file's imports and records what they reach, loaded by tools and
// at the start of a session for the tools in start.
func (c *collector) expand(s *scope, file *File, e entry) {
	c.follow(s, file, e, s.trust(), 1, map[visit]int{})
}

// importsOf reads the file's imports and keeps them with it. It fails for a
// file that cannot be read, and once the budget is used up.
func (c *collector) importsOf(file *File) ([]Import, bool) {
	data, cut, err := c.m.readFile(file.resolved)
	if err != nil || !c.m.spend(importScanCost*len(data)) {
		return nil, false
	}
	imports := c.parseImports(file.path, wholeText(string(data), cut))
	if c.m.over() {
		return nil, false
	}
	// The record is its owner's: another scope that reads the file follows
	// its imports, and leaves what the report says of it alone.
	if c.owns(file) {
		file.imports = imports
	}
	return imports, true
}

// follow records what file imports. t is the rights of the reference that led to
// it; what it imports gets those, narrowed to the repository that holds it and to
// each that holds a link on the way to it. A list of imports that the scope's
// budget cut short is not kept, since its last entries would be reported as
// missing.
func (c *collector) follow(s *scope, file *File, e entry, t trust, depth int, visited map[visit]int) {
	if depth > maxImportDepth || !file.readable || c.stopped() {
		return
	}
	imports, ok := c.importsOf(file)
	if !ok {
		return
	}
	t = c.narrow(narrowByLinks(t, c.w.walk(file.path)), file.resolved)
	rights, ok := c.trustID(t)
	if len(t.roots) > maxTrustRoots {
		// Nothing more is served down this chain, and what it leads to is not
		// known.
		s.partial = true
		return
	}
	if !ok {
		return
	}
	for _, imported := range imports {
		if c.stopped() {
			return
		}
		if s.imports >= c.maxImports {
			s.partial = true
			return
		}
		child := c.importEntry(s, file, imported, e, depth)
		if !imported.Exists || len(child.tools) == 0 || revisited(visited, visit{imported.Path, rights}, depth) {
			continue
		}
		s.imports++
		c.follow(s, c.add(s, imported.Path, child, t), child, t, depth+1, visited)
	}
}

// visit is a file followed with some rights, which trustID numbers.
type visit struct {
	path   string
	rights int
}

// revisited reports whether the file was already followed with these rights no
// deeper than depth, and notes that it now is.
func revisited(visited map[visit]int, v visit, depth int) bool {
	if seen, ok := visited[v]; ok && seen <= depth {
		return true
	}
	visited[v] = depth
	return false
}

// importEntry is how a file reached from file loads. Copilot's own limits apply
// to the first hop; further hops keep what that one allowed.
func (c *collector) importEntry(s *scope, file *File, imported Import, e entry, depth int) entry {
	child := entry{tools: e.tools, start: e.start, loads: LoadsImport}
	if depth > 1 || c.copilotFollows(s, file, imported) {
		return child
	}
	child.tools = without(e.tools, ToolCopilot)
	child.start = without(e.start, ToolCopilot)
	return child
}

func (c *collector) copilotFollows(s *scope, file *File, imported Import) bool {
	if !slices.Contains(copilotImports, filepath.Base(file.path)) {
		return false
	}
	if filepath.IsAbs(imported.Ref) || strings.HasPrefix(imported.Ref, homeRefPrefix) {
		return false
	}
	_, ok := within(s.root, imported.Path)
	return ok
}

func without(tools []Tool, drop Tool) []Tool {
	return slices.DeleteFunc(slices.Clone(tools), func(t Tool) bool { return t == drop })
}
