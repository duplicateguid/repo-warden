package instructions

import (
	"fmt"
	"os"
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
	root := c.holder(resolved)
	if root == "" || slices.Contains(t.roots, root) {
		return t
	}
	t.roots = append(slices.Clip(t.roots), root)
	return t
}

// holder is the root of the innermost repository the resolved file is in: a
// tracked one, or else one with a .git above the file. It is empty for a file in
// none, and for a file of a tool's user directory, unless a repository inside
// that directory holds it.
func (c *collector) holder(resolved string) string {
	held := c.gitRoot(filepath.Dir(resolved))
	for _, root := range c.roots {
		if _, ok := within(root, resolved); ok && len(root) > len(held) {
			held = root
		}
	}
	for _, dir := range []string{c.opts.ClaudeDir, c.opts.CopilotDir} {
		dir = resolve(dir)
		if _, ok := within(dir, resolved); !ok {
			continue
		}
		if _, inside := within(dir, held); !inside || held == dir {
			return ""
		}
	}
	return held
}

// gitRoot is dir or its nearest ancestor that has a .git, or empty.
func (c *collector) gitRoot(dir string) string {
	if root, ok := c.gitRoots[dir]; ok {
		return root
	}
	root := ""
	if _, err := os.Lstat(filepath.Join(dir, gitName)); err == nil {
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
// have to allow it too. Nothing in a .git directory is read.
func (c *collector) mayServe(t trust, path, resolved string) bool {
	if resolved == "" || inGitDir(path) || inGitDir(resolved) {
		return false
	}
	if t.user && !isText(resolved) && !c.isNamedUserFile(t, path) {
		return false
	}
	return !slices.ContainsFunc(c.narrowByLinks(t, path).roots, func(root string) bool {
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
	return slices.ContainsFunc([]string{c.opts.Home, c.opts.ClaudeDir, c.opts.CopilotDir}, func(dir string) bool {
		_, ok := within(resolve(dir), resolved)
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
