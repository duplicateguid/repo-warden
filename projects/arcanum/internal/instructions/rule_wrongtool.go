package instructions

import (
	"context"
	"fmt"
	"slices"
)

const wrongToolText = "Only Copilot reads the %s here, but %s ran in the last 30 days."

// wrongToolRule reports each repository with Claude sessions and instruction
// files of its own that only Copilot reads, those for its code review aside. One
// that was not looked through in full is left out, since Claude may read a file
// that is not listed.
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
		if repo.Partial || repo.Sessions30d == 0 {
			continue
		}
		if n := copilotOnlyFiles(ix, repo.FileIDs); n > 0 {
			findings = append(findings, wrongToolFinding(repo, n))
		}
	}
	return findings
}

// copilotOnlyFiles counts the files, those for Copilot code review only aside, or
// is 0 if Claude reads any of them.
func copilotOnlyFiles(ix *fileIndex, ids []string) int {
	n := 0
	for _, id := range ids {
		file, ok := ix.get(id)
		if ok && slices.Contains(file.Tools, ToolClaude) {
			return 0
		}
		if !file.reviewOnly {
			n++
		}
	}
	return n
}

// wrongToolFinding is the finding for a repository with n files for sessions.
func wrongToolFinding(repo Repo, n int) Finding {
	return Finding{
		ID:     findingID(KindWrongTool, repo.RepoID),
		Kind:   KindWrongTool,
		RepoID: repo.RepoID,
		Tool:   ToolClaude,
		Text: fmt.Sprintf(wrongToolText,
			counted(n, "instruction file"),
			counted(repo.Sessions30d, claudeSessionNoun)),
	}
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
