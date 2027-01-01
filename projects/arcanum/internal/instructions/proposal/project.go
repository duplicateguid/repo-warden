package proposal

import (
	"path/filepath"
	"slices"
)

// A repository has directories that tools load from too, and the files that are
// loaded from there can be elsewhere in it, by a link.

// projectDirs are the directories of a repository's root of which the
// protectedTrees are looked at.
var projectDirs = []string{claudeDirName, githubDirName, agentsDirName}

// instructionPlaces are what a tool's directory has as instruction files.
var instructionPlaces = slices.Concat(loadedDirs, []string{
	claudeFileName, localFileName, agentsFileName, copilotFileName,
})

// projectLinks are where the links in the projectDirs of one repository lead.
type projectLinks struct {
	// protected are the targets that hold protected files. None of them holds the
	// whole repository.
	protected []string
	// places are where the instructionPlaces are, of the repository and of the user.
	places []string
}

// protectedInProject refuses the file real if the repository at root has it as a
// skill, agent or the like, by a link from one of projectDirs. A link to all of the
// repository refuses nothing, and one to a directory that an instruction place is
// inside of does not refuse that place. The AGENTS.md at the root is never refused.
func (a *area) protectedInProject(root, real string) error {
	if filepath.Dir(real) == root && foldName(filepath.Base(real)) == foldName(agentsFileName) {
		return nil
	}
	links, err := a.projectLinks(root)
	if err != nil {
		return err
	}
	for _, target := range links.protected {
		if within(target, real) && !links.hasPlace(target, real) {
			return refused("%s is linked from a protected directory of the repository", a.env.Display(real))
		}
	}
	return nil
}

// hasPlace reports whether real is in an instruction place that is itself inside
// the directory target.
func (l projectLinks) hasPlace(target, real string) bool {
	return slices.ContainsFunc(l.places, func(place string) bool {
		_, inside := below(target, place)
		return inside && within(place, real)
	})
}

// projectLinks looks the links of the repository at root up, once for an area.
func (a *area) projectLinks(root string) (projectLinks, error) {
	if links, ok := a.projects[root]; ok {
		return links, nil
	}
	var links projectLinks
	for _, name := range projectDirs {
		found, err := projectTargets(root, name)
		if err != nil {
			return projectLinks{}, err
		}
		links.protected = append(links.protected, found...)
		links.addPlaces(root, name)
	}
	for _, tool := range a.tools {
		links.addPlaces(tool.root, "")
	}
	if a.projects == nil {
		a.projects = map[string]projectLinks{}
	}
	a.projects[root] = links
	return links, nil
}

// addPlaces adds where the instructionPlaces of the directory name, in base, and
// the links directly in them lead. One that cannot be listed is left out, which only
// refuses more.
func (l *projectLinks) addPlaces(base, name string) {
	for _, place := range instructionPlaces {
		if found, err := treeTargets(base, filepath.Join(name, place)); err == nil {
			l.places = append(l.places, found...)
		}
	}
}

// projectTargets are the targets of the protectedTrees in the directory name of the
// repository at root. One that holds the whole repository is left out, and so are
// the links in it, which are then those of the repository's own files.
func projectTargets(root, name string) ([]string, error) {
	var targets []string
	for _, tree := range protectedTrees {
		tree = filepath.Join(name, tree)
		if dir, _, err := follow(root, tree); err != nil || within(dir, root) {
			continue // nothing can be reached by it, or everything
		}
		found, err := treeTargets(root, tree)
		if err != nil {
			return nil, err
		}
		targets = append(targets, found...)
	}
	return slices.DeleteFunc(targets, func(target string) bool { return within(target, root) }), nil
}

// within reports whether path is dir or below it.
func within(dir, path string) bool {
	_, ok := below(dir, path)
	return ok || dir == path
}
