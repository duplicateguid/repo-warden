package github

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestSummarizeChecks(t *testing.T) {
	tests := []struct {
		name string
		raw  json.RawMessage
		want string
	}{
		{"nil", nil, ""},
		{"null", json.RawMessage(`null`), ""},
		{"empty_array", json.RawMessage(`[]`), ""},
		{"invalid_json", json.RawMessage(`{bad`), ""},
		{"all_pass", json.RawMessage(`[{"status":"COMPLETED","conclusion":"SUCCESS"}]`), "pass"},
		{"all_pass_multiple", json.RawMessage(`[{"status":"COMPLETED","conclusion":"SUCCESS"},{"status":"COMPLETED","conclusion":"NEUTRAL"}]`), "pass"},
		{"has_failure", json.RawMessage(`[{"status":"COMPLETED","conclusion":"SUCCESS"},{"status":"COMPLETED","conclusion":"FAILURE"}]`), "fail"},
		{"has_pending", json.RawMessage(`[{"status":"IN_PROGRESS","conclusion":""},{"status":"COMPLETED","conclusion":"SUCCESS"}]`), "pending"},
		{"failure_and_pending", json.RawMessage(`[{"status":"IN_PROGRESS","conclusion":""},{"status":"COMPLETED","conclusion":"FAILURE"}]`), "fail"},
		{"skipped_is_pass", json.RawMessage(`[{"status":"COMPLETED","conclusion":"SKIPPED"}]`), "pass"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := summarizeChecks(tt.raw)
			if got != tt.want {
				t.Errorf("summarizeChecks(%s) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestParsePROutput(t *testing.T) {
	validJSON := `{
		"number": 42,
		"title": "feat: add feature",
		"state": "OPEN",
		"url": "https://github.com/org/repo/pull/42",
		"reviewDecision": "APPROVED",
		"headRefName": "feature-branch",
		"statusCheckRollup": [{"status":"COMPLETED","conclusion":"SUCCESS"}],
		"isDraft": false,
		"createdAt": "2026-03-30T10:00:00Z",
		"additions": 42,
		"deletions": 18,
		"baseRefName": "main"
	}`

	validJSONNoChecks := `{
		"number": 10,
		"title": "fix: bug",
		"state": "OPEN",
		"url": "https://github.com/org/repo/pull/10",
		"reviewDecision": "",
		"headRefName": "fix-branch",
		"statusCheckRollup": null,
		"isDraft": true,
		"createdAt": "2026-03-28T15:30:00Z",
		"additions": 5,
		"deletions": 3,
		"baseRefName": "develop"
	}`

	closedJSON := `{
		"number": 20,
		"title": "feat: old feature",
		"state": "CLOSED",
		"url": "https://github.com/org/repo/pull/20",
		"reviewDecision": "",
		"headRefName": "old-branch",
		"statusCheckRollup": null,
		"isDraft": false,
		"createdAt": "2026-03-25T12:00:00Z",
		"additions": 10,
		"deletions": 2,
		"baseRefName": "main"
	}`

	mergedJSON := `{
		"number": 30,
		"title": "fix: merged fix",
		"state": "MERGED",
		"url": "https://github.com/org/repo/pull/30",
		"reviewDecision": "APPROVED",
		"headRefName": "merged-branch",
		"statusCheckRollup": [{"status":"COMPLETED","conclusion":"SUCCESS"}],
		"isDraft": false,
		"createdAt": "2026-03-26T09:00:00Z",
		"additions": 7,
		"deletions": 1,
		"baseRefName": "main"
	}`

	tests := []struct {
		name          string
		output        string
		execErr       error
		wantNil       bool
		wantErr       bool
		wantNumber    int
		wantTitle     string
		wantState     string
		wantURL       string
		wantReview    string
		wantBranch    string
		wantCheck     string
		wantDraft     bool
		wantCreated   string
		wantAdditions int
		wantDeletions int
		wantBase      string
	}{
		{
			name:    "no_pr_found",
			output:  "no pull requests found for branch feature",
			execErr: errors.New("exit status 1"),
			wantNil: true,
		},
		{
			name:    "could_not_resolve",
			output:  "Could not resolve to a Repository",
			execErr: errors.New("exit status 1"),
			wantNil: true,
		},
		{
			name:    "other_exec_error",
			output:  "some error",
			execErr: errors.New("exit status 1"),
			wantErr: true,
		},
		{
			name:    "invalid_json",
			output:  "not json",
			wantErr: true,
		},
		{
			name:          "valid_pr_with_checks",
			output:        validJSON,
			wantNumber:    42,
			wantTitle:     "feat: add feature",
			wantState:     "OPEN",
			wantURL:       "https://github.com/org/repo/pull/42",
			wantReview:    "APPROVED",
			wantBranch:    "feature-branch",
			wantCheck:     "pass",
			wantDraft:     false,
			wantCreated:   "2026-03-30T10:00:00Z",
			wantAdditions: 42,
			wantDeletions: 18,
			wantBase:      "main",
		},
		{
			name:          "valid_pr_no_checks",
			output:        validJSONNoChecks,
			wantNumber:    10,
			wantTitle:     "fix: bug",
			wantState:     "OPEN",
			wantURL:       "https://github.com/org/repo/pull/10",
			wantReview:    "",
			wantBranch:    "fix-branch",
			wantCheck:     "",
			wantDraft:     true,
			wantCreated:   "2026-03-28T15:30:00Z",
			wantAdditions: 5,
			wantDeletions: 3,
			wantBase:      "develop",
		},
		{
			name:    "closed_pr_returns_nil",
			output:  closedJSON,
			wantNil: true,
		},
		{
			name:    "merged_pr_returns_nil",
			output:  mergedJSON,
			wantNil: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parsePROutput(tt.output, tt.execErr)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.wantNil {
				if got != nil {
					t.Fatalf("expected nil, got %+v", got)
				}
				return
			}
			if got == nil {
				t.Fatal("expected non-nil PRInfo")
			}
			if got.Number != tt.wantNumber {
				t.Errorf("Number = %d, want %d", got.Number, tt.wantNumber)
			}
			if got.Title != tt.wantTitle {
				t.Errorf("Title = %q, want %q", got.Title, tt.wantTitle)
			}
			if got.State != tt.wantState {
				t.Errorf("State = %q, want %q", got.State, tt.wantState)
			}
			if got.URL != tt.wantURL {
				t.Errorf("URL = %q, want %q", got.URL, tt.wantURL)
			}
			if got.ReviewDecision != tt.wantReview {
				t.Errorf("ReviewDecision = %q, want %q", got.ReviewDecision, tt.wantReview)
			}
			if got.HeadBranch != tt.wantBranch {
				t.Errorf("HeadBranch = %q, want %q", got.HeadBranch, tt.wantBranch)
			}
			if got.CheckStatus != tt.wantCheck {
				t.Errorf("CheckStatus = %q, want %q", got.CheckStatus, tt.wantCheck)
			}
			if got.IsDraft != tt.wantDraft {
				t.Errorf("IsDraft = %v, want %v", got.IsDraft, tt.wantDraft)
			}
			if got.CreatedAt != tt.wantCreated {
				t.Errorf("CreatedAt = %q, want %q", got.CreatedAt, tt.wantCreated)
			}
			if got.Additions != tt.wantAdditions {
				t.Errorf("Additions = %d, want %d", got.Additions, tt.wantAdditions)
			}
			if got.Deletions != tt.wantDeletions {
				t.Errorf("Deletions = %d, want %d", got.Deletions, tt.wantDeletions)
			}
			if got.BaseBranch != tt.wantBase {
				t.Errorf("BaseBranch = %q, want %q", got.BaseBranch, tt.wantBase)
			}
		})
	}
}

func TestParsePROutputErrorMessage(t *testing.T) {
	_, err := parsePROutput("some error", errors.New("exit status 1"))
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "gh pr view") {
		t.Errorf("error should mention 'gh pr view', got: %v", err)
	}
	if !strings.Contains(err.Error(), "some error") {
		t.Errorf("error should contain output, got: %v", err)
	}
}

func TestGetPRForBranch(t *testing.T) {
	t.Run("nonexistent_binary", func(t *testing.T) {
		pr, err := GetPRForBranch(context.Background(), ".", "main", "/nonexistent/gh", nil)
		if err == nil {
			t.Error("expected error for nonexistent binary")
		}
		if pr != nil {
			t.Error("expected nil PR")
		}
	})
	t.Run("with_env", func(t *testing.T) {
		pr, err := GetPRForBranch(context.Background(), ".", "main", "/nonexistent/gh", []string{"GH_TOKEN=fake"})
		if err == nil {
			t.Error("expected error for nonexistent binary")
		}
		if pr != nil {
			t.Error("expected nil PR")
		}
	})
}

func TestSearchPRInfoInfo(t *testing.T) {
	t.Parallel()
	want := PRInfo{
		Number: 1, Title: "title", State: "OPEN", URL: "url", ReviewDecision: "APPROVED", CheckStatus: "pass",
		HeadBranch: "head", IsDraft: true, CreatedAt: "then", Additions: 2, Deletions: 3, BaseBranch: "base",
	}
	searched := SearchPRInfo{
		Number: 1, Title: "title", State: "OPEN", URL: "url", ReviewDecision: "APPROVED", CheckStatus: "pass",
		HeadBranch: "head", IsDraft: true, CreatedAt: "then", Additions: 2, Deletions: 3, BaseBranch: "base",
		RepoFullName: "test/repo", Author: "someone",
	}
	if got := searched.Info(); got != want {
		t.Errorf("Info() = %+v, want %+v", got, want)
	}
}
