package github

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// writeFakeGH writes a gh stub for this file's tests.
//
// It goes through writeGHStub rather than calling os.WriteFile itself, which it
// used to. Two things came for free with the shared writer and were silently
// absent here: the Windows skip — these are POSIX shell scripts, and on Windows
// they fail with an exec error that reads as a bug in the code under test — and
// the ETXTBSY warm-up, without which a stub written while another goroutine is
// forking is intermittently unrunnable. Both are argued at length in
// ghstub_test.go; the point is that a second way to write a stub is a second
// place for those to be missing.
func writeFakeGH(t *testing.T, script string) string {
	t.Helper()
	return writeGHStub(t, script)
}

func TestParseGraphQLResponse(t *testing.T) {
	tests := []struct {
		name    string
		output  string
		role    SearchRole
		want    []SearchPRInfo
		wantErr bool
	}{
		{
			name: "valid_multiple_prs",
			role: RoleReviewer,
			output: `{
				"data": {
					"search": {
						"nodes": [
							{
								"number": 1,
								"title": "Add feature",
								"state": "OPEN",
								"url": "https://github.com/acme/api/pull/1",
								"reviewDecision": "APPROVED",
								"headRefName": "feature/add",
								"isDraft": false,
								"createdAt": "2026-01-01T00:00:00Z",
								"additions": 12,
								"deletions": 3,
								"baseRefName": "main",
								"repository": {"nameWithOwner": "acme/api"},
								"author": {"login": "alice"},
								"labels": {"nodes": [{"name": "bug"}, {"name": "urgent"}]},
								"commits": {"nodes": [{"commit": {"statusCheckRollup": {"contexts": {"nodes": [{"status": "COMPLETED", "conclusion": "SUCCESS"}]}}}}]}
							},
							{
								"number": 2,
								"title": "Fix bug",
								"state": "OPEN",
								"url": "https://github.com/acme/web/pull/2",
								"reviewDecision": "REVIEW_REQUIRED",
								"headRefName": "fix/bug",
								"isDraft": true,
								"createdAt": "2026-01-02T00:00:00Z",
								"additions": 5,
								"deletions": 1,
								"baseRefName": "release",
								"repository": {"nameWithOwner": "acme/web"},
								"author": {"login": "bob"},
								"labels": {"nodes": [{"name": "frontend"}]},
								"commits": {"nodes": [{"commit": {"statusCheckRollup": {"contexts": {"nodes": [{"status": "COMPLETED", "conclusion": "FAILURE"}]}}}}]}
							},
							{
								"number": 3,
								"title": "Refactor",
								"state": "OPEN",
								"url": "https://github.com/acme/worker/pull/3",
								"reviewDecision": "",
								"headRefName": "refactor/work",
								"isDraft": false,
								"createdAt": "2026-01-03T00:00:00Z",
								"additions": 20,
								"deletions": 10,
								"baseRefName": "main",
								"repository": {"nameWithOwner": "acme/worker"},
								"author": {"login": "carol"},
								"labels": {"nodes": []},
								"commits": {"nodes": [{"commit": {"statusCheckRollup": {"contexts": {"nodes": [{"status": "IN_PROGRESS", "conclusion": ""}]}}}}]}
							}
						]
					}
				}
			}`,
			want: []SearchPRInfo{
				{
					Number: 1, Title: "Add feature", State: "OPEN",
					URL: "https://github.com/acme/api/pull/1", ReviewDecision: "APPROVED",
					CheckStatus: "pass", HeadBranch: "feature/add", IsDraft: false,
					CreatedAt: "2026-01-01T00:00:00Z", Additions: 12, Deletions: 3,
					BaseBranch: "main", RepoFullName: "acme/api", Author: "alice",
					Labels: []string{"bug", "urgent"}, Role: "reviewer",
				},
				{
					Number: 2, Title: "Fix bug", State: "OPEN",
					URL: "https://github.com/acme/web/pull/2", ReviewDecision: "REVIEW_REQUIRED",
					CheckStatus: "fail", HeadBranch: "fix/bug", IsDraft: true,
					CreatedAt: "2026-01-02T00:00:00Z", Additions: 5, Deletions: 1,
					BaseBranch: "release", RepoFullName: "acme/web", Author: "bob",
					Labels: []string{"frontend"}, Role: "reviewer",
				},
				{
					Number: 3, Title: "Refactor", State: "OPEN",
					URL: "https://github.com/acme/worker/pull/3", ReviewDecision: "",
					CheckStatus: "pending", HeadBranch: "refactor/work", IsDraft: false,
					CreatedAt: "2026-01-03T00:00:00Z", Additions: 20, Deletions: 10,
					BaseBranch: "main", RepoFullName: "acme/worker", Author: "carol",
					Labels: []string{}, Role: "reviewer",
				},
			},
		},
		{name: "empty_output", output: "", role: RoleAssignee, want: nil},
		{name: "empty_nodes", output: `{"data":{"search":{"nodes":[]}}}`, role: RoleAuthor, want: []SearchPRInfo{}},
		{name: "invalid_json", output: `{"data":`, role: RoleReviewer, wantErr: true},
		{
			name:    "graphql_errors",
			output:  `{"data":{"search":{"nodes":[]}},"errors":[{"message":"rate limited"}]}`,
			role:    RoleReviewer,
			wantErr: true,
		},
		{
			name: "skips_empty_url_nodes",
			role: RoleReviewer,
			output: `{"data":{"search":{"nodes":[
				{"number":0,"title":"","url":"","state":"","reviewDecision":"","headRefName":"","isDraft":false,"createdAt":"","additions":0,"deletions":0,"baseRefName":"","repository":{"nameWithOwner":""},"author":{"login":""},"labels":{"nodes":[]},"commits":{"nodes":[]}},
				{"number":5,"title":"Real PR","url":"https://github.com/acme/api/pull/5","state":"OPEN","reviewDecision":"","headRefName":"main","isDraft":false,"createdAt":"2026-01-01T00:00:00Z","additions":1,"deletions":0,"baseRefName":"main","repository":{"nameWithOwner":"acme/api"},"author":{"login":"dev"},"labels":{"nodes":[]},"commits":{"nodes":[]}}
			]}}}`,
			want: []SearchPRInfo{
				{
					Number: 5, Title: "Real PR", State: "OPEN",
					URL: "https://github.com/acme/api/pull/5", ReviewDecision: "",
					CheckStatus: "", HeadBranch: "main", IsDraft: false,
					CreatedAt: "2026-01-01T00:00:00Z", Additions: 1, Deletions: 0,
					BaseBranch: "main", RepoFullName: "acme/api", Author: "dev",
					Labels: []string{}, Role: "reviewer",
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseGraphQLResponse(tt.output, tt.role)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("parseGraphQLResponse() =\n%#v\nwant:\n%#v", got, tt.want)
			}
		})
	}
}

func TestRoleToQualifier(t *testing.T) {
	tests := []struct {
		name string
		role SearchRole
		want string
	}{
		{name: "reviewer", role: RoleReviewer, want: "review-requested:@me"},
		{name: "assignee", role: RoleAssignee, want: "assignee:@me"},
		{name: "author", role: RoleAuthor, want: "author:@me"},
		{name: "default", role: SearchRole("unknown"), want: "review-requested:@me"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := roleToQualifier(tt.role); got != tt.want {
				t.Fatalf("roleToQualifier(%q) = %q, want %q", tt.role, got, tt.want)
			}
		})
	}
}

func TestSearchAssignedPRs_DeduplicatesByURL(t *testing.T) {
	// Fake gh that responds to "api graphql" with role-specific results based on the query content
	fakeGH := writeFakeGH(t, `#!/bin/sh
QUERY="$4"
if echo "$QUERY" | grep -q "review-requested"; then
  cat <<'EOF'
{"data":{"search":{"nodes":[{"number":11,"title":"Reviewer PR","url":"https://github.com/acme/api/pull/11","state":"OPEN","reviewDecision":"","headRefName":"reviewer-branch","isDraft":false,"createdAt":"2026-01-10T00:00:00Z","additions":1,"deletions":1,"baseRefName":"main","repository":{"nameWithOwner":"acme/api"},"author":{"login":"alice"},"labels":{"nodes":[{"name":"review"}]},"commits":{"nodes":[]}}]}}}
EOF
elif echo "$QUERY" | grep -q "assignee"; then
  cat <<'EOF'
{"data":{"search":{"nodes":[{"number":11,"title":"Duplicate PR","url":"https://github.com/acme/api/pull/11","state":"OPEN","reviewDecision":"","headRefName":"assignee-branch","isDraft":false,"createdAt":"2026-01-10T00:00:00Z","additions":1,"deletions":1,"baseRefName":"main","repository":{"nameWithOwner":"acme/api"},"author":{"login":"alice"},"labels":{"nodes":[{"name":"duplicate"}]},"commits":{"nodes":[]}},{"number":12,"title":"Assignee PR","url":"https://github.com/acme/web/pull/12","state":"OPEN","reviewDecision":"","headRefName":"assignee-only","isDraft":false,"createdAt":"2026-01-11T00:00:00Z","additions":4,"deletions":2,"baseRefName":"main","repository":{"nameWithOwner":"acme/web"},"author":{"login":"bob"},"labels":{"nodes":[]},"commits":{"nodes":[]}}]}}}
EOF
elif echo "$QUERY" | grep -q "author"; then
  echo '{"data":{"search":{"nodes":[]}}}'
fi
`)

	got, err := SearchAssignedPRs(context.Background(), fakeGH, nil)
	if err != nil {
		t.Fatalf("SearchAssignedPRs(context.Background(), ) error = %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(SearchAssignedPRs(context.Background(), )) = %d, want 2", len(got))
	}
	if got[0].URL != "https://github.com/acme/api/pull/11" {
		t.Fatalf("first PR URL = %q, want reviewer result", got[0].URL)
	}
	if got[0].Role != string(RoleReviewer) {
		t.Fatalf("first PR role = %q, want %q", got[0].Role, RoleReviewer)
	}
	if got[0].Labels[0] != "review" {
		t.Fatalf("first PR labels = %#v, want reviewer labels preserved", got[0].Labels)
	}
	if got[1].URL != "https://github.com/acme/web/pull/12" {
		t.Fatalf("second PR URL = %q, want assignee-only result", got[1].URL)
	}
	if got[1].Role != string(RoleAssignee) {
		t.Fatalf("second PR role = %q, want %q", got[1].Role, RoleAssignee)
	}
}

func TestSummarizeGQLChecks(t *testing.T) {
	tests := []struct {
		name string
		node gqlPRNode
		want string
	}{
		{name: "no_commits", node: gqlPRNode{}, want: ""},
		{
			name: "nil_rollup",
			node: buildRollupNode(nil),
			want: "",
		},
		{
			name: "all_pass",
			node: buildCheckNode([]gqlCheckContext{
				{Status: "COMPLETED", Conclusion: "SUCCESS"},
				{Status: "COMPLETED", Conclusion: "NEUTRAL"},
				{Status: "COMPLETED", Conclusion: "SKIPPED"},
			}),
			want: "pass",
		},
		{
			name: "has_failure",
			node: buildCheckNode([]gqlCheckContext{
				{Status: "COMPLETED", Conclusion: "SUCCESS"},
				{Status: "COMPLETED", Conclusion: "FAILURE"},
			}),
			want: "fail",
		},
		{
			name: "has_pending",
			node: buildCheckNode([]gqlCheckContext{
				{Status: "COMPLETED", Conclusion: "SUCCESS"},
				{Status: "IN_PROGRESS", Conclusion: ""},
			}),
			want: "pending",
		},
		{
			name: "status_context_success",
			node: buildCheckNode([]gqlCheckContext{
				{State: "SUCCESS"},
			}),
			want: "pass",
		},
		{
			name: "status_context_pending",
			node: buildCheckNode([]gqlCheckContext{
				{State: "PENDING"},
			}),
			want: "pending",
		},
		{
			name: "status_context_failure",
			node: buildCheckNode([]gqlCheckContext{
				{State: "FAILURE"},
			}),
			want: "fail",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := summarizeGQLChecks(tt.node); got != tt.want {
				t.Fatalf("summarizeGQLChecks() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGQLCheckContextState(t *testing.T) {
	tests := []struct {
		name string
		ctx  gqlCheckContext
		want gqlCheckState
	}{
		{name: "empty", ctx: gqlCheckContext{}, want: gqlCheckUnknown},
		{name: "check_run_success", ctx: gqlCheckContext{Status: "COMPLETED", Conclusion: "SUCCESS"}, want: gqlCheckPass},
		{name: "check_run_neutral", ctx: gqlCheckContext{Status: "COMPLETED", Conclusion: "NEUTRAL"}, want: gqlCheckPass},
		{name: "check_run_skipped", ctx: gqlCheckContext{Status: "COMPLETED", Conclusion: "SKIPPED"}, want: gqlCheckPass},
		{name: "check_run_pending", ctx: gqlCheckContext{Status: "IN_PROGRESS"}, want: gqlCheckPending},
		{name: "check_run_failure", ctx: gqlCheckContext{Status: "COMPLETED", Conclusion: "FAILURE"}, want: gqlCheckFailure},
		{name: "status_context_success", ctx: gqlCheckContext{State: "SUCCESS"}, want: gqlCheckPass},
		{name: "status_context_pending", ctx: gqlCheckContext{State: "PENDING"}, want: gqlCheckPending},
		{name: "status_context_failure", ctx: gqlCheckContext{State: "FAILURE"}, want: gqlCheckFailure},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := gqlCheckContextState(tt.ctx); got != tt.want {
				t.Fatalf("gqlCheckContextState() = %v, want %v", got, tt.want)
			}
		})
	}
}

func buildCheckNode(checks []gqlCheckContext) gqlPRNode {
	return buildRollupNode(&gqlStatusCheckRollup{Contexts: gqlContexts{Nodes: checks}})
}

func buildRollupNode(rollup *gqlStatusCheckRollup) gqlPRNode {
	return gqlPRNode{Commits: struct {
		Nodes []struct {
			Commit struct {
				StatusCheckRollup *gqlStatusCheckRollup `json:"statusCheckRollup"`
			} `json:"commit"`
		} `json:"nodes"`
	}{Nodes: []struct {
		Commit struct {
			StatusCheckRollup *gqlStatusCheckRollup `json:"statusCheckRollup"`
		} `json:"commit"`
	}{{Commit: struct {
		StatusCheckRollup *gqlStatusCheckRollup `json:"statusCheckRollup"`
	}{StatusCheckRollup: rollup}}}}}
}

func TestBulkPRActions(t *testing.T) {
	tests := []struct {
		name    string
		run     func(context.Context, string, []string, []BulkPRTarget) map[string]error
		script  string
		wantErr string
	}{
		{
			name: "approve",
			run:  BulkApprove,
			script: `#!/bin/sh
if [ "$1" = "pr" ] && [ "$2" = "review" ] && [ "$3" = "2" ]; then
  echo "approve failed" >&2
  exit 1
fi
exit 0
`,
			wantErr: "approve failed",
		},
		{
			name: "auto_merge",
			run:  BulkAutoMerge,
			script: `#!/bin/sh
if [ "$1" = "pr" ] && [ "$2" = "merge" ] && [ "$3" = "2" ]; then
  echo "merge failed" >&2
  exit 1
fi
exit 0
`,
			wantErr: "merge failed",
		},
	}

	prs := []BulkPRTarget{{Number: 1, Repo: "acme/api"}, {Number: 2, Repo: "acme/api"}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fakeGH := writeFakeGH(t, tt.script)
			results := tt.run(context.Background(), fakeGH, nil, prs)
			if len(results) != len(prs) {
				t.Fatalf("len(results) = %d, want %d", len(results), len(prs))
			}
			if results["acme/api#1"] != nil {
				t.Fatalf("want success for PR 1, got %v", results["acme/api#1"])
			}
			err := results["acme/api#2"]
			if err == nil {
				t.Fatal("want error for PR 2, got nil")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tt.wantErr)
			}
		})
	}
}

// TestAllSearchesFailedKeepsBothTheWordsAndTheSentinels pins the two things the
// previous strings.Join over err.Error() could not do at once.
//
// The rendering matters because it is what a member reads in the PR pane. The
// sentinels matter because runGH takes deliberate trouble to wrap ctx.Err() —
// so a caller can tell a deadline from a GitHub refusal, which are different
// problems with different remedies — and flattening three errors into one string
// threw that away one frame after it was established. A timed-out search then
// rendered as a GitHub failure, sending a reader to check a token that was fine.
func TestAllSearchesFailedKeepsBothTheWordsAndTheSentinels(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		causes  []error
		wantMsg string
		wantIs  []error
	}{
		{
			name:    "one cause",
			causes:  []error{errors.New("gh: not authenticated")},
			wantMsg: "all PR searches failed: gh: not authenticated",
		},
		{
			name: "several causes are joined for the reader and kept for errors.Is",
			causes: []error{
				fmt.Errorf("searching PRs as reviewer: %w", context.DeadlineExceeded),
				errors.New("gh: rate limited"),
			},
			wantMsg: "all PR searches failed: searching PRs as reviewer: context deadline exceeded; gh: rate limited",
			wantIs:  []error{context.DeadlineExceeded},
		},
		{
			name:    "a cancellation stays distinguishable from a refusal",
			causes:  []error{fmt.Errorf("searching PRs as author: %w", context.Canceled)},
			wantMsg: "all PR searches failed: searching PRs as author: context canceled",
			wantIs:  []error{context.Canceled},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var err error = allSearchesFailed{causes: tc.causes}
			if err.Error() != tc.wantMsg {
				t.Fatalf("Error() = %q, want %q", err.Error(), tc.wantMsg)
			}
			for _, sentinel := range tc.wantIs {
				if !errors.Is(err, sentinel) {
					t.Fatalf("error %v is not errors.Is(%v)", err, sentinel)
				}
			}
			if errors.Is(err, errSearchSentinelNotPresent) {
				t.Fatal("errors.Is matched an error that is not among the causes")
			}
		})
	}
}

// errSearchSentinelNotPresent is a sentinel deliberately never used as a cause,
// so the negative assertion above is testing the traversal rather than a typo.
var errSearchSentinelNotPresent = errors.New("not one of the causes")

func TestParseGraphQLResponseForkFields(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		fields    string
		fork, own bool
	}{
		{name: "absent"},
		{name: "another's fork", fields: `,"isCrossRepository":true,"viewerDidAuthor":false`, fork: true},
		{name: "the viewer's fork", fields: `,"isCrossRepository":true,"viewerDidAuthor":true`, fork: true, own: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			prs, err := parseGraphQLResponse(`{"data":{"search":{"nodes":[{"url":"u"`+tc.fields+`}]}}}`, RoleAuthor)
			if err != nil || len(prs) != 1 {
				t.Fatalf("prs = %+v, err = %v", prs, err)
			}
			if prs[0].IsCrossRepository != tc.fork || prs[0].ViewerDidAuthor != tc.own {
				t.Errorf("fork %v, own %v; want %v, %v", prs[0].IsCrossRepository, prs[0].ViewerDidAuthor, tc.fork, tc.own)
			}
		})
	}
}

// The fields are only filled when the query asks for them.
func TestSearchQueryAsksForTheForkFields(t *testing.T) {
	t.Parallel()
	for _, field := range []string{"isCrossRepository", "viewerDidAuthor"} {
		if !strings.Contains(graphQLQuery, field) {
			t.Errorf("the query does not ask for %s", field)
		}
	}
}
