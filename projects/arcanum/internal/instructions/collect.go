package instructions

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// textExtensions are the files a repository may link or import from outside
// itself and still have their content served.
var textExtensions = []string{markdownSuffix, ".markdown", ".mdc", ".txt"}

// scope is where a file was found: the user's directories, or one repository.
type scope struct {
	// root is the directory names are relative to.
	root string
	// resolvedRoot is root with symlinks followed.
	resolvedRoot string
	repoID       string
	// ids collects the files a session of this scope starts with, per tool.
	start map[Tool]map[string]bool
	// own lists the IDs of the files that belong to the repository.
	own map[string]bool
}

func newScope(root, repoID string) *scope {
	return &scope{
		root:         root,
		resolvedRoot: resolve(root),
		repoID:       repoID,
		start:        map[Tool]map[string]bool{ToolClaude: {}, ToolCopilot: {}},
		own:          map[string]bool{},
	}
}

// entry says how a file is loaded.
type entry struct {
	tools    []Tool
	start    []Tool
	loads    Loads
	patterns []string
	baseDir  string
}

// always is a file a session starts with; onDemand one that loads for paths.
func always(tools ...Tool) entry {
	return entry{tools: tools, start: tools, loads: LoadsAlways}
}

func onDemand(patterns []string, tools ...Tool) entry {
	return entry{tools: tools, loads: LoadsPaths, patterns: patterns}
}

type collector struct {
	opts  Options
	files map[string]*File
}

func newCollector(opts Options) *collector {
	return &collector{opts: opts, files: map[string]*File{}}
}

// present reports whether there is a file, or a link even to nothing, at path.
func present(path string) bool {
	info, err := os.Lstat(path)
	if err != nil {
		return false
	}
	return info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 && !isDir(path)
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// add records the file at path, or merges how e loads it into the record there
// is. A placement of its own takes precedence over having been imported.
func (c *collector) add(s *scope, path string, e entry) *File {
	id := fileID(path)
	file, ok := c.files[id]
	if !ok {
		file = c.newFile(s, path)
		c.files[id] = file
	}
	if file.Loads == "" || file.Loads == LoadsImport && e.loads != LoadsImport {
		file.Loads = e.loads
		file.Patterns = append([]string{}, e.patterns...)
		file.baseDir = e.baseDir
	}
	file.Tools = union(file.Tools, e.tools)
	file.start = union(file.start, e.start)
	for _, tool := range e.start {
		s.start[tool][id] = true
	}
	if file.RepoID != "" && s.repoID != "" {
		s.own[id] = true
	}
	return file
}

func union(have, more []Tool) []Tool {
	for _, tool := range more {
		if !slices.Contains(have, tool) {
			have = append(have, tool)
		}
	}
	slices.Sort(have)
	return have
}

func (c *collector) newFile(s *scope, path string) *File {
	file := &File{
		ID:       fileID(path),
		Tools:    []Tool{},
		RepoID:   s.repoID,
		Patterns: []string{},
		path:     path,
		resolved: resolve(path),
	}
	c.name(s, file)
	file.LinkTarget = linkTarget(s, file)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return file
	}
	file.Bytes = info.Size()
	file.Tokens = int(info.Size() / bytesPerToken)
	file.ModifiedAt = info.ModTime()
	file.readable = c.mayServe(s, file.resolved)
	return file
}

// name sets the display name and directory: relative to the scope's root, or
// the file's own directory for one outside it.
func (c *collector) name(s *scope, file *File) {
	if rel, ok := within(s.root, file.path); ok {
		file.Name, file.Dir = filepath.ToSlash(rel), c.display(s.root)
		return
	}
	file.Name, file.Dir = filepath.Base(file.path), c.display(filepath.Dir(file.path))
}

// linkTarget is where path really leads, if a symlink below the root (not one
// in the way to the root) takes it elsewhere.
func linkTarget(s *scope, file *File) string {
	expected := file.path
	if rel, ok := within(s.root, file.path); ok && s.resolvedRoot != "" {
		expected = filepath.Join(s.resolvedRoot, rel)
	}
	if file.resolved == expected {
		return ""
	}
	if file.resolved != "" {
		return file.resolved
	}
	target, err := os.Readlink(file.path)
	if err != nil {
		return ""
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(file.path), target)
	}
	return target
}

// mayServe keeps a repository from exposing files through a link or an import:
// outside itself it reaches only text files under the home or the tools' own
// directories. The user's own files may lead anywhere.
func (c *collector) mayServe(s *scope, resolved string) bool {
	if resolved == "" {
		return false
	}
	if s.repoID == "" {
		return true
	}
	if _, ok := within(s.resolvedRoot, resolved); ok {
		return true
	}
	if !slices.Contains(textExtensions, strings.ToLower(filepath.Ext(resolved))) {
		return false
	}
	return slices.ContainsFunc([]string{c.opts.Home, c.opts.ClaudeDir, c.opts.CopilotDir}, func(dir string) bool {
		_, ok := within(resolve(dir), resolved)
		return ok
	})
}
