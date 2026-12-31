package instructions

import "fmt"

// brokenFindings reports what a file points at that is not there: the target of
// a symlink, an import, the files of a glob, or a task.
func brokenFindings(e *evaluation) []Finding {
	var all []Finding
	for _, f := range e.report.Files {
		if e.ctx.Err() != nil {
			break
		}
		if f.unowned {
			// Its owner is not told of a file that only others make use of.
			continue
		}
		found := &findings{s: e.scope(KindBroken, f.RepoID)}
		danglingLink(found, f)
		missingImports(found, f)
		// A user-level file's globs and tasks are relative to wherever a session
		// runs, so there is nothing to check them against.
		if root, ok := e.roots[f.RepoID]; ok && f.RepoID != "" {
			e.unmatchedPatterns(found, f)
			e.undefinedTasks(found, f, root)
		}
		all = append(all, found.list...)
	}
	return all
}

func danglingLink(found *findings, f File) {
	if f.LinkTarget == "" || f.ResolvedPath() != "" {
		return
	}
	text := fmt.Sprintf("%s is a symlink to %s, which does not exist.", shownName(f), shorten(f.LinkTarget))
	found.add(KindBroken, f, "link", text)
}

func missingImports(found *findings, f File) {
	for _, imported := range f.imports {
		if imported.Exists {
			continue
		}
		text := fmt.Sprintf("%s imports @%s, which does not exist.", shownName(f), shorten(imported.Ref))
		if !found.add(KindBroken, f, "import:"+imported.Ref, text) {
			return
		}
	}
}
