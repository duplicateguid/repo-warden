package instructions

import (
	"context"
	"slices"
	"strings"
)

// sharedSources are the files of a repository root that each hold its main
// instructions for some tool.
var sharedSources = []string{
	claudeFileName,
	claudeDirName + "/" + claudeFileName,
	agentsFileName,
	claudeDirName + "/" + agentsFileName,
	githubDirName + "/" + copilotFileName,
}

// driftFindings reports repositories whose main instruction files say different
// things and have no import between them to share any of it.
func driftFindings(e *evaluation) []Finding {
	files := map[string]File{}
	for _, f := range e.report.Files {
		files[f.ID] = f
	}
	var findings []Finding
	for _, repo := range e.report.Repos {
		if e.ctx.Err() != nil {
			break
		}
		if repo.partial {
			// Its imports may not all be known.
			continue
		}
		sources, texts := e.sharedTexts(repo, files)
		if len(texts) < 2 || e.stopped(repo.RepoID) || importsAnother(e.ctx, sources, files) {
			continue
		}
		names := make([]string, len(sources))
		for i, f := range sources {
			names[i] = f.Name
		}
		findings = append(findings, keyedFinding(KindDrift, "", repo.RepoID, "sources", driftText(names)))
	}
	return findings
}

// sharedTexts returns the repository's readable main files, in the order of
// sharedSources, and their distinct texts.
func (e *evaluation) sharedTexts(repo Repo, files map[string]File) ([]File, map[string]bool) {
	var sources []File
	texts := map[string]bool{}
	for _, name := range sharedSources {
		for _, id := range repo.FileIDs {
			f, ok := files[id]
			if !ok || f.Name != name {
				continue
			}
			if text, readable := e.text(f); readable {
				sources = append(sources, f)
				texts[strings.TrimSpace(text)] = true
			}
		}
	}
	return sources, texts
}

// importsAnother reports whether one of the sources reaches another through its
// imports, directly or by way of further files.
func importsAnother(ctx context.Context, sources []File, files map[string]File) bool {
	others := map[string]bool{}
	for _, f := range sources {
		others[f.ResolvedPath()] = true
	}
	return slices.ContainsFunc(sources, func(from File) bool {
		return reaches(ctx, from, files, others, map[string]bool{from.ID: true})
	})
}

// reaches reports whether an import of from, or of a file it imports, leads to
// one of the targets. Where each import leads was found when the files were
// listed, so that nothing is looked up here.
func reaches(ctx context.Context, from File, files map[string]File, targets, visited map[string]bool) bool {
	for _, imported := range from.imports {
		if ctx.Err() != nil {
			return false
		}
		if imported.resolved != from.ResolvedPath() && targets[imported.resolved] {
			return true
		}
		next, listed := files[fileID(imported.Path)]
		if !listed || visited[next.ID] {
			continue
		}
		visited[next.ID] = true
		if reaches(ctx, next, files, targets, visited) {
			return true
		}
	}
	return false
}

func driftText(names []string) string {
	last := len(names) - 1
	list := strings.Join(names[:last], ", ") + " and " + names[last]
	if len(names) == 2 {
		return list + " differ and neither imports the other."
	}
	return list + " differ and none imports another."
}
