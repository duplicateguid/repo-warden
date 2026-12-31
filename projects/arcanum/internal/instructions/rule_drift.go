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
func driftFindings(ctx context.Context, r Report) []Finding {
	files := map[string]File{}
	for _, f := range r.Files {
		files[f.ID] = f
	}
	var findings []Finding
	for _, repo := range r.Repos {
		if ctx.Err() != nil {
			break
		}
		sources, texts := sharedTexts(repo, files)
		if len(texts) < 2 || importsAnother(ctx, sources, files) {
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
func sharedTexts(repo Repo, files map[string]File) ([]File, map[string]bool) {
	var sources []File
	texts := map[string]bool{}
	for _, name := range sharedSources {
		for _, id := range repo.FileIDs {
			f, ok := files[id]
			if !ok || f.Name != name {
				continue
			}
			if text, readable := readText(f); readable {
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

func reaches(ctx context.Context, from File, files map[string]File, targets, visited map[string]bool) bool {
	for _, imported := range from.Imports() {
		if ctx.Err() != nil {
			return false
		}
		id := fileID(imported.Path)
		next, ok := files[id]
		// A listed file is resolved already, and resolving can cost much.
		resolved := next.ResolvedPath()
		if !ok {
			resolved = resolve(imported.Path)
		}
		if resolved != "" && resolved != from.ResolvedPath() && targets[resolved] {
			return true
		}
		if ok && !visited[id] {
			visited[id] = true
			if reaches(ctx, next, files, targets, visited) {
				return true
			}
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
