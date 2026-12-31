package instructions

import (
	"context"
	"path/filepath"
	"slices"
	"time"
)

// maxFilesPerScope bounds the files listed for the user's directories, or for
// one repository.
const maxFilesPerScope = 5000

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
	// files counts the files recorded for the scope.
	files int
	// partial reports that a limit kept the scope from being looked through in
	// full, so that it may hold files that are not listed.
	partial bool
	// meter counts the work done for the scope, once the collector begins it.
	meter *meter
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
	// maxEntries caps the entries the rules walks of one scope visit,
	// maxImports the imports that are followed for one scope, and maxFiles the
	// files that are recorded for it. budget is the work done for one scope.
	maxEntries int
	maxImports int
	maxFiles   int
	// maxDirs caps the directories of one repository that are looked in.
	maxDirs int
	budget  int
	// roots are the tracked repositories, with symlinks followed.
	roots []string
	// configured holds the links on the way to the directories in opts.
	configured map[string]bool
	// resolvedHome is the home with symlinks followed.
	resolvedHome string
	// toolDirs are the tools' user directories with symlinks followed.
	toolDirs []string
	// m is the meter of the scope whose files are being looked at, and w follows
	// its paths. gitRoots, repos and holders remember what gitRoot, repoOf and
	// holder found, by directory. All of them start anew with each scope.
	m        *meter
	w        *walker
	gitRoots map[string]string
	repos    map[string]string
	holders  map[string]string
	// trusts numbers the rights met in the scope: see trustID.
	trusts map[trustStep]int
	// clock replaces the clock of the scopes' meters, in tests.
	clock func() time.Time
	// cur is the scope being looked at.
	cur *scope
	// userPartial reports that the user's own files were not looked through
	// in full.
	userPartial bool
}

func newCollector(ctx context.Context, opts Options) *collector {
	c := &collector{
		ctx:          ctx,
		opts:         opts,
		files:        map[string]*File{},
		maxEntries:   maxRuleEntries,
		maxImports:   maxImportsPerScope,
		maxFiles:     maxFilesPerScope,
		maxDirs:      maxRepoDirs,
		budget:       scopeBudget,
		configured:   configuredLinks(opts),
		resolvedHome: resolve(opts.Home),
		toolDirs:     []string{resolve(opts.ClaudeDir), resolve(opts.CopilotDir)},
	}
	for _, repo := range opts.Repos {
		if root := resolve(repo.Path); root != "" {
			c.roots = append(c.roots, root)
		}
	}
	return c
}

// begin makes s the scope whose files are looked at. Its work is counted from
// nothing, and nothing found for another scope is remembered: a scope that ran
// out of budget may have remembered wrongly.
func (c *collector) begin(s *scope) {
	c.cur = s
	s.meter = newMeter(c.budget)
	if c.clock != nil {
		s.meter.clock = c.clock
	}
	c.m = s.meter
	c.w = newWalker(c.m)
	c.w.note = c.noteLink
	c.gitRoots, c.repos, c.holders = map[string]string{}, map[string]string{}, map[string]string{}
	c.trusts = map[trustStep]int{}
}

// stopped reports that no more is looked at for the scope: the collector's
// context is done, or the scope's budget is used up.
func (c *collector) stopped() bool { return c.ctx.Err() != nil || c.m.over() }

// record lists a file for the first time, unless the scope has its limit of
// files or no budget for it: the report names the file by its path, and by
// where that leads.
func (c *collector) record(s *scope, id string, file *File) bool {
	if s.files >= c.maxFiles {
		s.partial = true
		return false
	}
	if !c.m.report(len(file.path) + len(file.resolved) + len(file.LinkTarget)) {
		return false
	}
	s.files++
	c.files[id] = file
	return true
}

// add records the file at path, or merges how e loads it into the record there
// is. A placement of its own takes precedence over having been imported, and a
// repository takes over a file of its own that was reached by import before. The
// file is served if the rights of any reference to it, t here, allow that.
//
// Once the scope's budget is used up nothing is recorded, and the file returned
// is not one of the report's: what was found out about it may be wrong. Nor is a
// file recorded that would be one more than maxFiles for the scope.
func (c *collector) add(s *scope, path string, e entry, t trust) *File {
	id := fileID(path)
	at := c.w.walk(path)
	file, listed := c.files[id]
	if !listed {
		file = c.newFile(s, path, at)
	}
	serve := file.regular && at.resolved == file.resolved && c.mayServe(t, path, at)
	if c.m.over() {
		return &File{}
	}
	if listed && c.claims(s, file) {
		c.assign(s, file)
		// What the scope that imported it said of the file goes with it.
		file.Tools, file.start, file.imports = nil, nil, nil
	}
	if !listed && !c.record(s, id, file) {
		return &File{}
	}
	file.readable = file.readable || serve
	if c.owns(file) {
		c.describe(file, e)
	}
	// What another scope's file is said to be stays with its owner: a
	// repository that imports the file changes only what its own sessions
	// start with.
	for _, tool := range e.start {
		s.start[tool][id] = true
	}
	// A repository lists the files it holds. One it only imports from another
	// is listed there, and is the user's own otherwise.
	if s.repoID != "" && file.ownerRoot == s.root {
		s.own[id] = true
	}
	return file
}

// owns reports whether the file belongs to the scope being looked at, which
// alone may change what the report says of it.
func (c *collector) owns(file *File) bool { return file.ownerRoot == c.cur.root }

// describe adds to a file how its own scope reaches it: how it loads, and
// which tools read it and start with it.
func (c *collector) describe(file *File, e entry) {
	if file.Loads == "" || file.Loads == LoadsImport && e.loads != LoadsImport {
		file.Loads = e.loads
		file.Patterns = append([]string{}, e.patterns...)
		file.baseDir = e.baseDir
	}
	file.Tools = union(file.Tools, e.tools)
	file.start = union(file.start, e.start)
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

// newFile describes the file at path, which leads to at.
func (c *collector) newFile(s *scope, path string, at walk) *File {
	file := &File{
		ID:       fileID(path),
		Tools:    []Tool{},
		Patterns: []string{},
		path:     path,
		resolved: at.resolved,
	}
	if !at.regular {
		c.assign(s, file)
		return file
	}
	if info, err := c.m.lstat(at.resolved); err == nil && info.Mode().IsRegular() {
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
	file.LinkTarget = c.display(c.linkTarget(s, file))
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
func (c *collector) linkTarget(s *scope, file *File) string {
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
	dir := c.w.walk(filepath.Dir(file.path))
	if !dir.dir {
		return ""
	}
	target, err := c.m.readlink(filepath.Join(dir.resolved, filepath.Base(file.path)))
	if err != nil {
		return ""
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(file.path), target)
	}
	return target
}
