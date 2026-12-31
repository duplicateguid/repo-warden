package instructions

import (
	"fmt"
	"strconv"
)

const (
	// weightBudgetTokens is how much user-level text a session may start with.
	weightBudgetTokens = 8000
	// weightShare is the part of the total, as one over it, that a single file
	// may make up before it is reported too.
	weightShare = 4

	weightTotalText   = "About %s tokens of your instructions start every %s session, over the budget of %s."
	weightLargestText = "This file is about %s of the %s tokens of your instructions that start every %s session."
	weightTotalKey    = "total"
	weightLargestKey  = "largest"
)

var toolNames = map[Tool]string{ToolClaude: "Claude", ToolCopilot: "Copilot"}

// userLoad is the user-level text that a tool's sessions start with.
type userLoad struct {
	total   int
	largest File
}

// weightRule reports, for each tool, user-level text over the budget, and then
// the largest of those files if it is over a quarter of the total. Both point
// at that file.
func weightRule(r Report) []Finding {
	var findings []Finding
	for _, tool := range []Tool{ToolClaude, ToolCopilot} {
		load := startLoad(r, tool)
		if load.total <= weightBudgetTokens {
			continue
		}
		findings = append(findings, weightTotal(tool, load))
		if load.largest.Tokens*weightShare > load.total {
			findings = append(findings, weightLargest(tool, load))
		}
	}
	return findings
}

// startLoad adds up the user files a session of tool starts with, counting a
// file reached by two names once.
func startLoad(r Report, tool Tool) userLoad {
	var load userLoad
	seen := map[string]bool{}
	for _, file := range r.Files {
		key := file.ResolvedPath()
		if file.RepoID != "" || !file.LoadedAtStart(tool) || key == "" || seen[key] {
			continue
		}
		seen[key] = true
		load.total += file.Tokens
		if file.Tokens > load.largest.Tokens {
			load.largest = file
		}
	}
	return load
}

func weightTotal(tool Tool, load userLoad) Finding {
	return Finding{
		ID:     findingID(KindWeight, weightTotalKey, string(tool)),
		Kind:   KindWeight,
		FileID: load.largest.ID,
		Text: fmt.Sprintf(weightTotalText,
			grouped(load.total), toolNames[tool], grouped(weightBudgetTokens)),
	}
}

func weightLargest(tool Tool, load userLoad) Finding {
	return Finding{
		ID:     findingID(KindWeight, weightLargestKey, string(tool), load.largest.ID),
		Kind:   KindWeight,
		FileID: load.largest.ID,
		Text: fmt.Sprintf(weightLargestText,
			grouped(load.largest.Tokens), grouped(load.total), toolNames[tool]),
	}
}

// grouped writes a count, which is not negative, with a comma between
// thousands.
func grouped(n int) string {
	digits := strconv.Itoa(n)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	return digits
}
