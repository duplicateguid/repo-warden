package cmd

import (
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/refresh"
)

func TestSelectRefreshRepos(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{Repos: []config.RepoEntry{
		{Path: "/workspace/arcanum"},
		{Path: "/workspace/other"},
	}}
	tests := []struct {
		name    string
		args    []string
		want    []string
		wantErr string
	}{
		{name: "all repos", args: nil, want: []string{"/workspace/arcanum", "/workspace/other"}},
		{name: "repo by basename", args: []string{"arcanum"}, want: []string{"/workspace/arcanum"}},
		{name: "repo by path", args: []string{"/workspace/other"}, want: []string{"/workspace/other"}},
		{name: "missing repo", args: []string{"missing"}, wantErr: "not found"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := selectRefreshRepos(cfg, tc.args)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatal("selectRefreshRepos() error = nil, want error")
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("selectRefreshRepos() error = %q, want substring %q", err.Error(), tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("selectRefreshRepos() error = %v", err)
			}
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("selectRefreshRepos() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPrintRefreshHeader(t *testing.T) {
	tests := []struct {
		name   string
		dryRun bool
		want   string
	}{
		{name: "normal", dryRun: false, want: "Arcanum"},
		{name: "dry run", dryRun: true, want: "Dry run"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := captureStdout(t, func() {
				printRefreshHeader(tc.dryRun)
			})
			if !strings.Contains(out, tc.want) {
				t.Fatalf("printRefreshHeader() = %q, want substring %q", out, tc.want)
			}
		})
	}
}

func TestPrintRefreshResult(t *testing.T) {
	tests := []struct {
		name   string
		result *refresh.RepoResult
		want   []string
	}{
		{
			name:   "repo error",
			result: &refresh.RepoResult{Error: "fetch failed"},
			want:   []string{"demo", "fetch failed"},
		},
		{
			name: "branches",
			result: &refresh.RepoResult{Branches: []refresh.BranchResult{
				{Name: "main", Status: refresh.StatusUpdated, Detail: "fast-forwarded"},
				{Name: "feature", Status: refresh.StatusUpToDate, Detail: "already current"},
			}},
			want: []string{"demo", "main", "fast-forwarded", "feature", "already current"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := captureStdout(t, func() {
				printRefreshResult("demo", tc.result)
			})
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Fatalf("printRefreshResult() output missing %q in %q", want, out)
				}
			}
		})
	}
}

func TestPrintRefreshBranch(t *testing.T) {
	tests := []struct {
		name   string
		branch refresh.BranchResult
		want   []string
	}{
		{
			name:   "updated",
			branch: refresh.BranchResult{Name: "main", Status: refresh.StatusUpdated, Detail: "fast-forwarded"},
			want:   []string{"✓", "main", "fast-forwarded"},
		},
		{
			name:   "up to date",
			branch: refresh.BranchResult{Name: "main", Status: refresh.StatusUpToDate, Detail: "already current"},
			want:   []string{"·", "main", "already current"},
		},
		{
			name:   "skipped",
			branch: refresh.BranchResult{Name: "feature", Status: refresh.StatusSkipped, Detail: "diverged"},
			want:   []string{"⚠", "feature", "diverged"},
		},
		{
			name:   "no upstream",
			branch: refresh.BranchResult{Name: "scratch", Status: refresh.StatusNoUpstream, Detail: "no upstream"},
			want:   []string{"-", "scratch", "no upstream"},
		},
		{
			name:   "error",
			branch: refresh.BranchResult{Name: "broken", Status: refresh.StatusError, Detail: "git failed"},
			want:   []string{"✗", "broken", "git failed"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := captureStdout(t, func() {
				printRefreshBranch(tc.branch)
			})
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Fatalf("printRefreshBranch() output missing %q in %q", want, out)
				}
			}
		})
	}
}
