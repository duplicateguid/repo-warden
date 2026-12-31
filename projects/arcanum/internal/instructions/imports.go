package instructions

import (
	"path/filepath"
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

var copilotImports = []string{claudeFileName, agentsFileName, copilotFileName}

// placement is a file that a scope holds, whose imports are to be followed for a
// file that e loads.
type placement struct {
	view *view
	e    entry
}

// reference is a file that an import leads to: how it loads by way of it, the
// rights it is reached with, how many hops from the first file it is, and where
// the imports of that one have been followed.
type reference struct {
	path    string
	e       entry
	t       trust
	depth   int
	visited map[visit]int
}

// followImports lists what the scope's files import. It comes after all of the
// scope's placements, and imports of other owners' files come after those of its
// own, so that a file from elsewhere takes nothing from what the scope holds.
func (c *collector) followImports(s *scope) {
	for _, p := range s.placed {
		c.follow(s, p.view, reference{path: p.view.file.path, e: p.e, t: s.trust(), visited: map[visit]int{}})
	}
	// Following one may add further ones.
	for i := 0; i < len(s.later) && !c.stopped(); i++ {
		c.reach(s, s.later[i])
	}
	s.placed, s.later = nil, nil
}

// reach lists the file an import leads to, and what it imports in turn. The
// imports are read with the rights of this reference, whoever else may read them.
func (c *collector) reach(s *scope, ref reference) {
	if v, readable := c.add(s, ref.path, ref.e, ref.t); readable {
		c.follow(s, v, ref)
	}
}

// importsOf reads the imports of the file and keeps them in the scope's view of
// it. It fails for a file that cannot be read, and once the budget is used up: a
// list that was cut short is not kept, since its last entries would be reported
// as missing. A file over the limit of what is read may import more, and leaves
// the scope partial.
func (c *collector) importsOf(s *scope, v *view) ([]Import, bool) {
	data, cut, err := c.m.readFile(v.file.resolved)
	if err != nil || !c.m.spend(importScanCost*len(data)) {
		return nil, false
	}
	s.partial = s.partial || cut
	imports := c.parseImports(v.file.path, wholeText(string(data), cut))
	if c.m.over() {
		return nil, false
	}
	v.imports = imports
	return imports, true
}

// follow lists what the file that ref leads to imports. What it imports gets the
// rights of ref, narrowed to the repository that holds the file and to each that
// holds a link on the way to it.
func (c *collector) follow(s *scope, v *view, ref reference) {
	if ref.depth >= maxImportDepth || c.stopped() {
		return
	}
	imports, ok := c.importsOf(s, v)
	if !ok {
		return
	}
	t := c.narrow(narrowByLinks(ref.t, c.w.walk(v.file.path)), v.file.resolved)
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
		child := reference{
			path: imported.Path, e: c.importEntry(s, v.file, imported, ref.e, ref.depth+1),
			t: t, depth: ref.depth + 1, visited: ref.visited,
		}
		if !imported.Exists || len(child.e.tools) == 0 || revisited(ref.visited, visit{imported.Path, rights}, child.depth) {
			continue
		}
		c.take(s, child)
	}
}

// take follows an import, or leaves it for later if it leads to a file of another
// owner. One past a limit of the scope is left out.
func (c *collector) take(s *scope, ref reference) {
	foreign := c.ownerOf(ref.path).repoID != s.repoID
	if s.imports >= c.maxImports || foreign && s.foreignImports >= c.maxImports/foreignShare {
		s.partial = true
		return
	}
	s.imports++
	if !foreign {
		c.reach(s, ref)
		return
	}
	s.foreignImports++
	s.later = append(s.later, ref)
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
