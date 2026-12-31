package instructions

import (
	"context"
	"path"
	"slices"
	"sort"
	"strings"
)

const (
	// maxTreeEntries bounds the listing of one repository's files, and
	// maxTreeDepth how far below the root it goes, links included.
	maxTreeEntries = 100000
	maxTreeDepth   = 128
)

// unlistedDirs are not looked in for the files a glob matches, wherever they
// are. See unlisted.
var unlistedDirs = map[string]bool{gitName: true, "node_modules": true}

// unlisted reports whether the directory called name, in the one at parent, is
// not looked in. Besides unlistedDirs, that is where Claude Code keeps the
// linked worktrees of a repository; a "worktrees" directory anywhere else is
// the repository's own.
func unlisted(parent, name string) bool {
	return unlistedDirs[name] || name == "worktrees" && path.Base(parent) == claudeDirName
}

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
	// resolvedRoot is root with symlinks followed, once walked says it is.
	resolvedRoot string
	walked       bool
	listed       bool
	// links follows the links met in the listing, and does not leave the root.
	links *walker
	// dirs are the directories, in the order of their paths.
	dirs []treeDir
	// skipped are the paths, ending like treeDir.rel, of the directories that
	// were met and not looked in, except those of Git.
	skipped []string
	// partial reports that not every file is listed, so that no glob can be
	// said to match nothing.
	partial bool
	entries int
}

// resolved is the root with symlinks followed, looked up once.
func (t *repoTree) resolved() string {
	if !t.walked {
		t.walked = true
		t.resolvedRoot = t.scope.w.walk(t.root).resolved
	}
	return t.resolvedRoot
}

func (t *repoTree) list(ctx context.Context) {
	if t.listed {
		return
	}
	t.listed = true
	t.links = newWalker(t.scope.m)
	t.links.root = t.resolved()
	t.walk(ctx, t.resolved(), "", nil)
	slices.SortFunc(t.dirs, func(a, b treeDir) int { return strings.Compare(a.rel, b.rel) })
}

// listsDir reports whether the directory at rel, as treeDir.rel, is listed.
func (t *repoTree) listsDir(rel string) bool {
	_, listed := slices.BinarySearchFunc(t.dirs, rel, func(d treeDir, rel string) int { return strings.Compare(d.rel, rel) })
	return listed
}

// cutShort marks the listing as partial for a limit that it reached, which also
// leaves the repository not checked in full. A link that leads out of the
// repository only sets partial: see enter.
func (t *repoTree) cutShort() {
	t.partial = true
	t.scope.use.treeCut = true
}

// stopped reports that the listing ends here, and so is partial.
func (t *repoTree) stopped(ctx context.Context) bool {
	return t.entries >= maxTreeEntries || ctx.Err() != nil || t.scope.m.over()
}

// walk lists the files under dir, a path with its links followed, following
// symlinked directories that stay in the repository. rel is the way there from
// the root, at most maxPathBytes long. above holds the directories being
// walked, which ends a loop of links.
func (t *repoTree) walk(ctx context.Context, dir, rel string, above []string) {
	if slices.Contains(above, dir) {
		return
	}
	if _, inside := within(t.resolvedRoot, dir); !inside {
		t.partial = true
		return
	}
	// The directory is paid for before it is read, and before anything of it
	// stays in memory.
	if len(above) >= maxTreeDepth || !t.scope.m.keep(len(rel)+len(above)) {
		t.cutShort()
		return
	}
	left := maxTreeEntries - t.entries
	entries, complete := t.scope.m.readDir(dir, left)
	t.partial = t.partial || !complete
	if !complete && len(entries) >= left {
		t.cutShort()
	}
	above = append(above, dir)
	listing := treeDir{rel: rel}
	for _, e := range entries {
		if t.stopped(ctx) {
			t.cutShort()
			break
		}
		t.entries++
		if !e.mode.IsDir() && !e.isLink() {
			listing.files = append(listing.files, e.name)
			continue
		}
		t.enter(ctx, &listing, dir, e, above)
	}
	t.dirs = append(t.dirs, listing)
}

// enter lists what the directory or the link e, an entry of dir, leads to. dir is
// the directory being listed, with its links followed.
func (t *repoTree) enter(ctx context.Context, listing *treeDir, dir string, e dirEntry, above []string) {
	at := walk{resolved: joinPart(dir, e.name), dir: true}
	if e.isLink() {
		// A link that leads out of the repository, or nowhere, makes the
		// listing partial whatever is at its end: what the report says must
		// not tell whether a path outside the repository exists. One that goes
		// out and comes back would tell it too, by whether it arrives, and is
		// not followed either; an absolute target starts outside.
		at = t.links.entry(dir, e.name)
		if at.resolved == "" {
			t.partial = true
			return
		}
	}
	switch {
	case !at.dir:
		listing.files = append(listing.files, e.name)
	case unlisted(listing.rel, e.name):
		t.skip(listing.rel, e.name)
	case len(listing.rel)+len(e.name) >= maxPathBytes:
		t.cutShort()
	default:
		t.walk(ctx, at.resolved, listing.rel+e.name+"/", above)
	}
}

// skip notes a directory that is not looked in, since a glob may be for files
// in it. Git's own holds none that an agent works on, and every repository has
// one, so it is left out.
func (t *repoTree) skip(parent, name string) {
	if name == gitName {
		return
	}
	rel := parent + name + "/"
	if !t.scope.m.keep(len(rel)) {
		t.cutShort()
		return
	}
	t.skipped = append(t.skipped, rel)
}

// dirPrefix is what the paths under baseDir start with.
func dirPrefix(baseDir string) string {
	if baseDir == "" {
		return ""
	}
	return baseDir + "/"
}

// match reports whether a file matches the glob, which is relative to baseDir.
// told is false if the scope's budget or ctx ended the search.
func (t *repoTree) match(ctx context.Context, g glob, baseDir string) (found, told bool) {
	base := dirPrefix(baseDir)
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
		if found, told = t.matchIn(ctx, g, base, dir); found || !told {
			return found, told
		}
	}
	return false, true
}

// matchIn looks for a match among the files of one directory.
func (t *repoTree) matchIn(ctx context.Context, g glob, base string, dir treeDir) (found, told bool) {
	if !t.scope.m.spend(1) {
		return false, false
	}
	for _, name := range dir.files {
		if ctx.Err() != nil {
			return false, false
		}
		if found, told = t.matches(g, base, dir.rel, name); found || !told {
			return found, told
		}
	}
	return false, true
}

// matches reports whether the file called name in the directory at rel matches
// the glob under base. A file with another ending costs a unit or so, and its
// path is not put together; any other costs its bytes times the glob's work.
func (t *repoTree) matches(g glob, base, rel, name string) (matched, paid bool) {
	if !t.scope.m.spend(1 + len(g.ends)/4) {
		return false, false
	}
	if !slices.ContainsFunc(g.ends, func(end string) bool { return endsWith(rel, name, end) }) {
		return false, true
	}
	if !t.scope.m.spend(partCost + (len(rel)+len(name))/lookupShare) {
		return false, false
	}
	rest, under := strings.CutPrefix(rel+name, base)
	if !under {
		return false, true
	}
	return g.program.match(t.scope.m, rest)
}

// endsWith reports whether dir followed by name ends with suffix, without
// putting them together.
func endsWith(dir, name, suffix string) bool {
	if len(suffix) <= len(name) {
		return strings.HasSuffix(name, suffix)
	}
	cut := len(suffix) - len(name)
	return suffix[cut:] == name && strings.HasSuffix(dir, suffix[:cut])
}
