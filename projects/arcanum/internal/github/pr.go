package github

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// PRInfo holds the key fields from a GitHub pull request.
type PRInfo struct {
	Number         int    `json:"number"`
	Title          string `json:"title"`
	State          string `json:"state"`
	URL            string `json:"url"`
	ReviewDecision string `json:"reviewDecision"`
	CheckStatus    string `json:"checkStatus"`
	HeadBranch     string `json:"headBranch"`
	IsDraft        bool   `json:"isDraft"`
	CreatedAt      string `json:"createdAt"`
	Additions      int    `json:"additions"`
	Deletions      int    `json:"deletions"`
	BaseBranch     string `json:"baseBranch"`
}

type ghPRResponse struct {
	Number         int             `json:"number"`
	Title          string          `json:"title"`
	State          string          `json:"state"`
	URL            string          `json:"url"`
	ReviewDecision string          `json:"reviewDecision"`
	HeadRefName    string          `json:"headRefName"`
	Checks         json.RawMessage `json:"statusCheckRollup"`
	IsDraft        bool            `json:"isDraft"`
	CreatedAt      string          `json:"createdAt"`
	Additions      int             `json:"additions"`
	Deletions      int             `json:"deletions"`
	BaseRefName    string          `json:"baseRefName"`
}

type checkRun struct {
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
}

// GetPRForBranch returns PR info for the given branch, or nil if no PR exists.
// It shells out to the gh CLI. ghPath should be the full path to the gh binary.
func GetPRForBranch(ctx context.Context, repoPath, branch, ghPath string, env []string) (*PRInfo, error) {
	cmd := ghCommand(ctx, ghPath, env, "pr", "view", branch,
		"--json", "number,title,state,url,reviewDecision,statusCheckRollup,headRefName,isDraft,createdAt,additions,deletions,baseRefName")
	cmd.Dir = repoPath
	// Run directly rather than through runGH: "no PR for this branch" arrives as
	// a non-zero exit with its explanation on stderr, and parsePROutput needs
	// both halves to tell that apart from a real failure.
	out, err := cmd.CombinedOutput()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, fmt.Errorf("gh pr view %s: %w", branch, ctxErr)
	}
	// The exemption above must not also exempt this call from the chokepoint's
	// clean-exit rule. A successful gh whose credential helper is still holding
	// the pipe yields valid JSON *and* exec.ErrWaitDelay, and handing that pair
	// to parsePROutput reports a PR that was found perfectly well as an error —
	// so the branch shows "error:" where its open PR should be. See
	// discardWaitDelay for why that pair reads as success.
	return parsePROutput(string(out), discardWaitDelay(err))
}

// parsePROutput interprets the raw output from `gh pr view`.
// If execErr is non-nil and the output indicates no PR exists, it returns (nil, nil).
func parsePROutput(output string, execErr error) (*PRInfo, error) {
	outStr := strings.TrimSpace(output)
	if execErr != nil {
		if strings.Contains(outStr, "no pull requests found") || strings.Contains(outStr, "Could not resolve") {
			return nil, nil
		}
		return nil, fmt.Errorf("gh pr view: %w: %s", execErr, outStr)
	}

	var resp ghPRResponse
	if err := json.Unmarshal([]byte(outStr), &resp); err != nil {
		return nil, fmt.Errorf("parsing gh output: %w", err)
	}

	// Only surface open PRs — closed/merged ones are stale.
	if resp.State != "OPEN" {
		return nil, nil
	}

	return &PRInfo{
		Number:         resp.Number,
		Title:          resp.Title,
		State:          resp.State,
		URL:            resp.URL,
		ReviewDecision: resp.ReviewDecision,
		HeadBranch:     resp.HeadRefName,
		CheckStatus:    summarizeChecks(resp.Checks),
		IsDraft:        resp.IsDraft,
		CreatedAt:      resp.CreatedAt,
		Additions:      resp.Additions,
		Deletions:      resp.Deletions,
		BaseBranch:     resp.BaseRefName,
	}, nil
}

func summarizeChecks(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var checks []checkRun
	if json.Unmarshal(raw, &checks) != nil {
		return ""
	}
	if len(checks) == 0 {
		return ""
	}

	hasFailure := false
	hasPending := false
	for _, c := range checks {
		if c.Status != "COMPLETED" {
			hasPending = true
			continue
		}
		if c.Conclusion != "SUCCESS" && c.Conclusion != "NEUTRAL" && c.Conclusion != "SKIPPED" {
			hasFailure = true
		}
	}

	switch {
	case hasFailure:
		return "fail"
	case hasPending:
		return "pending"
	default:
		return "pass"
	}
}
