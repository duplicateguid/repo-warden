package instructions

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
)

const (
	// DefaultWeightBudgetTokens is how much user-level text a session may start
	// with, unless Options says otherwise.
	DefaultWeightBudgetTokens = 8000
	// weightShare is the part of the total, as one over it, that a single file
	// may make up before it is reported too.
	weightShare = 4

	weightTotalText   = "About %s tokens of your instructions start every %s session, over the budget of %s."
	weightLargestText = "This file is about %s of the %s tokens of your instructions that start every %s session."
	weightTotalKey    = "total"
	weightLargestKey  = "largest"
)

var toolNames = map[Tool]string{ToolClaude: "Claude", ToolCopilot: "Copilot"}

// weightTools are the tools whose load is counted, in the order of their findings.
var weightTools = []Tool{ToolClaude, ToolCopilot}

// userLoad is the user-level text that a tool's sessions start with.
type userLoad struct {
	total   int
	largest File
}

// weightRule reports, for each tool, user-level text over the budget, and then
// the largest of those files if it is over a quarter of the total. Both point
// at that file.
func weightRule(r Report) []Finding {
	budget := cmp.Or(r.WeightBudgetTokens, DefaultWeightBudgetTokens)
	var findings []Finding
	for _, tool := range weightTools {
		load := startLoad(r.Files, tool)
		if load.total <= budget {
			continue
		}
		findings = append(findings, weightTotal(tool, load, budget))
		if load.largest.Tokens*weightShare > load.total {
			findings = append(findings, weightLargest(tool, load))
		}
	}
	return findings
}

// alwaysLoadedTokens is, for each tool, the user-level text its sessions start
// with: Report.AlwaysLoadedTokens. The Weight rule counts with the same
// startLoad, so the two cannot disagree.
func alwaysLoadedTokens(files []File) map[Tool]int {
	totals := make(map[Tool]int, len(weightTools))
	for _, tool := range weightTools {
		totals[tool] = startLoad(files, tool).total
	}
	return totals
}

// startLoad adds up what the user's own files make every session of tool start
// with, counting a file reached by two names once. A file of a repository that
// they import counts too, whether or not the repository reads it itself.
func startLoad(files []File, tool Tool) userLoad {
	var load userLoad
	seen := map[string]bool{}
	for _, file := range files {
		key := file.ResolvedPath()
		if !slices.Contains(file.userStart, tool) || key == "" || seen[key] {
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

func weightTotal(tool Tool, load userLoad, budget int) Finding {
	return Finding{
		ID:     findingID(KindWeight, weightTotalKey, string(tool)),
		Kind:   KindWeight,
		Tool:   tool,
		FileID: load.largest.ID,
		Text: fmt.Sprintf(weightTotalText,
			grouped(load.total), toolNames[tool], grouped(budget)),
	}
}

func weightLargest(tool Tool, load userLoad) Finding {
	return Finding{
		ID:     findingID(KindWeight, weightLargestKey, string(tool), load.largest.ID),
		Kind:   KindWeight,
		Tool:   tool,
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
