package instructions

import (
	"fmt"
	"slices"
)

const wrongToolText = "Only Copilot reads the %s here, but %s ran in the last 30 days."

// wrongToolRule reports each repository with Claude sessions and instruction
// files of its own that only Copilot reads.
//
// The opposite case is not reported: Copilot sessions are not counted, and
// Copilot reads CLAUDE.md too.
func wrongToolRule(r Report) []Finding {
	var findings []Finding
	for _, repo := range r.Repos {
		if repo.Sessions30d == 0 || len(repo.FileIDs) == 0 || claudeReadsAny(r, repo.FileIDs) {
			continue
		}
		findings = append(findings, Finding{
			ID:     findingID(KindWrongTool, repo.RepoID),
			Kind:   KindWrongTool,
			RepoID: repo.RepoID,
			Text: fmt.Sprintf(wrongToolText,
				counted(len(repo.FileIDs), "instruction file"),
				counted(repo.Sessions30d, claudeSessionNoun)),
		})
	}
	return findings
}

func claudeReadsAny(r Report, ids []string) bool {
	return slices.ContainsFunc(ids, func(id string) bool {
		file, ok := r.File(id)
		return ok && slices.Contains(file.Tools, ToolClaude)
	})
}
