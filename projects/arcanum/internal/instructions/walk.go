package instructions

import (
	"path/filepath"
	"slices"
	"strings"
)

const (
	// maxRuleDepth bounds the walk of a rules directory.
	maxRuleDepth = 8
	// maxRuleEntries bounds what the walks of one scope's rules directories
	// visit, since a link can lead them to a very large tree. The directories
	// outside the scope have as many again.
	maxRuleEntries = 10000
)

// ruleWalk is the state of looking through one rules directory.
type ruleWalk struct {
	c      *collector
	s      *scope
	suffix string
	seen   map[string]bool
	files  []string
	// out are the directories outside the scope that links lead to. They are
	// looked through last, with outside set, so that what the scope holds itself
	// is found and marked the same whatever is in them.
	out     []outDir
	outside bool
}

// outDir is a directory left for the end of a walk, and how deep in it that is.
type outDir struct {
	path  string
	depth int
}

// markdownFiles lists the files with the suffix under dir, following symlinked
// directories once each. A repository's links, those the user's directories lead
// through included, are followed only inside it, the home and the tools'
// directories. It lists nothing once the scope is stopped.
func (c *collector) markdownFiles(s *scope, dir, suffix string) []string {
	w := &ruleWalk{c: c, s: s, suffix: suffix, seen: map[string]bool{}}
	w.walk(dir, 0)
	if len(w.out) > 0 && !c.stopped() {
		c.apart(s, w.walkOutside)
	}
	if c.stopped() {
		return nil
	}
	return w.files
}

// walkOutside looks through the directories that were left for the end. All that
// is below them counts as outside, even what a link there leads back to.
func (w *ruleWalk) walkOutside() {
	w.outside = true
	for _, dir := range w.out {
		w.walk(dir.path, dir.depth)
	}
}

// cut marks the scope partial for what a limit leaves out. Outside the scope it
// does not: that would tell how many entries a directory has, or whether there is
// a directory in it, and a repository chooses which directory.
func (w *ruleWalk) cut() {
	if !w.outside {
		w.s.partial = true
	}
}

// visited is the count of entries that the walk adds to.
func (w *ruleWalk) visited() *int {
	if w.outside {
		return &w.s.outside.entries
	}
	return &w.s.entries
}

// stopped reports that the walk ends here. A limit that ends it cuts it.
func (w *ruleWalk) stopped(depth int) bool {
	if *w.visited() >= w.c.maxEntries || depth > maxRuleDepth {
		w.cut()
		return true
	}
	return w.c.stopped()
}

// mayEnter reports whether the walk reads the directory that at is, and whether
// that is outside the scope's repository, or one that holds a link on the way.
// Each of these has to reach it. Nothing in a .git directory is listed, whoever
// leads there, as nothing in one is read: its names, those of branches among them,
// are not the repository's to show.
func (w *ruleWalk) mayEnter(at walk) (enter, out bool) {
	if at.barred {
		w.cut()
	}
	if !at.dir || at.barred || at.inGit || inGitDir(at.resolved) || w.seen[at.resolved] {
		return false, false
	}
	roots := narrowByLinks(w.s.trust(), at).roots
	refused := slices.ContainsFunc(roots, func(root string) bool {
		return !w.c.m.spend(rootCost(root)+rootCost(at.resolved)) || !w.c.reachable(root, at.resolved)
	})
	return !refused && !w.c.m.over(), leadsOut(roots, at.resolved)
}

func (w *ruleWalk) walk(dir string, depth int) {
	if w.stopped(depth) {
		return
	}
	at := w.c.w.walk(dir)
	enter, out := w.mayEnter(at)
	switch {
	case !enter:
	case out && !w.outside:
		w.out = append(w.out, outDir{dir, depth})
	default:
		w.list(dir, at.resolved, depth)
	}
}

// list visits what is in the directory at dir, which leads to resolved.
func (w *ruleWalk) list(dir, resolved string, depth int) {
	w.seen[resolved] = true
	visited := w.visited()
	entries, complete := w.c.m.readDir(resolved, w.c.maxEntries-*visited)
	if !complete {
		// What was not listed may be a rule.
		w.cut()
	}
	for _, e := range entries {
		if w.stopped(depth) {
			return
		}
		*visited++
		if w.outside && len(resolved)+len(e.name) >= maxPathBytes {
			// Looking at it would end the budget, here or once it is listed.
			continue
		}
		w.visit(filepath.Join(dir, e.name), e, depth)
	}
}

// visit walks the directory at path, or lists the file there.
func (w *ruleWalk) visit(path string, e dirEntry, depth int) {
	isDir := e.mode.IsDir()
	if e.isLink() && depth >= maxRuleDepth && !strings.HasSuffix(e.name, w.suffix) {
		// It is not followed to see whether it is one more directory, which
		// would tell what it leads to.
		w.cut()
		return
	}
	if e.isLink() {
		isDir = w.c.w.walk(path).dir
		if w.outside && w.c.stopped() {
			// Nor is a link listed whose end was not found: it would be looked for
			// again, at the cost of the scope's own files.
			return
		}
	}
	switch {
	case isDir:
		w.walk(path, depth+1)
	case strings.HasSuffix(e.name, w.suffix) && (e.isLink() || e.mode.IsRegular()):
		w.files = append(w.files, path)
	}
}
