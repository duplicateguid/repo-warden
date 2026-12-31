package instructions

import (
	"os"
	"path/filepath"
	"strings"
)

// maxLinks is how many symlinks are followed for one path. It is the limit of
// filepath.EvalSymlinks, so that a path which resolves has all its links seen.
const maxLinks = 255

// linksOnTheWay lists the symlinks that opening the absolute path goes through,
// those of its directories and those that other links lead to included. Each is
// given by where it really is.
func linksOnTheWay(path string) []string {
	const separator = string(filepath.Separator)
	var links []string
	dir, rest := separator, path
	for rest != "" && len(links) < maxLinks {
		var name string
		name, rest, _ = strings.Cut(rest, separator)
		// Join takes "" and "." for dir and ".." for its parent, which is right
		// since dir has no links in it.
		next := filepath.Join(dir, name)
		target, err := os.Readlink(next)
		if err != nil {
			dir = next
			continue
		}
		links = append(links, next)
		if filepath.IsAbs(target) {
			dir = separator
		}
		rest = target + separator + rest
	}
	return links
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
		for _, link := range linksOnTheWay(dir) {
			links[link] = true
		}
	}
	return links
}

// narrowByLinks adds to t the rule of every repository that holds a link on the
// way to path, since that repository chose where the link leads.
func (c *collector) narrowByLinks(t trust, path string) trust {
	for _, link := range linksOnTheWay(path) {
		if !c.configured[link] {
			t = c.narrow(t, link)
		}
	}
	return t
}
