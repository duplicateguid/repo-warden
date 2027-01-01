package instructions

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
)

// foreignShare is the part, as one over it, of a scope's limits of files and of
// imports that files of other owners may take up. What the scope holds itself is
// so listed whatever a file it imports from elsewhere leads to.
const foreignShare = 4

// view is how one scope reaches one file: which tools of its own read it, how it
// loads for them, what it was seen to import and whether the scope may read it.
// Every scope has its own view of a file, and its rules go by that one. The
// report says of a file what the view of its owner is; see owner.
type view struct {
	file *File
	entry
	// imports are what the file was seen to import, or nil if the scope did not
	// read it for that.
	imports []Import
	// readable reports that the rights of one of the scope's references to the
	// file allow it to be read.
	readable bool
}

// describe adds one more way the scope reaches the file. A placement of its own
// takes precedence over being imported.
func (v *view) describe(e entry) {
	if v.loads == "" || v.loads == LoadsImport && e.loads != LoadsImport {
		v.loads, v.patterns, v.baseDir = e.loads, e.patterns, e.baseDir
	}
	v.reviewOnly = v.reviewOnly || e.reviewOnly
	v.tools = union(v.tools, e.tools)
	v.start = union(v.start, e.start)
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

// views are what a scope reaches, by the ID of the file.
type views map[string]*view

// merge adds the views of another scope of the same owner, as Copilot's user
// directory is of Claude's.
func (all views) merge(more views) views {
	if all == nil {
		return more
	}
	for id, v := range more {
		have, ok := all[id]
		if !ok {
			all[id] = v
			continue
		}
		have.describe(v.entry)
		have.readable = have.readable || v.readable
		if have.imports == nil {
			have.imports = v.imports
		}
	}
	return all
}

// foreign lists the views of files that only scopes other than their owner
// reach, in the order of their paths.
func (all views) foreign() []*view {
	var found []*view
	for _, v := range all {
		if v.file.unowned {
			found = append(found, v)
		}
	}
	slices.SortFunc(found, func(a, b *view) int { return strings.Compare(a.file.path, b.file.path) })
	return found
}

// owner is whose a file is: a tracked repository, or the user if repoID is empty.
// It is decided by where the path of the file is, and never by who reached it, so
// that it does not depend on the order in which the scopes are looked through.
type owner struct {
	repoID string
	// root is the directory the file's name is relative to, and resolvedRoot
	// that directory with symlinks followed. They are empty for a file of the
	// user's outside the tools' directories.
	root, resolvedRoot string
}

// ownersOf lists whose the files below each root are. A repository can be named
// by the path it is tracked at and by where that leads. The tools' directories
// are the user's, even where one of them is itself a repository.
func ownersOf(opts Options) map[string]owner {
	owners := map[string]owner{}
	for _, repo := range opts.Repos {
		if root := resolve(repo.Path); root != "" {
			owners[root] = owner{repo.ID, root, root}
		}
	}
	for _, repo := range opts.Repos {
		owners[filepath.Clean(repo.Path)] = owner{repo.ID, repo.Path, resolve(repo.Path)}
	}
	for _, dir := range []string{opts.ClaudeDir, opts.CopilotDir} {
		owners[filepath.Clean(dir)] = owner{"", dir, resolve(dir)}
	}
	return owners
}

// ownerOf is whose the file at path is: that of the innermost root the path is
// in. A link below the root does not change it: a rule in ~/.claude/rules that is
// a link into a repository is the user's, and a CLAUDE.md of a repository that is
// a link to a file of the user's is the repository's. The two names of such a
// file are two files in the report, each with an owner of its own. The answer
// means nothing once the budget is used up.
func (c *collector) ownerOf(path string) owner {
	for dir := filepath.Dir(path); c.m.spend(partCost + len(dir)/lookupShare); dir = filepath.Dir(dir) {
		if found, ok := c.owners[dir]; ok {
			return found
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	return owner{}
}

// startTokens adds up what a session starts with that begins with all of these
// views, counting a file reached by two names once.
func startTokens(all ...views) map[Tool]int {
	tokens := map[Tool]int{}
	for _, tool := range weightTools {
		counted := map[string]bool{}
		tokens[tool] = 0
		for _, reached := range all {
			for _, v := range reached {
				key := v.file.resolved
				if key == "" || counted[key] || !slices.Contains(v.start, tool) {
					continue
				}
				counted[key] = true
				tokens[tool] += v.file.Tokens
			}
		}
	}
	return tokens
}

// listFiles writes to each file what its owner's view says of it, and lists them
// all. Of a file that its owner does not reach, nothing is said but that it is
// imported: what others make of it stays with them.
func (c *collector) listFiles() []File {
	served := map[string]bool{}
	for repoID, all := range c.reached {
		for id, v := range all {
			if v.file.RepoID == repoID {
				v.file.tell(v)
			} else {
				served[id] = served[id] || v.readable
			}
			if repoID == "" {
				v.file.userStart = v.start
			}
		}
	}
	files := make([]File, 0, len(c.files))
	checkouts := map[string]string{}
	for id, file := range c.files {
		if file.Loads == "" {
			file.Loads, file.unowned, file.readable = LoadsImport, true, served[id]
		}
		file.RealRepoID = c.realRepoID(file, checkouts)
		files = append(files, *file)
	}
	slices.SortFunc(files, func(a, b File) int {
		return cmp.Or(strings.Compare(a.RepoID, b.RepoID), strings.Compare(a.path, b.path))
	})
	return files
}

// realRepoID is File.RealRepoID. checkouts keeps the repository that each
// directory is in.
func (c *collector) realRepoID(file *File, checkouts map[string]string) string {
	if file.resolved == "" {
		return ""
	}
	dir := filepath.Dir(file.resolved)
	id, known := checkouts[dir]
	if !known {
		held := ""
		for _, root := range c.roots {
			if _, ok := within(root, dir); ok && len(root) > len(held) {
				held = root
			}
		}
		id = c.rootIDs[held]
		checkouts[dir] = id
	}
	if id == file.RepoID {
		return ""
	}
	return id
}

// tell writes the view of the file's owner to the report's record of it.
func (f *File) tell(v *view) {
	f.Tools = union(f.Tools, v.tools)
	f.Loads = v.loads
	f.Patterns = append(f.Patterns, v.patterns...)
	f.baseDir = v.baseDir
	f.reviewOnly = v.reviewOnly
	f.start = v.start
	f.imports = v.imports
	f.readable = v.readable
}
