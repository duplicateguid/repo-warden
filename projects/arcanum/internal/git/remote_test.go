package git

import (
	"fmt"
	"strings"
	"testing"
)

func TestGitHubFullName(t *testing.T) {
	const want = "owner/repo"
	tests := []struct {
		name string
		url  string
		want string
	}{
		{"ssh", "git@github.com:owner/repo.git", want},
		{"ssh without suffix", "git@github.com:owner/repo", want},
		{"ssh URL", "ssh://git@github.com/owner/repo.git", want},
		{"https", "https://github.com/owner/repo.git", want},
		{"https without suffix", "https://github.com/owner/repo", want},
		{"https with a user", "https://user@github.com/owner/repo.git", want},
		{"other host", "https://example.com/owner/repo.git", ""},
		{"host in another case", "https://GitHub.com/owner/repo.git", ""},
		{"no path", "https://github.com", ""},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := GitHubFullName(tt.url); got != tt.want {
				t.Errorf("GitHubFullName(%q) = %q, want %q", tt.url, got, tt.want)
			}
		})
	}
}

func TestGetRepoFullName(t *testing.T) {
	tests := []struct {
		name   string
		remote string
		err    error
		want   string
	}{
		{name: "ssh", remote: "git@github.com:owner/repo.git", want: "owner/repo"},
		{name: "ssh without suffix", remote: "git@github.com:owner/repo", want: "owner/repo"},
		{name: "https", remote: "https://github.com/owner/repo.git", want: "owner/repo"},
		{name: "https without suffix", remote: "https://github.com/owner/repo", want: "owner/repo"},
		{name: "non github", remote: "https://example.com/owner/repo.git", want: ""},
		{name: "runner error", err: fmt.Errorf("no remote"), want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoPath := "/repo-" + strings.ReplaceAll(tc.name, " ", "-")
			useMock(t, newMock(map[string]resp{
				repoPath + " remote get-url origin": {output: tc.remote, err: tc.err},
			}))
			if got := GetRepoFullName(t.Context(), repoPath); got != tc.want {
				t.Fatalf("GetRepoFullName() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSetRemoteURL(t *testing.T) {
	tests := []struct {
		name    string
		output  string
		err     error
		wantErr bool
	}{
		{name: "success"},
		{name: "runner error includes output", output: "fatal: no such remote", err: fmt.Errorf("exit 2"), wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoPath := "/repo-" + strings.ReplaceAll(tc.name, " ", "-")
			useMock(t, newMock(map[string]resp{
				repoPath + " remote set-url origin git@github.com:owner/repo.git": {output: tc.output, err: tc.err},
			}))
			err := SetRemoteURL(t.Context(), repoPath, remoteOrigin, "git@github.com:owner/repo.git")
			if tc.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.output != "" && err != nil && !strings.Contains(err.Error(), tc.output) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.output)
			}
		})
	}
}

func TestSwitchOriginToSSH(t *testing.T) {
	tests := []struct {
		name    string
		remote  string
		getErr  error
		setErr  error
		want    string
		wantErr string
	}{
		{name: "converts https", remote: "https://github.com/owner/repo.git", want: "git@github.com:owner/repo.git"},
		{name: "already ssh", remote: "git@github.com:owner/repo.git", wantErr: "already using SSH"},
		{name: "unknown protocol", remote: "file:///repo.git", wantErr: "unrecognized remote"},
		{name: "get error", getErr: fmt.Errorf("no remote"), wantErr: "getting remote URL"},
		{name: "set error", remote: "https://github.com/owner/repo.git", setErr: fmt.Errorf("denied"), wantErr: "setting remote URL"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoPath := "/repo-" + strings.ReplaceAll(tc.name, " ", "-")
			entries := map[string]resp{
				repoPath + " remote get-url origin": {output: tc.remote, err: tc.getErr},
			}
			if tc.remote == "https://github.com/owner/repo.git" && tc.getErr == nil {
				entries[repoPath+" remote set-url origin git@github.com:owner/repo.git"] = resp{err: tc.setErr}
			}
			useMock(t, newMock(entries))
			got, err := SwitchOriginToSSH(t.Context(), repoPath)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error %q does not contain %q", err.Error(), tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("SwitchOriginToSSH() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDetectProtocol(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want RemoteProtocol
	}{
		{"GitHub HTTPS", "https://github.com/owner/repo.git", ProtocolHTTPS},
		{"GitHub SSH git@", "git@github.com:owner/repo.git", ProtocolSSH},
		{"SSH protocol prefix", "ssh://git@github.com/owner/repo.git", ProtocolSSH},
		{"HTTP", "http://github.com/owner/repo.git", ProtocolHTTPS},
		{"TFS HTTPS", "https://tfsserver.example.com/tfs/DefaultCollection/Project/_git/Repo", ProtocolHTTPS},
		{"Empty string", "", ProtocolUnknown},
		{"Local path", "/tmp/repo.git", ProtocolUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DetectProtocol(tt.url)
			if got != tt.want {
				t.Errorf("DetectProtocol(%q) = %q, want %q", tt.url, got, tt.want)
			}
		})
	}
}

func TestConvertHTTPSToSSH(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "GitHub HTTPS",
			input: "https://github.com/owner/repo.git",
			want:  "git@github.com:owner/repo.git",
		},
		{
			name:  "GitLab HTTPS",
			input: "https://gitlab.com/owner/repo.git",
			want:  "git@gitlab.com:owner/repo.git",
		},
		{
			name:  "GitLab nested groups",
			input: "https://gitlab.com/group/subgroup/repo.git",
			want:  "git@gitlab.com:group/subgroup/repo.git",
		},
		{
			name:  "Bitbucket HTTPS",
			input: "https://bitbucket.org/owner/repo.git",
			want:  "git@bitbucket.org:owner/repo.git",
		},
		{
			name:  "TFS/Azure DevOps HTTPS",
			input: "https://tfsserver.example.com/tfs/DefaultCollection/Project/_git/Repo",
			want:  "git@tfsserver.example.com:tfs/DefaultCollection/Project/_git/Repo",
		},
		{
			name:  "No trailing .git",
			input: "https://github.com/owner/repo",
			want:  "git@github.com:owner/repo",
		},
		{
			name:    "Already SSH git@",
			input:   "git@github.com:owner/repo.git",
			wantErr: true,
		},
		{
			name:    "Already SSH protocol",
			input:   "ssh://git@github.com/owner/repo.git",
			wantErr: true,
		},
		{
			name:    "Empty string",
			input:   "",
			wantErr: true,
		},
		{
			name:    "No path",
			input:   "https://github.com/",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ConvertHTTPSToSSH(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Errorf("ConvertHTTPSToSSH(%q) expected error, got %q", tt.input, got)
				}
				return
			}
			if err != nil {
				t.Errorf("ConvertHTTPSToSSH(%q) unexpected error: %v", tt.input, err)
				return
			}
			if got != tt.want {
				t.Errorf("ConvertHTTPSToSSH(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestIsGitHubURL(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{url: "git@github.com:owner/repo.git", want: true},
		{url: "git@github.com-work:owner/repo.git", want: true},
		{url: "https://GitHub.com/owner/repo.git", want: true},
		{url: "https://gitlab.example.com/owner/repo.git"},
		{url: ""},
	}
	for _, tc := range cases {
		if got := IsGitHubURL(tc.url); got != tc.want {
			t.Errorf("IsGitHubURL(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}
