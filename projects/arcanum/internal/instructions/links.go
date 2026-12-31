package instructions

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	// maxLinks is how many symlinks are followed for one path. It is the limit
	// of filepath.EvalSymlinks.
	maxLinks = 255
	// maxPathParts is how many components are walked for one path, those of the
	// targets of its links included, since long targets cost much to follow.
	maxPathParts = 4096
	// maxScopeParts is how many components are walked for one scope, over all
	// its paths, since a repository can lead many paths through the same links.
	maxScopeParts = 1 << 19
)

// walked is what opening a path goes through.
type walked struct {
	// resolved is the path with its links followed, or empty if that fails.
	resolved string
	// links are the symlinks on the way, those of its directories and those that
	// other links lead to included, each given by where it really is. A path over
	// a limit has none, and no resolved path, so that a list is never cut short.
	links []string
	// parts is how many components were walked.
	parts int
	// cut reports that the walk stopped at the caller's limit of components.
	cut bool
}

// walkLinks follows path the way opening it does.
func walkLinks(path string) walked { return walkWithin(path, maxPathParts) }

// walkWithin is walkLinks, giving up after limit components.
func walkWithin(path string, limit int) walked {
	var out walked
	if path == "" {
		return out
	}
	at := position{dir: ".", rest: path}
	if filepath.IsAbs(path) {
		at.dir = string(filepath.Separator)
	}
	for at.rest != "" {
		if out.parts >= limit || len(out.links) > maxLinks {
			return walked{parts: out.parts, cut: limit < maxPathParts && out.parts >= limit}
		}
		out.parts++
		next, link, ok := at.step()
		if !ok {
			return out
		}
		if link != "" {
			out.links = append(out.links, link)
		}
		at = next
	}
	out.resolved = at.dir
	return out
}

// position is how far a walk has come: dir has no links in it, and rest is what
// is still to be walked from there.
type position struct{ dir, rest string }

// step walks the next component of p. link is the symlink it went through, if it
// is one. It fails if the path cannot be walked any further.
func (p position) step() (next position, link string, ok bool) {
	const separator = string(filepath.Separator)
	name, after, more := strings.Cut(p.rest, separator)
	// Join takes "" and "." for dir and ".." for its parent, which is right
	// since dir has no links in it.
	path := filepath.Join(p.dir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return p, "", false
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return position{path, after}, "", !more || info.IsDir()
	}
	target, err := os.Readlink(path)
	if err != nil {
		return p, "", false
	}
	next = position{p.dir, target}
	if filepath.IsAbs(target) {
		next.dir = separator
	}
	if more {
		next.rest += separator + after
	}
	return next, path, true
}

// pathLinks is what is kept of a walked path to judge it by. It holds no list of
// the links, which would take much memory over many paths.
type pathLinks struct {
	// resolved is the path with its links followed, or empty if the path is
	// refused.
	resolved string
	// inGit reports that a link on the way is in a .git directory.
	inGit bool
	// repos are the repositories of the links that a repository may have placed,
	// and holders those of them whose rule such a link adds, each listed once, in
	// the order of the links. Those the user configured, and those of a home that
	// is itself a repository, are the user's own.
	repos   []string
	holders []string
}

// walkPath walks path, once for each path that is not refused for the scope's
// sake. The components walked count against the scope's budget, over which paths
// are refused.
func (c *collector) walkPath(s *scope, path string) pathLinks {
	if p, ok := c.walks[path]; ok {
		return p
	}
	w := walkWithin(path, min(maxPathParts, c.maxParts-s.parts))
	s.parts += w.parts
	p := c.summarise(w)
	// Another scope has its own budget, so it may walk what this one could not.
	if !w.cut {
		c.walks[path] = p
	}
	return p
}

func (c *collector) summarise(w walked) pathLinks {
	p := pathLinks{resolved: w.resolved}
	for _, link := range w.links {
		p.inGit = p.inGit || inGitDir(link)
		repo := c.repoOf(link)
		if c.configured[link] || repo == c.resolvedHome {
			continue
		}
		p.repos = appendRoot(p.repos, repo)
		p.holders = appendRoot(p.holders, c.holder(link))
	}
	return p
}

// appendRoot adds root to roots, unless it is empty or there already.
func appendRoot(roots []string, root string) []string {
	if root == "" || slices.Contains(roots, root) {
		return roots
	}
	return append(slices.Clip(roots), root)
}

// configuredLinks are the links on the way to the directories in opts. The user
// chose those directories, so a repository that holds such a link adds no rule.
func configuredLinks(opts Options) map[string]bool {
	dirs := []string{opts.Home, opts.ClaudeDir, opts.CopilotDir}
	for _, repo := range opts.Repos {
		dirs = append(dirs, repo.Path)
	}
	links := map[string]bool{}
	for _, dir := range dirs {
		for _, link := range walkLinks(dir).links {
			links[link] = true
		}
	}
	return links
}

// narrowByLinks adds to t the rule of every repository that holds a link on the
// way to the path, since that repository chose where the link leads.
func narrowByLinks(t trust, p pathLinks) trust {
	for _, root := range p.holders {
		t.roots = appendRoot(t.roots, root)
	}
	return t
}

// insideItsLinksRepos reports whether resolved is inside the repository of every
// link on the way to the path. Unlike holder it does not exempt the tools' own
// directories. A link that no repository holds asks for nothing.
func insideItsLinksRepos(p pathLinks, resolved string) bool {
	return !slices.ContainsFunc(p.repos, func(root string) bool {
		_, inside := within(root, resolved)
		return !inside
	})
}
