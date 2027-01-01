package proposal

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// A repository has directories of its own that tools load skills, agents and the
// like from, and what is loaded from there can be elsewhere in it, by links. There
// is one rule for that: whatever those directories lead to, by links at any depth,
// is not written, no matter what else leads to it. See walk.go for how it is found.

// projectDirs are the directories of a repository's root that are looked through.
var projectDirs = []string{claudeDirName, githubDirName, agentsDirName}

// projectTrees are what is looked through in each. The projects that Claude Code
// keeps for a user are not among them: no tool reads any from a repository, and
// where the home directory is one, they hold every session. linkedTargets has them.
var projectTrees = slices.Concat(otherDirs, []string{pluginsDirName})

// projectReach is what the walk of one repository found.
type projectReach struct {
	// by has, for each place that was reached, the path that led to it.
	by map[placeKey]string
	// err is why the walk could not be finished.
	err error
}

// protectedInProject refuses the file real if the projectTrees of the repository at
// root lead to it or to a directory above it, and also if that cannot be told.
func (a *area) protectedInProject(root, real string) error {
	reach := a.projectReach(root)
	keys, err := keysAbove(real)
	if reach.err != nil {
		err = reach.err
	}
	if err != nil {
		return refused("it cannot be told whether %s is a skill or an agent of its repository too: %v",
			a.env.Display(real), err)
	}
	for _, key := range keys {
		if by, ok := reach.by[key]; ok {
			return refused("%s is also a skill, an agent, a command or the like of its repository, by way of %s. "+
				"Change it in an editor instead", a.env.Display(real), a.env.Display(by))
		}
	}
	return nil
}

// projectReach walks the repository at root, once for an area.
func (a *area) projectReach(root string) projectReach {
	if reach, ok := a.projects[root]; ok {
		return reach
	}
	var trees []string
	for _, dir := range projectDirs {
		for _, tree := range projectTrees {
			trees = append(trees, filepath.Join(dir, tree))
		}
	}
	w := newWalk()
	reach := projectReach{err: w.run(root, trees), by: w.reached}
	if a.projects == nil {
		a.projects = map[string]projectReach{}
	}
	a.projects[root] = reach
	return reach
}

// keysAbove are the keys of the file real, which has no links in its path, and of
// every directory above it. Each also has those that a link made before it was
// there, or one that spells it in another way, can have for it.
func keysAbove(real string) ([]placeKey, error) {
	var keys []placeKey
	var rest []string // the names below path
	for path := real; ; path = filepath.Dir(path) {
		info, err := os.Lstat(path)
		if ignoreMissing(err) != nil {
			return nil, err
		}
		if err == nil {
			keys = append(keys, keysFrom(info, rest)...)
		}
		if path == filepath.Dir(path) {
			return keys, nil
		}
		rest = slices.Insert(rest, 0, filepath.Base(path))
	}
}

// keysFrom are the keys of the directory that info describes, and of each of the
// names below it, which are one in the other.
func keysFrom(info fs.FileInfo, names []string) []placeKey {
	key := keyOf(info)
	keys := []placeKey{key}
	for _, name := range names {
		key = key.below(name)
		keys = append(keys, key)
	}
	return keys
}

// within reports whether path is dir or below it.
func within(dir, path string) bool {
	_, ok := below(dir, path)
	return ok || dir == path
}
