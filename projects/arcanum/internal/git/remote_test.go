package git

import (
	"fmt"
	"strings"
	"testing"
)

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
			if got := GetRepoFullName(repoPath); got != tc.want {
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
			err := SetRemoteURL(repoPath, remoteOrigin, "git@github.com:owner/repo.git")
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
			got, err := SwitchOriginToSSH(repoPath)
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

// ---------------------------------------------------------------------------
// IsGitHubRemote
// ---------------------------------------------------------------------------

func TestIsGitHubRemote(t *testing.T) {
	tests := []struct {
		name string
		mock map[string]resp
		want bool
	}{
		{
			name: "github https",
			mock: map[string]resp{testRepo + " remote get-url origin": {output: "https://github.com/user/repo.git"}},
			want: true,
		},
		{
			name: "github ssh",
			mock: map[string]resp{testRepo + " remote get-url origin": {output: "git@github.com:user/repo.git"}},
			want: true,
		},
		{
			name: "azure devops",
			mock: map[string]resp{testRepo + " remote get-url origin": {output: "https://dev.azure.com/org/project/_git/repo"}},
			want: false,
		},
		{
			name: "error",
			mock: map[string]resp{testRepo + " remote get-url origin": {err: fmt.Errorf("no remote")}},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useMock(t, newMock(tt.mock))
			got := IsGitHubRemote(testRepo)
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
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
