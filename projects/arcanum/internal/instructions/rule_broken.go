package instructions

import "fmt"

// brokenFindings reports what a file points at that is not there: the target of
// a symlink, an import, the files of a glob, or a task.
func brokenFindings(e *evaluation) []Finding {
	repos := map[string]Repo{}
	for _, repo := range e.report.Repos {
		repos[repo.RepoID] = repo
	}
	var findings []Finding
	for _, f := range e.report.Files {
		if e.ctx.Err() != nil {
			break
		}
		findings = append(findings, danglingLink(f)...)
		findings = append(findings, missingImports(f)...)
		repo, ok := repos[f.RepoID]
		if f.RepoID == "" || !ok {
			// A user-level file's globs and tasks are relative to wherever a
			// session runs, so there is nothing to check them against.
			continue
		}
		findings = append(findings, e.unmatchedPatterns(f)...)
		findings = append(findings, e.undefinedTasks(f, repo.Path())...)
	}
	return findings
}

func danglingLink(f File) []Finding {
	if f.LinkTarget == "" || f.ResolvedPath() != "" {
		return nil
	}
	text := fmt.Sprintf("%s is a symlink to %s, which does not exist.", shownName(f), f.LinkTarget)
	return []Finding{fileFinding(KindBroken, f, "link", text)}
}

func missingImports(f File) []Finding {
	var findings []Finding
	for _, imported := range f.Imports() {
		if imported.Exists {
			continue
		}
		text := fmt.Sprintf("%s imports @%s, which does not exist.", shownName(f), imported.Ref)
		findings = append(findings, fileFinding(KindBroken, f, "import:"+imported.Ref, text))
	}
	return findings
}
