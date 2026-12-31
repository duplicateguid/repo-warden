package instructions

import (
	"os"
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
// directories. It lists nothing once the collector's context
// is done.
func (c *collector) markdownFiles(s *scope, dir, suffix string) []string {
	w := &ruleWalk{c: c, s: s, suffix: suffix, seen: map[string]bool{}}
	w.walk(dir, 0)
	if c.ctx.Err() != nil {
		return nil
	}
	return w.files
}

func (w *ruleWalk) stopped() bool {
	return w.c.ctx.Err() != nil || w.s.entries >= w.c.maxEntries
}

// mayEnter reports whether the walk reads dir, which resolves so. The scope's
// repository, and each that holds a link on the way, has to reach it.
func (w *ruleWalk) mayEnter(dir, resolved string) bool {
	if resolved == "" || w.seen[resolved] {
		return false
	}
	return !slices.ContainsFunc(narrowByLinks(w.s.trust(), w.c.walkPath(w.s, dir)).roots, func(root string) bool {
		return !w.c.reachable(root, resolved)
	})
}

func (w *ruleWalk) walk(dir string, depth int) {
	resolved := w.c.walkPath(w.s, dir).resolved
	if w.stopped() || depth > maxRuleDepth || !w.mayEnter(dir, resolved) {
		return
	}
	w.seen[resolved] = true
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if w.stopped() {
			return
		}
		w.s.entries++
		path := filepath.Join(dir, e.Name())
		switch {
		case isDir(path):
			w.walk(path, depth+1)
		case strings.HasSuffix(e.Name(), w.suffix) && present(path):
			w.files = append(w.files, path)
		}
	}
}
