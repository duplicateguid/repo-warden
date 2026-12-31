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
)

// walked is what opening a path goes through.
type walked struct {
	// resolved is the path with its links followed, or empty if that fails.
	resolved string
	// links are the symlinks on the way, those of its directories and those that
	// other links lead to included, each given by where it really is. A path over
	// a limit has none, and no resolved path, so that a list is never cut short.
	links []string
}

// walkLinks follows path the way opening it does.
func walkLinks(path string) walked {
	const separator = string(filepath.Separator)
	var out walked
	if path == "" {
		return out
	}
	dir, rest := ".", path
	if filepath.IsAbs(path) {
		dir = separator
	}
	for parts := 0; rest != ""; parts++ {
		if parts >= maxPathParts || len(out.links) > maxLinks {
			return walked{}
		}
		name, after, more := strings.Cut(rest, separator)
		// Join takes "" and "." for dir and ".." for its parent, which is right
		// since dir has no links in it.
		next := filepath.Join(dir, name)
		info, err := os.Lstat(next)
		if err != nil {
			return out
		}
		if info.Mode()&os.ModeSymlink == 0 {
			if more && !info.IsDir() {
				return out
			}
			dir, rest = next, after
			continue
		}
		target, err := os.Readlink(next)
		if err != nil {
			return out
		}
		out.links = append(out.links, next)
		if filepath.IsAbs(target) {
			dir = separator
		}
		rest = target
		if more {
			rest += separator + after
		}
	}
	out.resolved = dir
	return out
}

// walkPath is walkLinks, done once for each path.
func (c *collector) walkPath(path string) walked {
	w, ok := c.walks[path]
	if !ok {
		w = walkLinks(path)
		c.walks[path] = w
	}
	return w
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

// chosenLinks are the links on the way to path that a repository may have
// placed. Those the user configured, and those of a home that is itself a
// repository, are the user's own.
func (c *collector) chosenLinks(path string) []string {
	return slices.DeleteFunc(slices.Clone(c.walkPath(path).links), func(link string) bool {
		return c.configured[link] || c.repoOf(link) == c.resolvedHome
	})
}

// narrowByLinks adds to t the rule of every repository that holds a link on the
// way to path, since that repository chose where the link leads.
func (c *collector) narrowByLinks(t trust, path string) trust {
	for _, link := range c.chosenLinks(path) {
		t = c.narrow(t, link)
	}
	return t
}

// insideItsLinksRepos reports whether resolved is inside the repository of every
// link on the way to path. Unlike holder it does not exempt the tools' own
// directories. A link that no repository holds asks for nothing.
func (c *collector) insideItsLinksRepos(path, resolved string) bool {
	return !slices.ContainsFunc(c.chosenLinks(path), func(link string) bool {
		root := c.repoOf(link)
		_, inside := within(root, resolved)
		return root != "" && !inside
	})
}
