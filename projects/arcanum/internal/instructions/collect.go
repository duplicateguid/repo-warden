package instructions

import (
	"context"
	"os"
	"path/filepath"
	"slices"
)

// textExtensions are the files whose content is served when they are the
// user's, or a repository links or imports them from outside itself.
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
	// entries counts what the walks of rules directories have visited.
	entries int
	// imports counts the imports that were followed.
	imports int
	// parts counts the path components walked to judge paths.
	parts int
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
	// ctx ends the walks of one Discover call, which the collector lives for.
	ctx   context.Context
	opts  Options
	files map[string]*File
	// maxEntries caps the entries the rules walks of one scope visit, and
	// maxImports the imports that are followed for one scope. maxParts caps the
	// path components walked for one scope.
	maxEntries int
	maxImports int
	maxParts   int
	// roots are the tracked repositories, with symlinks followed.
	roots []string
	// gitRoots remembers what gitRoot found.
	gitRoots map[string]string
	// configured holds the links on the way to the directories in opts.
	configured map[string]bool
	// resolvedHome is the home with symlinks followed.
	resolvedHome string
	// toolDirs are the tools' user directories with symlinks followed.
	toolDirs []string
	// walks remembers what walkPath found, by path; repos and holders what
	// repoOf and holder found, by directory.
	walks   map[string]pathLinks
	repos   map[string]string
	holders map[string]string
}

func newCollector(ctx context.Context, opts Options) *collector {
	c := &collector{
		ctx:          ctx,
		opts:         opts,
		files:        map[string]*File{},
		maxEntries:   maxRuleEntries,
		maxImports:   maxImportsPerScope,
		maxParts:     maxScopeParts,
		gitRoots:     map[string]string{},
		configured:   configuredLinks(opts),
		resolvedHome: resolve(opts.Home),
		toolDirs:     []string{resolve(opts.ClaudeDir), resolve(opts.CopilotDir)},
		walks:        map[string]pathLinks{},
		repos:        map[string]string{},
		holders:      map[string]string{},
	}
	for _, repo := range opts.Repos {
		if root := resolve(repo.Path); root != "" {
			c.roots = append(c.roots, root)
		}
	}
	return c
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
// is. A placement of its own takes precedence over having been imported, and a
// repository takes over a file of its own that was reached by import before. The
// file is served if the rights of any reference to it, t here, allow that.
func (c *collector) add(s *scope, path string, e entry, t trust) *File {
	id := fileID(path)
	file, ok := c.files[id]
	if !ok {
		file = c.newFile(s, path)
		c.files[id] = file
	} else {
		c.retry(s, file)
		if c.claims(s, file) {
			c.assign(s, file)
		}
	}
	file.readable = file.readable || file.regular && c.mayServe(s, t, file.path, file.resolved)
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

// retry resolves a file that another scope recorded without being able to, as
// one over its budget is.
func (c *collector) retry(s *scope, file *File) {
	if file.resolved != "" {
		return
	}
	if file.resolved = c.walkPath(s, file.path).resolved; file.resolved != "" {
		file.LinkTarget = linkTarget(&scope{root: file.ownerRoot, resolvedRoot: resolve(file.ownerRoot)}, file)
	}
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

// claims reports whether the scope's repository takes file from whoever reached
// it first by import: it holds the file, and the owner either does not or is a
// repository around it. The tools' user directories stay the user's.
func (c *collector) claims(s *scope, file *File) bool {
	if s.repoID == "" || s.repoID == file.RepoID || file.Loads != LoadsImport {
		return false
	}
	if _, ok := within(s.root, file.path); !ok {
		return false
	}
	for _, dir := range []string{c.opts.ClaudeDir, c.opts.CopilotDir} {
		if _, ok := within(dir, file.path); ok {
			return false
		}
	}
	_, held := within(file.ownerRoot, file.path)
	return !held || len(s.root) > len(file.ownerRoot)
}

func (c *collector) newFile(s *scope, path string) *File {
	file := &File{
		ID:       fileID(path),
		Tools:    []Tool{},
		Patterns: []string{},
		path:     path,
		resolved: c.walkPath(s, path).resolved,
	}
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		file.Bytes = info.Size()
		file.Tokens = int(info.Size() / bytesPerToken)
		file.ModifiedAt = info.ModTime()
		file.regular = true
	}
	c.assign(s, file)
	return file
}

// assign makes file the scope's: its repository and names.
func (c *collector) assign(s *scope, file *File) {
	file.RepoID, file.ownerRoot = s.repoID, s.root
	c.name(s, file)
	file.LinkTarget = c.display(linkTarget(s, file))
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
