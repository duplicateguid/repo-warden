package instructions

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// trust is what the references in a file may reach. It starts as the rights of
// the scope that was discovered, and every repository that holds a file or a
// symlink on the way adds its own rule. A file is served only if all of them allow it, so the
// rights never widen down a chain of imports.
type trust struct {
	// user reports that the chain began with the user's files, whose references
	// reach text files only.
	user bool
	// roots are the resolved roots of the repositories whose rule applies.
	roots []string
}

// trust is what the scope's own references may reach.
func (s *scope) trust() trust {
	if s.repoID == "" {
		return trust{user: true}
	}
	return trust{roots: []string{s.resolvedRoot}}
}

// key tells apart two rights, for remembering where an import was followed.
func (t trust) key() string { return fmt.Sprintf("%t%q", t.user, t.roots) }

// narrow adds to t the rule of the repository that holds the resolved file.
func (c *collector) narrow(t trust, resolved string) trust {
	t.roots = appendRoot(t.roots, c.holder(resolved))
	return t
}

// holder is the root of the innermost repository the resolved file is in: a
// tracked one, or else one with a .git above the file. It is empty for a file in
// none, and for a file of a tool's user directory, unless a repository inside
// that directory holds it. It depends only on the file's directory.
func (c *collector) holder(resolved string) string {
	dir := filepath.Dir(resolved)
	if root, ok := c.holders[dir]; ok {
		return root
	}
	root := c.repoOf(resolved)
	if c.isToolFile(resolved, root) {
		root = ""
	}
	c.holders[dir] = root
	return root
}

// isToolFile reports whether resolved is a file of a tool's user directory that
// no repository inside that directory holds; held is the repository it is in.
func (c *collector) isToolFile(resolved, held string) bool {
	return slices.ContainsFunc(c.toolDirs, func(dir string) bool {
		if _, ok := within(dir, resolved); !ok {
			return false
		}
		_, inside := within(dir, held)
		return !inside || held == dir
	})
}

// repoOf is the root of the innermost repository the resolved file is in,
// wherever that is, or empty.
func (c *collector) repoOf(resolved string) string {
	dir := filepath.Dir(resolved)
	if root, ok := c.repos[dir]; ok {
		return root
	}
	held := c.gitRoot(dir)
	for _, root := range c.roots {
		if _, ok := within(root, dir); ok && len(root) > len(held) {
			held = root
		}
	}
	c.repos[dir] = held
	return held
}

// gitRoot is dir or its nearest ancestor that has a .git, or empty. dir has no
// links in its path.
func (c *collector) gitRoot(dir string) string {
	if root, ok := c.gitRoots[dir]; ok {
		return root
	}
	root := ""
	if _, err := c.m.lstat(filepath.Join(dir, gitName)); err == nil {
		root = dir
	} else if parent := filepath.Dir(dir); parent != dir {
		root = c.gitRoot(parent)
	}
	c.gitRoots[dir] = root
	return root
}

// mayServe keeps links and imports from exposing other files. A repository
// reads any file inside itself; everything else, and every file of the user's,
// has to be a text file, which a repository reaches only under the home or the
// tools' own directories. The repositories that hold the links on the way to path
// have to allow it too, save that a tool's own directory is not one of them: a
// link there, as a rule in .claude/rules, may lead to text anywhere. A main user
// file may lead to a file that is not text, only inside the repository of each of
// those links. Nothing in a .git directory is read, or reached through one.
//
// at is where path leads. Nothing is served once the scope's budget is used up:
// what was looked up for the answer may then be wrong.
func (c *collector) mayServe(t trust, path string, at walk) bool {
	resolved := at.resolved
	if resolved == "" || at.inGit || inGitDir(path) || inGitDir(resolved) {
		return false
	}
	if t.user && !isText(resolved) && !(c.isNamedUserFile(t, path) && insideItsLinksRepos(at, resolved)) {
		return false
	}
	return c.allReach(narrowByLinks(t, at).roots, resolved) && !c.m.over()
}

// allReach reports whether the rule of every repository in roots allows the file.
func (c *collector) allReach(roots []string, resolved string) bool {
	return !slices.ContainsFunc(roots, func(root string) bool {
		_, own := within(root, resolved)
		return !own && !(isText(resolved) && c.reachable(root, resolved))
	})
}

// isNamedUserFile reports whether path is one of the tools' main user files,
// listed as itself. Its own name says that it is text, whatever the file it is
// linked to is called, as with the alternates of dotfile managers.
func (c *collector) isNamedUserFile(t trust, path string) bool {
	main := []string{
		filepath.Join(c.opts.ClaudeDir, claudeFileName),
		filepath.Join(c.opts.CopilotDir, copilotFileName),
	}
	return len(t.roots) == 0 && slices.Contains(main, path)
}

func isText(path string) bool {
	return slices.Contains(textExtensions, strings.ToLower(filepath.Ext(path)))
}

// reachable reports whether resolved is under the resolved root, the home or one
// of the tools' own directories.
func (c *collector) reachable(root, resolved string) bool {
	if _, ok := within(root, resolved); ok {
		return true
	}
	if _, ok := within(c.resolvedHome, resolved); ok {
		return true
	}
	return slices.ContainsFunc(c.toolDirs, func(dir string) bool {
		_, ok := within(dir, resolved)
		return ok
	})
}

// inGitDir reports whether path is, or is inside, a .git directory, whose config
// can hold a token. Case is ignored, as some file systems ignore it.
func inGitDir(path string) bool {
	return slices.ContainsFunc(strings.Split(filepath.ToSlash(path), "/"), func(part string) bool {
		return strings.EqualFold(part, gitName)
	})
}
