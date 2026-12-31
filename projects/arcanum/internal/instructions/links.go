package instructions

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// maxLinks is how many symlinks are followed for one path. It is the limit of
// Linux, so a path over it is one the tools cannot open either.
const maxLinks = 40

const separator = string(filepath.Separator)

// walk is where a path leads, and what it goes through on the way.
type walk struct {
	// resolved is the path with its links followed, or empty if it leads
	// nowhere, in which case nothing else is set.
	resolved string
	// dir and regular say what is there.
	dir, regular bool
	// links counts the symlinks followed.
	links int
	// inGit reports that one of those links is in a .git directory.
	inGit bool
	// repos are the repositories of the links that a repository may have placed,
	// and holders those of them whose rule such a link adds, each listed once, in
	// the order of the links. No list of the links is kept, which would take much
	// memory over many paths.
	repos   []string
	holders []string
	// barred reports that the path goes through the links of more repositories
	// than a trust may bring together. Nothing is served by way of it.
	barred bool
}

// walker follows paths the way opening them does, one part at a time, and
// remembers where each name in a directory leads. A path that shares its
// directories or its links with one walked before so costs only what is new in
// it, however long the targets of the links are.
type walker struct {
	m *meter
	// known is where a name in a directory leads, by the path of the name. The
	// directory has no links in it, so this does not depend on how it was
	// reached. A link that is being followed leads nowhere, which ends a loop.
	known map[string]walk
	// note adds to a walk what going through the link at a path means. It may be
	// nil.
	note func(link string, through *walk)
	// followed counts the links of the path being walked, and cut reports that
	// it had too many. What a cut walk found is not remembered, since another
	// path may reach the same links with fewer before them.
	followed int
	cut      bool
	// root, unless empty, is a directory with no links in its path that the walk
	// does not leave: a path that goes out of it leads nowhere, even one that
	// comes back, and nothing outside it is looked at.
	root string
}

func newWalker(m *meter) *walker { return &walker{m: m, known: map[string]walk{}} }

// resolve follows the symlinks of a directory the user configured, giving an
// empty string where that fails. It has no budget.
func resolve(path string) string { return newWalker(nil).walk(path).resolved }

// walk follows path, which need not be clean.
func (w *walker) walk(path string) walk {
	if path == "" {
		return walk{}
	}
	w.followed, w.cut = 0, false
	return w.along(startOf(path), path)
}

// entry follows name, an entry of dir, which has no links in its path.
func (w *walker) entry(dir, name string) walk {
	w.followed, w.cut = 0, false
	return w.child(dir, name)
}

// strays reports whether path, which is clean, is outside the walker's root.
func (w *walker) strays(path string) bool {
	if w.root == "" || w.root == separator {
		return false
	}
	rest, under := strings.CutPrefix(path, w.root)
	return !under || rest != "" && rest[0] != filepath.Separator
}

// startOf is where a walk of path starts: the root, or the working directory.
func startOf(path string) walk {
	if filepath.IsAbs(path) {
		return walk{resolved: separator, dir: true}
	}
	return walk{resolved: ".", dir: true}
}

// along follows rest from at, a directory with no links in its path. Only the
// last part may be something else than a directory, with nothing after it.
func (w *walker) along(at walk, rest string) walk {
	for name := range strings.SplitSeq(rest, separator) {
		if !at.dir || w.strays(at.resolved) || !w.m.spend(partCost+len(w.root)/lookupShare) {
			return walk{}
		}
		switch name {
		case "", ".":
		case "..":
			// Right as at has no links in it. The path is gone through to
			// find its last part.
			if !w.m.spend(len(at.resolved) / lookupShare) {
				return walk{}
			}
			at.resolved = parentOf(at.resolved)
		default:
			next := w.child(at.resolved, name)
			if !w.m.spend(joinCost(at, next)) {
				return walk{}
			}
			at = through(at, next)
		}
	}
	if w.strays(at.resolved) {
		return walk{}
	}
	return at
}

// parentOf is the directory above a clean path.
func parentOf(path string) string {
	last := strings.LastIndexByte(path, filepath.Separator)
	switch {
	case !filepath.IsAbs(path):
		// Right for "." and for a path that starts with "..".
		return filepath.Join(path, "..")
	case last == 0:
		return separator
	default:
		return path[:last]
	}
}

// joinPart is name in the clean directory dir. It does no more than put the
// two together, where filepath.Join goes through the whole path again.
func joinPart(dir, name string) string {
	switch dir {
	case separator:
		return separator + name
	case ".":
		return name
	default:
		return dir + separator + name
	}
}

// through is where next leads, reached by way of what before went through.
func through(before, next walk) walk {
	if next.resolved == "" {
		return walk{}
	}
	next.links += before.links
	next.inGit = next.inGit || before.inGit
	next.repos = appendRoots(before.repos, next.repos)
	next.holders = appendRoots(before.holders, next.holders)
	next.barred = next.barred || before.barred || len(next.repos) > maxTrustRoots
	if next.barred {
		// The lists say nothing once the path is barred, and are not kept.
		next.repos, next.holders = nil, nil
	}
	return next
}

// joinCost is what adding the repositories of next's links to those of before
// costs: each of the first is compared with each of the second. It is nothing
// for a part of a path that is no link, which most are.
func joinCost(before, next walk) int {
	added := 0
	for _, list := range [][]string{next.repos, next.holders} {
		for _, root := range list {
			added += rootCost(root)
		}
	}
	return added * (1 + len(before.repos) + len(before.holders))
}

// child is where name leads in dir, which has no links in its path.
func (w *walker) child(dir, name string) walk {
	if w.m != nil && len(dir)+len(name) >= maxPathBytes {
		w.m.out = true
		return walk{}
	}
	path := joinPart(dir, name)
	if !w.m.spend(partCost + len(path)/lookupShare) {
		return walk{}
	}
	if out, ok := w.known[path]; ok {
		if w.followed += out.links; w.followed > maxLinks {
			w.cut = true
			return walk{}
		}
		return out
	}
	w.known[path] = walk{}
	out := w.step(dir, path)
	if w.cut || !w.m.spend(keepCost+len(path)) {
		delete(w.known, path)
		return walk{}
	}
	w.known[path] = out
	return out
}

// step looks at path, in dir, and follows it if it is a symlink.
func (w *walker) step(dir, path string) walk {
	info, err := w.m.lstat(path)
	if err != nil {
		return walk{}
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return walk{resolved: path, dir: info.IsDir(), regular: info.Mode().IsRegular()}
	}
	if w.followed++; w.followed > maxLinks {
		w.cut = true
		return walk{}
	}
	target, err := w.m.readlink(path)
	if err != nil || target == "" {
		return walk{}
	}
	from := walk{resolved: dir, dir: true}
	if filepath.IsAbs(target) {
		from = startOf(target)
	}
	if w.note != nil {
		w.note(path, &from)
	}
	out := w.along(from, target)
	if out.resolved != "" {
		out.links++
	}
	return out
}

// present reports whether there is a file, or a link even to nothing, at path,
// which is clean.
func (w *walker) present(path string) bool {
	if at := w.walk(path); at.resolved != "" {
		return !at.dir
	}
	dir := w.walk(filepath.Dir(path))
	if !dir.dir {
		return false
	}
	info, err := w.m.lstat(filepath.Join(dir.resolved, filepath.Base(path)))
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

// presentIn is present for a path of the repository at root, which has its
// links followed. A link that leads out of the repository counts as there
// whatever it leads to, a directory included, so that what is said of the
// repository does not tell what is outside it.
func (w *walker) presentIn(root, path string) bool {
	at := w.walk(path)
	if _, inside := within(root, at.resolved); inside {
		return !at.dir
	}
	dir := w.walk(filepath.Dir(path))
	if !dir.dir {
		return false
	}
	info, err := w.m.lstat(joinPart(dir.resolved, filepath.Base(path)))
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

// appendRoot adds root to roots, unless it is empty or there already.
func appendRoot(roots []string, root string) []string {
	if root == "" || slices.Contains(roots, root) {
		return roots
	}
	return append(slices.Clip(roots), root)
}

func appendRoots(roots, more []string) []string {
	for _, root := range more {
		roots = appendRoot(roots, root)
	}
	return roots
}

// configuredLinks are the links on the way to the directories in opts. The user
// chose those directories, so a repository that holds such a link adds no rule.
func configuredLinks(opts Options) map[string]bool {
	links := map[string]bool{}
	w := newWalker(nil)
	w.note = func(link string, _ *walk) { links[link] = true }
	for _, repo := range opts.Repos {
		w.walk(repo.Path)
	}
	for _, dir := range []string{opts.Home, opts.ClaudeDir, opts.CopilotDir} {
		w.walk(dir)
	}
	return links
}

// noteLink adds to a walk what going through link means for what may be served.
func (c *collector) noteLink(link string, through *walk) {
	through.inGit = through.inGit || inGitDir(link)
	repo := c.repoOf(link)
	if c.configured[link] || repo == c.resolvedHome {
		return
	}
	if through.barred {
		return
	}
	through.repos = appendRoot(through.repos, repo)
	through.holders = appendRoot(through.holders, c.holder(link))
}

// narrowByLinks adds to t the rule of every repository that holds a link on the
// way to the path, since that repository chose where the link leads.
func narrowByLinks(t trust, at walk) trust {
	t.roots = appendRoots(t.roots, at.holders)
	return t
}

// insideItsLinksRepos reports whether resolved is inside the repository of every
// link on the way to the path. Unlike holder it does not exempt the tools' own
// directories. A link that no repository holds asks for nothing.
func insideItsLinksRepos(at walk, resolved string) bool {
	return !slices.ContainsFunc(at.repos, func(root string) bool {
		_, inside := within(root, resolved)
		return !inside
	})
}
