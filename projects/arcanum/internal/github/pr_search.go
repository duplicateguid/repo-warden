package github

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

// SearchPRInfo extends PRInfo with cross-repo metadata.
type SearchPRInfo struct {
	Number         int      `json:"number"`
	Title          string   `json:"title"`
	State          string   `json:"state"`
	URL            string   `json:"url"`
	ReviewDecision string   `json:"reviewDecision"`
	CheckStatus    string   `json:"checkStatus"`
	HeadBranch     string   `json:"headBranch"`
	IsDraft        bool     `json:"isDraft"`
	CreatedAt      string   `json:"createdAt"`
	Additions      int      `json:"additions"`
	Deletions      int      `json:"deletions"`
	BaseBranch     string   `json:"baseBranch"`
	RepoFullName   string   `json:"repoFullName"`
	Author         string   `json:"author"`
	Labels         []string `json:"labels"`
	Role           string   `json:"role"` // "reviewer", "assignee", or "author"
	BodySnippet    string   `json:"bodySnippet"`
	// IsCrossRepository and ViewerDidAuthor tell which local branches the pull
	// request can belong to. They are not part of the API.
	IsCrossRepository bool `json:"-"`
	ViewerDidAuthor   bool `json:"-"`
}

// SearchRole defines the relationship between the user and the PR.
type SearchRole string

const (
	RoleReviewer SearchRole = "reviewer"
	RoleAssignee SearchRole = "assignee"
	RoleAuthor   SearchRole = "author"
)

// graphQL query template for searching PRs. The %s placeholder is the search qualifier.
const graphQLQuery = `{
  search(query: "is:pr is:open %s", type: ISSUE, first: 100) {
    nodes {
      ... on PullRequest {
        number
        title
        url
        state
        reviewDecision
        headRefName
        isDraft
        createdAt
        additions
        deletions
        baseRefName
        isCrossRepository
        viewerDidAuthor
        bodyText
        repository { nameWithOwner }
        author { login }
        labels(first: 10) { nodes { name } }
        commits(last: 1) {
          nodes {
            commit {
              statusCheckRollup {
                contexts(first: 50) {
                  nodes {
                    ... on CheckRun { status conclusion }
                    ... on StatusContext { state }
                  }
                }
              }
            }
          }
        }
      }
    }
  }
}`

// graphQL response types
type gqlSearch struct {
	Nodes []gqlPRNode `json:"nodes"`
}

type gqlStatusCheckRollup struct {
	Contexts gqlContexts `json:"contexts"`
}

type gqlContexts struct {
	Nodes []gqlCheckContext `json:"nodes"`
}

type gqlResponse struct {
	Data struct {
		Search gqlSearch `json:"search"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

type gqlPRNode struct {
	Number         int    `json:"number"`
	Title          string `json:"title"`
	URL            string `json:"url"`
	State          string `json:"state"`
	ReviewDecision string `json:"reviewDecision"`
	HeadRefName    string `json:"headRefName"`
	IsDraft        bool   `json:"isDraft"`
	CreatedAt      string `json:"createdAt"`
	Additions      int    `json:"additions"`
	Deletions      int    `json:"deletions"`
	BaseRefName    string `json:"baseRefName"`
	BodyText       string `json:"bodyText"`

	IsCrossRepository bool `json:"isCrossRepository"`
	ViewerDidAuthor   bool `json:"viewerDidAuthor"`

	Repository struct {
		NameWithOwner string `json:"nameWithOwner"`
	} `json:"repository"`
	Author struct {
		Login string `json:"login"`
	} `json:"author"`
	Labels struct {
		Nodes []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	} `json:"labels"`
	Commits struct {
		Nodes []struct {
			Commit struct {
				StatusCheckRollup *gqlStatusCheckRollup `json:"statusCheckRollup"`
			} `json:"commit"`
		} `json:"nodes"`
	} `json:"commits"`
}

type gqlCheckContext struct {
	// CheckRun fields
	Status     string `json:"status,omitempty"`
	Conclusion string `json:"conclusion,omitempty"`
	// StatusContext field
	State string `json:"state,omitempty"`
}

// SearchAssignedPRs fetches all open PRs where the user is reviewer, assignee, or author.
// It runs three parallel GraphQL queries and deduplicates results by URL.
func SearchAssignedPRs(ctx context.Context, ghPath string, env []string) ([]SearchPRInfo, error) {
	roles := []SearchRole{RoleReviewer, RoleAssignee, RoleAuthor}

	type result struct {
		prs []SearchPRInfo
		err error
	}

	results := make([]result, len(roles))
	var wg sync.WaitGroup

	for i, role := range roles {
		wg.Add(1)
		go func(idx int, r SearchRole) {
			defer wg.Done()
			prs, err := searchPRsByRole(ctx, ghPath, env, r)
			results[idx] = result{prs: prs, err: err}
		}(i, role)
	}
	wg.Wait()

	// Collect errors — partial results are acceptable.
	errs := make([]error, 0, len(results))
	for _, r := range results {
		if r.err != nil {
			errs = append(errs, r.err)
		}
	}

	// Deduplicate by URL, preserving first-seen role priority (reviewer > assignee > author).
	totalPRs := 0
	for _, r := range results {
		totalPRs += len(r.prs)
	}
	seen := make(map[string]struct{}, totalPRs)
	merged := make([]SearchPRInfo, 0, totalPRs)
	for _, r := range results {
		for _, pr := range r.prs {
			_, exists := seen[pr.URL]
			if !exists {
				seen[pr.URL] = struct{}{}
				merged = append(merged, pr)
			}
		}
	}

	if len(merged) == 0 && len(errs) > 0 {
		return nil, allSearchesFailed{causes: errs}
	}

	return merged, nil
}

// allSearchesFailed reports that no role's search produced anything, carrying
// every underlying failure rather than a rendering of them.
//
// It is a type rather than a fmt.Errorf over strings.Join because the join was
// destroying exactly the information the chokepoint takes trouble to preserve.
// runGH wraps ctx.Err() so a caller can tell a deadline from a refusal — that is
// the whole reason it wraps rather than reporting "signal: killed" — and
// flattening the three role errors into one string threw the wrapping away one
// frame later. The daemon's PR pane then rendered a timed-out search as a
// GitHub failure, sending a reader to check their token over a slow network.
//
// Unwrap returning a slice is what makes errors.Is walk all three causes, so a
// deadline on any one of them is visible to the caller.
type allSearchesFailed struct {
	causes []error
}

func (e allSearchesFailed) Error() string {
	parts := make([]string, 0, len(e.causes))
	for _, cause := range e.causes {
		parts = append(parts, cause.Error())
	}
	return "all PR searches failed: " + strings.Join(parts, "; ")
}

func (e allSearchesFailed) Unwrap() []error { return e.causes }

func searchPRsByRole(ctx context.Context, ghPath string, env []string, role SearchRole) ([]SearchPRInfo, error) {
	qualifier := roleToQualifier(role)
	query := fmt.Sprintf(graphQLQuery, qualifier)

	out, err := runGH(ctx, ghPath, env, "api", "graphql", "-f", "query="+query)
	if err != nil {
		return nil, fmt.Errorf("searching PRs as %s: %w", role, err)
	}

	return parseGraphQLResponse(string(out), role)
}

func roleToQualifier(role SearchRole) string {
	switch role {
	case RoleReviewer:
		return "review-requested:@me"
	case RoleAssignee:
		return "assignee:@me"
	case RoleAuthor:
		return "author:@me"
	default:
		return "review-requested:@me"
	}
}

func parseGraphQLResponse(output string, role SearchRole) ([]SearchPRInfo, error) {
	outStr := strings.TrimSpace(output)
	if outStr == "" {
		return nil, nil
	}

	var resp gqlResponse
	if err := json.Unmarshal([]byte(outStr), &resp); err != nil {
		return nil, fmt.Errorf("parsing graphql response: %w", err)
	}

	if len(resp.Errors) > 0 {
		msgs := make([]string, 0, len(resp.Errors))
		for _, e := range resp.Errors {
			msgs = append(msgs, e.Message)
		}
		return nil, fmt.Errorf("graphql errors: %s", strings.Join(msgs, "; "))
	}

	prs := make([]SearchPRInfo, 0, len(resp.Data.Search.Nodes))
	for _, node := range resp.Data.Search.Nodes {
		if node.URL == "" {
			continue // skip empty nodes
		}

		labels := make([]string, 0, len(node.Labels.Nodes))
		for _, l := range node.Labels.Nodes {
			labels = append(labels, l.Name)
		}

		prs = append(prs, SearchPRInfo{
			Number:         node.Number,
			Title:          node.Title,
			State:          node.State,
			URL:            node.URL,
			ReviewDecision: node.ReviewDecision,
			CheckStatus:    summarizeGQLChecks(node),
			HeadBranch:     node.HeadRefName,
			IsDraft:        node.IsDraft,
			CreatedAt:      node.CreatedAt,
			Additions:      node.Additions,
			Deletions:      node.Deletions,
			BaseBranch:     node.BaseRefName,
			RepoFullName:   node.Repository.NameWithOwner,
			Author:         node.Author.Login,
			Labels:         labels,
			Role:           string(role),
			BodySnippet:    truncateBody(node.BodyText, 200),

			IsCrossRepository: node.IsCrossRepository,
			ViewerDidAuthor:   node.ViewerDidAuthor,
		})
	}

	return prs, nil
}

func summarizeGQLChecks(node gqlPRNode) string {
	contexts := gqlCheckContexts(node)
	if len(contexts) == 0 {
		return ""
	}
	return summarizeGQLCheckContexts(contexts)
}

func gqlCheckContexts(node gqlPRNode) []gqlCheckContext {
	if len(node.Commits.Nodes) == 0 {
		return nil
	}
	commit := node.Commits.Nodes[0].Commit
	if commit.StatusCheckRollup == nil {
		return nil
	}
	return commit.StatusCheckRollup.Contexts.Nodes
}

func summarizeGQLCheckContexts(contexts []gqlCheckContext) string {
	hasFailure := false
	hasPending := false
	for _, ctx := range contexts {
		switch gqlCheckContextState(ctx) {
		case gqlCheckFailure:
			hasFailure = true
		case gqlCheckPending:
			hasPending = true
		case gqlCheckPass, gqlCheckUnknown:
			// No aggregate status change.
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

type gqlCheckState int

const (
	gqlCheckUnknown gqlCheckState = iota
	gqlCheckPass
	gqlCheckPending
	gqlCheckFailure
)

func gqlCheckContextState(ctx gqlCheckContext) gqlCheckState {
	if ctx.Status != "" {
		return gqlCheckRunState(ctx)
	}
	if ctx.State != "" {
		return gqlStatusContextState(ctx.State)
	}
	return gqlCheckUnknown
}

func gqlCheckRunState(ctx gqlCheckContext) gqlCheckState {
	if ctx.Status != "COMPLETED" {
		return gqlCheckPending
	}
	switch ctx.Conclusion {
	case "SUCCESS", "NEUTRAL", "SKIPPED":
		return gqlCheckPass
	default:
		return gqlCheckFailure
	}
}

func gqlStatusContextState(state string) gqlCheckState {
	switch state {
	case "SUCCESS":
		return gqlCheckPass
	case "PENDING":
		return gqlCheckPending
	default:
		return gqlCheckFailure
	}
}

// truncateBody returns the first maxLen characters of body, appending "…" if truncated.
func truncateBody(body string, maxLen int) string {
	// Collapse newlines to spaces for a single-line snippet.
	snippet := strings.ReplaceAll(body, "\n", " ")
	snippet = strings.ReplaceAll(snippet, "\r", "")
	// Collapse multiple spaces.
	for strings.Contains(snippet, "  ") {
		snippet = strings.ReplaceAll(snippet, "  ", " ")
	}
	snippet = strings.TrimSpace(snippet)
	if len(snippet) <= maxLen {
		return snippet
	}
	return snippet[:maxLen] + "…"
}

// BulkApprove approves multiple PRs. Returns a map of PR key → error (nil on success).
func BulkApprove(ctx context.Context, ghPath string, env []string, prs []BulkPRTarget) map[string]error {
	return bulkExec(ghPath, env, prs, func(ghPath string, env []string, target BulkPRTarget) error {
		_, err := runGH(ctx, ghPath, env, "pr", "review", fmt.Sprintf("%d", target.Number),
			"--approve", "-R", target.Repo)
		return err
	})
}

// BulkAutoMerge enables auto-merge (squash) on multiple PRs.
func BulkAutoMerge(ctx context.Context, ghPath string, env []string, prs []BulkPRTarget) map[string]error {
	return bulkExec(ghPath, env, prs, func(ghPath string, env []string, target BulkPRTarget) error {
		_, err := runGH(ctx, ghPath, env, "pr", "merge", fmt.Sprintf("%d", target.Number),
			"--auto", "--squash", "-R", target.Repo)
		return err
	})
}

// BulkPRTarget identifies a single PR for bulk operations.
type BulkPRTarget struct {
	Number int    `json:"number"`
	Repo   string `json:"repo"` // owner/name format
}

func bulkExec(ghPath string, env []string, prs []BulkPRTarget, fn func(string, []string, BulkPRTarget) error) map[string]error {
	results := make(map[string]error, len(prs))
	var mu sync.Mutex
	var wg sync.WaitGroup

	for _, pr := range prs {
		wg.Add(1)
		go func(target BulkPRTarget) {
			defer wg.Done()
			err := fn(ghPath, env, target)
			key := fmt.Sprintf("%s#%d", target.Repo, target.Number)
			mu.Lock()
			results[key] = err
			mu.Unlock()
		}(pr)
	}
	wg.Wait()

	return results
}
