package proposal

import (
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
		return untold("whether %s is a skill or an agent of its repository too: %v", a.env.Display(real), err)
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

// within reports whether path is dir or below it.
func within(dir, path string) bool {
	_, ok := below(dir, path)
	return ok || dir == path
}
