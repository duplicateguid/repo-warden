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
	// visit, since a link can lead them to a very large tree.
	maxRuleEntries = 10000
)

// ruleWalk is the state of looking through one rules directory.
type ruleWalk struct {
	c      *collector
	s      *scope
	suffix string
	seen   map[string]bool
	files  []string
}

// markdownFiles lists the files with the suffix under dir, following symlinked
// directories once each. A repository's links, those the user's directories lead
// through included, are followed only inside it, the home and the tools'
// directories. It lists nothing once the scope is stopped.
func (c *collector) markdownFiles(s *scope, dir, suffix string) []string {
	w := &ruleWalk{c: c, s: s, suffix: suffix, seen: map[string]bool{}}
	w.walk(dir, 0)
	if c.stopped() {
		return nil
	}
	return w.files
}

// stopped reports that the walk ends here. A limit that ends it leaves the
// scope partial.
func (w *ruleWalk) stopped(depth int) bool {
	if w.s.entries >= w.c.maxEntries || depth > maxRuleDepth {
		w.s.partial = true
		return true
	}
	return w.c.stopped()
}

// mayEnter reports whether the walk reads the directory that at is. The scope's
// repository, and each that holds a link on the way, has to reach it. Nothing in
// a .git directory is listed, whoever leads there, as nothing in one is read: its
// names, those of branches among them, are not the repository's to show.
func (w *ruleWalk) mayEnter(at walk) bool {
	if at.barred {
		w.s.partial = true
	}
	if !at.dir || at.barred || at.inGit || inGitDir(at.resolved) || w.seen[at.resolved] {
		return false
	}
	refused := slices.ContainsFunc(narrowByLinks(w.s.trust(), at).roots, func(root string) bool {
		return !w.c.m.spend(rootCost(root)+rootCost(at.resolved)) || !w.c.reachable(root, at.resolved)
	})
	return !refused && !w.c.m.over()
}

func (w *ruleWalk) walk(dir string, depth int) {
	if w.stopped(depth) {
		return
	}
	at := w.c.w.walk(dir)
	if !w.mayEnter(at) {
		return
	}
	w.seen[at.resolved] = true
	entries, complete := w.c.m.readDir(at.resolved, w.c.maxEntries-w.s.entries)
	if !complete {
		// What was not listed may be a rule.
		w.s.partial = true
	}
	for _, e := range entries {
		if w.stopped(depth) {
			return
		}
		w.s.entries++
		w.visit(filepath.Join(dir, e.name), e, depth)
	}
}

// visit walks the directory at path, or lists the file there.
func (w *ruleWalk) visit(path string, e dirEntry, depth int) {
	isDir := e.mode.IsDir()
	if e.isLink() && depth >= maxRuleDepth && !strings.HasSuffix(e.name, w.suffix) {
		// It is not followed to see whether it is one more directory, which
		// would tell what it leads to.
		w.s.partial = true
		return
	}
	if e.isLink() {
		isDir = w.c.w.walk(path).dir
	}
	switch {
	case isDir:
		w.walk(path, depth+1)
	case strings.HasSuffix(e.name, w.suffix) && (e.isLink() || e.mode.IsRegular()):
		w.files = append(w.files, path)
	}
}
