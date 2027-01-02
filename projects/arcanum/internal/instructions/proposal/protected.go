package proposal

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"syscall"
)

// A tool loads settings, hooks, skills, agents, commands and memory from its
// directory, wherever their files really are: a repository can be inside that
// directory, and a directory of it can be a link into a repository.

const (
	pluginsDirName  = "plugins"
	projectsDirName = "projects"
	memoryDirName   = "memory"
)

// protectedTrees are the directories of a tool's directory that hold none of the
// user's instruction files, and below which a link can stand for a part of them.
var protectedTrees = slices.Concat(otherDirs, []string{
	pluginsDirName, filepath.Join(pluginsDirName, "marketplaces"), projectsDirName,
})

// protected refuses the file real, which has no links in it, if a tool's
// directory has it as something else than an instruction file: by being in that
// directory, or by a link from one of protectedTrees. It also refuses what the
// repository that holds the file has so, by protectedInProject.
func (a *area) protected(real string) error {
	for _, dir := range a.tools {
		if rel, ok := below(dir.root, real); ok && !isInstructionPath(filepath.Join(dir.name, rel)) {
			return refused("%s is not an instruction file", a.env.Display(real))
		}
	}
	targets, err := a.linkedTargets()
	if err != nil {
		return err
	}
	for _, target := range targets {
		if within(target, real) {
			return refused("%s is linked from a protected directory of a tool", a.env.Display(real))
		}
	}
	if repo, tracked := a.checkoutOf(real); tracked {
		return a.protectedInProject(repo.root, real)
	}
	return nil
}

// linkedTargets are where the protectedTrees and the links in them lead. They are
// looked up once for an area. They are paths, so a link that goes through a missing
// directory and back, or to a missing name in another case, is not seen to lead to
// its file: ADR 032 has that as an accepted limit.
func (a *area) linkedTargets() ([]string, error) {
	if a.targetsRead {
		return a.targets, nil
	}
	var targets []string
	for _, dir := range a.tools {
		for _, tree := range protectedTrees {
			found, err := treeTargets(dir.root, tree)
			if err != nil {
				return nil, err
			}
			targets = append(targets, found...)
		}
	}
	a.targets, a.targetsRead = targets, true
	return targets, nil
}

// treeTargets are where tree, below the tool's directory root, is, and where each
// link directly in it leads. Of the projects only the memory counts, and the link
// that a project itself can be.
func treeTargets(root, tree string) ([]string, error) {
	dir, _, err := follow(root, tree)
	if err != nil {
		return nil, nil // nothing can be reached by it
	}
	names, err := readNames(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
		return []string{dir}, nil
	case err != nil:
		return nil, untold("what a protected directory of a tool links to: %v", err)
	}
	targets := []string{dir}
	for _, name := range names {
		targets = appendLinked(targets, dir, name)
		if tree == projectsDirName {
			targets = appendLinked(targets, dir, filepath.Join(name, memoryDirName))
		}
	}
	return targets, nil
}

// appendLinked adds where rel, below dir, leads if it is a link.
func appendLinked(targets []string, dir, rel string) []string {
	info, err := lstat(filepath.Join(dir, rel))
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		return targets
	}
	real, _, err := follow(dir, rel)
	if err != nil {
		return targets // a link that leads nowhere that can be told
	}
	return append(targets, real)
}
