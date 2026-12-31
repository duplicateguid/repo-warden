package instructions

import (
	"os"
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

// parseImports lists the imports in text, as written in a file at from. A
// reference with no file there and no extension is taken to be a mention.
func (c *collector) parseImports(from, text string) []Import {
	var imports []Import
	seen := map[string]bool{}
	for _, line := range proseLines(text) {
		for _, match := range importPattern.FindAllStringSubmatch(line, -1) {
			if c.ctx.Err() != nil {
				return imports
			}
			ref := strings.ReplaceAll(strings.TrimRight(match[1], trailingPunct), `\ `, " ")
			if ref == "" || seen[ref] {
				continue
			}
			seen[ref] = true
			path := c.importPath(from, ref)
			info, err := os.Stat(path)
			exists := err == nil && info.Mode().IsRegular()
			if exists || filepath.Ext(ref) != "" {
				imports = append(imports, Import{Ref: ref, Path: path, Exists: exists})
			}
		}
	}
	return imports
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
	c.follow(s, file, e, s.trust(), 1, map[string]int{})
}

// follow records what file imports. t is the rights of the reference that led to
// it; what it imports gets those, narrowed to the repository that holds it and,
// since relative references start there, to the one a link to it is in.
func (c *collector) follow(s *scope, file *File, e entry, t trust, depth int, visited map[string]int) {
	if depth > maxImportDepth || !file.readable || c.ctx.Err() != nil {
		return
	}
	data, _, err := readCapped(file.resolved)
	if err != nil {
		return
	}
	file.imports = c.parseImports(file.path, string(data))
	t = c.narrow(c.narrow(t, file.resolved), filepath.Join(resolve(filepath.Dir(file.path)), filepath.Base(file.path)))
	for _, imported := range file.imports {
		if c.ctx.Err() != nil || s.imports >= c.maxImports {
			return
		}
		child := c.importEntry(s, file, imported, e, depth)
		if !imported.Exists || len(child.tools) == 0 {
			continue
		}
		key := imported.Path + "\x00" + t.key()
		if seen, ok := visited[key]; ok && seen <= depth {
			continue
		}
		visited[key] = depth
		s.imports++
		c.follow(s, c.add(s, imported.Path, child, t), child, t, depth+1, visited)
	}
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
