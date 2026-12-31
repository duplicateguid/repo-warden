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

func (w *ruleWalk) stopped() bool {
	return w.c.stopped() || w.s.entries >= w.c.maxEntries
}

// mayEnter reports whether the walk reads the directory that at is. The scope's
// repository, and each that holds a link on the way, has to reach it.
func (w *ruleWalk) mayEnter(at walk) bool {
	if !at.dir || w.seen[at.resolved] {
		return false
	}
	refused := slices.ContainsFunc(narrowByLinks(w.s.trust(), at).roots, func(root string) bool {
		return !w.c.reachable(root, at.resolved)
	})
	return !refused && !w.c.m.over()
}

func (w *ruleWalk) walk(dir string, depth int) {
	if w.stopped() || depth > maxRuleDepth {
		return
	}
	at := w.c.w.walk(dir)
	if !w.mayEnter(at) {
		return
	}
	w.seen[at.resolved] = true
	entries, _ := w.c.m.readDir(at.resolved, w.c.maxEntries-w.s.entries)
	for _, e := range entries {
		if w.stopped() {
			return
		}
		w.s.entries++
		w.visit(filepath.Join(dir, e.name), e, depth)
	}
}

// visit walks the directory at path, or lists the file there.
func (w *ruleWalk) visit(path string, e dirEntry, depth int) {
	isDir := e.mode.IsDir()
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
