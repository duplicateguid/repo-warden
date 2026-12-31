package instructions

import (
	"context"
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
		if repo.Partial {
			// Its imports may not all be known.
			continue
		}
		scope := e.scope(KindDrift, repo.RepoID)
		sources, texts := e.sharedTexts(scope, repo, files)
		if len(texts) < 2 || e.stopped(scope) {
			continue
		}
		if imports, told := importsAnother(e.ctx, scope.m, sources, files); imports || !told {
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
func (e *evaluation) sharedTexts(s *evalScope, repo Repo, files map[string]File) ([]File, map[string]bool) {
	var sources []File
	texts := map[string]bool{}
	for _, name := range sharedSources {
		for _, id := range repo.FileIDs {
			f, ok := files[id]
			if !ok || f.Name != name || f.RepoID != repo.RepoID {
				continue
			}
			text, cut, readable := e.textCut(s, f)
			if cut {
				// Its end, which may differ or hold an import, was not read.
				return nil, nil
			}
			if readable {
				sources = append(sources, f)
				texts[strings.TrimSpace(text)] = true
			}
		}
	}
	return sources, texts
}

// importsAnother reports whether one of the sources reaches another through its
// imports, directly or by way of further files. told is false once the budget,
// which pays for each import gone through, is used up.
func importsAnother(ctx context.Context, m *meter, sources []File, files map[string]File) (imports, told bool) {
	others := map[string]bool{}
	for _, f := range sources {
		others[f.ResolvedPath()] = true
	}
	search := importSearch{ctx: ctx, m: m, files: files, targets: others}
	for _, from := range sources {
		search.visited = map[string]bool{from.ID: true}
		if search.reaches(from) {
			return true, true
		}
	}
	return false, !m.over() && ctx.Err() == nil
}

// importSearch looks for a way from one file to any of the targets.
type importSearch struct {
	ctx     context.Context
	m       *meter
	files   map[string]File
	targets map[string]bool
	visited map[string]bool
}

// reaches reports whether an import of from, or of a file it imports, leads to
// one of the targets. Where each import leads was found when the files were
// listed, so that nothing is looked up here.
func (s *importSearch) reaches(from File) bool {
	for _, imported := range from.imports {
		if s.ctx.Err() != nil || !s.m.spend(partCost+len(imported.Path)/lookupShare) {
			return false
		}
		if imported.resolved != from.ResolvedPath() && s.targets[imported.resolved] {
			return true
		}
		next, listed := s.files[fileID(imported.Path)]
		if !listed || s.visited[next.ID] {
			continue
		}
		s.visited[next.ID] = true
		if s.reaches(next) {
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
