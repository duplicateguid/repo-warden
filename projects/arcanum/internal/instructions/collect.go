package instructions

import (
	"context"
	"path/filepath"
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
	// views are the files the scope reaches, and how.
	views views
	// placed are the files whose imports are followed once all placements are
	// listed, and later the imports of other owners' files, which come last.
	placed []placement
	later  []reference
	// entries counts what the walks of rules directories have visited, except in
	// the directories outside the scope, which outside is for.
	entries int
	outside outside
	// imports counts the imports that were followed, foreignImports those of
	// them that lead to files of other owners, and foreignFiles such files.
	imports, foreignImports, foreignFiles int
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
		views:        views{},
	}
}

// entry says how a file is loaded.
type entry struct {
	tools    []Tool
	start    []Tool
	loads    Loads
	patterns []string
	baseDir  string
	// reviewOnly is that of the file's frontmatter.
	reviewOnly bool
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
	ctx  context.Context
	opts Options
	// files are the files found, each once whoever reaches it, with what does
	// not depend on that.
	files map[string]*File
	// maxEntries caps the entries the rules walks of one scope visit, and again
	// those they visit outside it,
	// maxImports the imports that are followed for one scope, and maxFiles the
	// files that are recorded for it. budget is the work done for one scope.
	maxEntries int
	maxImports int
	maxFiles   int
	// maxDirs caps the directories of one repository that are looked in, and
	// maxListed the entries of one of them that are read.
	maxDirs   int
	maxListed int
	budget    int
	// roots are the tracked repositories, with symlinks followed.
	roots []string
	// rootIDs are the IDs of the repositories at roots.
	rootIDs map[string]string
	// owners says whose the files below a directory are; see ownerOf.
	owners map[string]owner
	// configured holds the links on the way to the directories in opts.
	configured map[string]bool
	// resolvedHome is the home with symlinks followed.
	resolvedHome string
	// toolDirs are the tools' user directories with symlinks followed.
	toolDirs []string
	// lookups are those of the scope whose files are being looked at. They start
	// anew with each scope.
	lookups
	// trusts numbers the rights met in the scope: see trustID.
	trusts map[trustStep]int
	// clock replaces the clock of the scopes' meters, in tests.
	clock func() time.Time
	// cur is the scope being looked at.
	cur *scope
	// userPartial reports that the user's own files were not looked through
	// in full.
	userPartial bool
	// reached is what each owner reaches, by its repository's ID.
	reached map[string]views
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
		maxListed:    maxDirEntries,
		budget:       scopeBudget,
		configured:   configuredLinks(opts),
		resolvedHome: resolve(opts.Home),
		toolDirs:     []string{resolve(opts.ClaudeDir), resolve(opts.CopilotDir)},
		owners:       ownersOf(opts),
		rootIDs:      map[string]string{},
		reached:      map[string]views{},
	}
	for _, repo := range opts.Repos {
		if root := resolve(repo.Path); root != "" {
			c.roots = append(c.roots, root)
			if _, known := c.rootIDs[root]; !known {
				c.rootIDs[root] = repo.ID
			}
		}
	}
	return c
}

// begin makes s the scope whose files are looked at. Its work is counted from
// nothing, and nothing found for another scope is remembered: a scope that ran
// out of budget may have remembered wrongly.
func (c *collector) begin(s *scope) {
	c.cur = s
	c.lookups = c.newLookups(c.budget)
	s.meter = c.m
	s.outside = outside{lookups: c.newLookups(c.budget / outsideShare)}
	c.trusts = map[trustStep]int{}
}

// stopped reports that no more is looked at for the scope: the collector's
// context is done, or the scope's budget is used up.
func (c *collector) stopped() bool { return c.ctx.Err() != nil || c.m.over() }

// admit pays for one more file that the scope reaches, unless the scope has its
// limit of files, or of those of other owners, or no budget for it: the report
// names the file by its path, and by where that leads. It costs the same whether
// or not another scope has reached the file before.
func (c *collector) admit(s *scope, file *File) bool {
	foreign := file.RepoID != s.repoID
	if len(s.views) >= c.maxFiles || foreign && s.foreignFiles >= c.maxFiles/foreignShare {
		s.partial = true
		return false
	}
	if !c.m.report(len(file.path) + len(file.resolved) + len(file.LinkTarget)) {
		return false
	}
	if foreign {
		s.foreignFiles++
	}
	return true
}

// add lists the file at path for the scope, or adds e to how the scope reaches it.
// It returns the scope's view of the file, and whether the rights of this
// reference, t, allow reading it.
//
// Once the scope's budget is used up nothing is listed, and there is no view: what
// was found out about the file may be wrong. Nor is there one for a file past a
// limit of the scope.
func (c *collector) add(s *scope, path string, e entry, t trust) (*view, bool) {
	id := fileID(path)
	at := c.w.walk(path)
	file, listed := c.files[id]
	if !listed {
		file = c.newFile(path, at)
	}
	readable := file.regular && at.resolved == file.resolved && c.mayServe(t, path, at)
	if c.m.over() {
		return nil, false
	}
	v, reached := s.views[id]
	if !reached {
		if !c.admit(s, file) {
			return nil, false
		}
		v = &view{file: file}
		s.views[id], c.files[id] = v, file
	}
	v.describe(e)
	v.readable = v.readable || readable
	return v, readable
}

// newFile describes the file at path, which leads to at. Its names are those its
// owner has for it.
func (c *collector) newFile(path string, at walk) *File {
	of := c.ownerOf(path)
	file := &File{
		ID:       fileID(path),
		RepoID:   of.repoID,
		Tools:    []Tool{},
		Patterns: []string{},
		path:     path,
		resolved: at.resolved,
	}
	if at.regular {
		c.measure(file)
	}
	c.name(of, file)
	file.LinkTarget = c.display(c.linkTarget(of, file))
	return file
}

// measure looks at the size and time of the file.
func (c *collector) measure(file *File) {
	info, err := c.m.lstat(file.resolved)
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	file.Bytes = info.Size()
	file.Tokens = int(info.Size() / bytesPerToken)
	file.ModifiedAt = info.ModTime()
	file.regular = true
}

// name sets the display name and directory: relative to the owner's root, or
// the file's own directory for one outside it.
func (c *collector) name(of owner, file *File) {
	if rel, ok := within(of.root, file.path); ok {
		file.Name, file.Dir = filepath.ToSlash(rel), c.display(of.root)
		return
	}
	file.Name, file.Dir = filepath.Base(file.path), c.display(filepath.Dir(file.path))
}

// linkTarget is where path really leads, if a symlink below the root (not one
// in the way to the root) takes it elsewhere.
func (c *collector) linkTarget(of owner, file *File) string {
	expected := file.path
	if rel, ok := within(of.root, file.path); ok && of.resolvedRoot != "" {
		expected = filepath.Join(of.resolvedRoot, rel)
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
