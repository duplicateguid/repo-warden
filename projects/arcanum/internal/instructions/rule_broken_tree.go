package instructions

import (
	"context"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// maxTreeEntries bounds the listing of one repository's files.
const maxTreeEntries = 100000

// unlistedDirs are not looked in for the files a glob matches.
var unlistedDirs = map[string]bool{gitName: true, "node_modules": true, "worktrees": true}

// treeDir is one directory of a repository and the files in it.
type treeDir struct {
	// rel is its path from the root, with forward slashes and one at the end,
	// or empty for the root.
	rel   string
	files []string
}

// repoTree lists a repository's files, once and only when asked.
type repoTree struct {
	root string
	// scope pays for the listing, and for matching against it.
	scope *evalScope
	// resolvedRoot is root with symlinks followed.
	resolvedRoot string
	listed       bool
	// dirs are the directories, in the order of their paths.
	dirs []treeDir
	// partial reports that not every file is listed, so that no glob can be
	// said to match nothing.
	partial bool
	entries int
}

func (t *repoTree) list(ctx context.Context) {
	if t.listed {
		return
	}
	t.listed = true
	t.resolvedRoot = t.scope.w.walk(t.root).resolved
	t.walk(ctx, t.resolvedRoot, "", nil)
	slices.SortFunc(t.dirs, func(a, b treeDir) int { return strings.Compare(a.rel, b.rel) })
}

// stopped reports that the listing ends here, and so is partial.
func (t *repoTree) stopped(ctx context.Context) bool {
	return t.entries >= maxTreeEntries || ctx.Err() != nil || t.scope.m.over()
}

// walk lists the files under dir, a path with its links followed, following
// symlinked directories that stay in the repository. above holds the
// directories being walked, which ends a loop of links.
func (t *repoTree) walk(ctx context.Context, dir, rel string, above []string) {
	if slices.Contains(above, dir) {
		return
	}
	if _, inside := within(t.resolvedRoot, dir); !inside {
		t.partial = true
		return
	}
	entries, complete := t.scope.m.readDir(dir, maxTreeEntries-t.entries)
	t.partial = t.partial || !complete
	above = append(above, dir)
	listing := treeDir{rel: rel}
	for _, e := range entries {
		if t.stopped(ctx) {
			t.partial = true
			break
		}
		t.entries++
		at := walk{resolved: filepath.Join(dir, e.name), dir: e.mode.IsDir()}
		if e.isLink() {
			at = t.scope.w.walk(at.resolved)
		}
		switch {
		case !at.dir:
			listing.files = append(listing.files, e.name)
		case !unlistedDirs[e.name]:
			t.walk(ctx, at.resolved, rel+e.name+"/", above)
		}
	}
	// What stays in memory is paid for.
	if !t.scope.m.spend(keepCost + len(rel)) {
		t.partial = true
		return
	}
	t.dirs = append(t.dirs, listing)
}

// match reports whether a file matches the glob, which is relative to baseDir.
// told is false if the scope's budget or ctx ended the search.
func (t *repoTree) match(ctx context.Context, g glob, baseDir string) (found, told bool) {
	base := ""
	if baseDir != "" {
		base = baseDir + "/"
	}
	// Every match is in a directory whose path starts with that of the prefix.
	within := path.Dir(base+g.prefix+"x") + "/"
	if within == "./" {
		within = ""
	}
	first := sort.Search(len(t.dirs), func(i int) bool { return t.dirs[i].rel >= within })
	for _, dir := range t.dirs[first:] {
		if !strings.HasPrefix(dir.rel, within) {
			break
		}
		for _, name := range dir.files {
			if ctx.Err() != nil {
				return false, false
			}
			matched, paid := t.matches(g, base, dir.rel+name)
			if matched || !paid {
				return matched, paid
			}
		}
	}
	return false, true
}

// matches reports whether the file matches the glob under base. A file with
// another ending costs a unit; any other costs its bytes times the glob's work.
func (t *repoTree) matches(g glob, base, file string) (matched, paid bool) {
	if !strings.HasSuffix(file, g.suffix) {
		return false, t.scope.m.spend(1)
	}
	rest, under := strings.CutPrefix(file, base)
	if !under {
		return false, true
	}
	if !t.scope.m.spend(partCost + len(rest)*g.work/2) {
		return false, false
	}
	return g.matcher.MatchString(rest), true
}
