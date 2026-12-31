package instructions

import (
	"context"
	"fmt"
	"slices"
)

const wrongToolText = "Only Copilot reads the %s here, but %s ran in the last 30 days."

// wrongToolRule reports each repository with Claude sessions and instruction
// files of its own that only Copilot reads. One that was not looked through in
// full is left out, since Claude may read a file that is not listed.
//
// The opposite case is not reported: Copilot sessions are not counted, and
// Copilot reads CLAUDE.md too.
func wrongToolRule(e *evaluation) []Finding {
	return wrongToolFindings(e.ctx, e.report, newFileIndex(e.report.Files))
}

// wrongToolFindings is wrongToolRule with its index and context given, so that
// the tests can count the reads. Once ctx is done it lists no more repositories,
// and Build marks the ones left out partial. ix is the report's files, built
// once for the evaluation.
func wrongToolFindings(ctx context.Context, r Report, ix *fileIndex) []Finding {
	var findings []Finding
	for _, repo := range r.Repos {
		if ctx.Err() != nil {
			break
		}
		if wrongToolApplies(repo, ix) {
			findings = append(findings, wrongToolFinding(repo))
		}
	}
	return findings
}

// wrongToolApplies reports whether the repository has Claude sessions and
// instruction files that only Copilot reads, and was looked through in full.
func wrongToolApplies(repo Repo, ix *fileIndex) bool {
	return !repo.Partial && repo.Sessions30d > 0 && len(repo.FileIDs) > 0 && !claudeReadsAny(ix, repo.FileIDs)
}

func wrongToolFinding(repo Repo) Finding {
	return Finding{
		ID:     findingID(KindWrongTool, repo.RepoID),
		Kind:   KindWrongTool,
		RepoID: repo.RepoID,
		Tool:   ToolClaude,
		Text: fmt.Sprintf(wrongToolText,
			counted(len(repo.FileIDs), "instruction file"),
			counted(repo.Sessions30d, claudeSessionNoun)),
	}
}

func claudeReadsAny(ix *fileIndex, ids []string) bool {
	return slices.ContainsFunc(ids, func(id string) bool {
		file, ok := ix.get(id)
		return ok && slices.Contains(file.Tools, ToolClaude)
	})
}

// fileIndex finds the files of a report by ID with one map read each, where a
// scan of the report's files would cost one comparison per file. lookups counts
// the reads, for the tests.
type fileIndex struct {
	byID    map[string]File
	lookups int
}

func newFileIndex(files []File) *fileIndex {
	ix := &fileIndex{byID: make(map[string]File, len(files))}
	for _, f := range files {
		ix.byID[f.ID] = f
	}
	return ix
}

func (ix *fileIndex) get(id string) (File, bool) {
	ix.lookups++
	f, ok := ix.byID[id]
	return f, ok
}
