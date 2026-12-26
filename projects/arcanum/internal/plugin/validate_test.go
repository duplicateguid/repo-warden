package plugin

import "testing"

func TestValidatePluginName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "simple", input: "demo-rune", wantErr: false},
		{name: "with dots and underscores", input: "my.rune_1", wantErr: false},
		{name: "alphanumeric", input: "Rune42", wantErr: false},
		{name: "empty", input: "", wantErr: true},
		{name: "parent traversal", input: "..", wantErr: true},
		{name: "embedded traversal", input: "a..b", wantErr: true},
		{name: "forward slash", input: "a/b", wantErr: true},
		{name: "backslash", input: `a\b`, wantErr: true},
		{name: "traversal path", input: "../evil", wantErr: true},
		{name: "leading dash", input: "-rune", wantErr: true},
		{name: "leading dot", input: ".hidden", wantErr: true},
		{name: "space", input: "a b", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := validatePluginName(tc.input)
			if tc.wantErr && err == nil {
				t.Fatalf("validatePluginName(%q) = nil, want error", tc.input)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("validatePluginName(%q) = %v, want nil", tc.input, err)
			}
		})
	}
}

func TestValidateGitRef(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "empty allowed", input: "", wantErr: false},
		{name: "semver tag", input: "v1.2.3", wantErr: false},
		{name: "branch", input: "main", wantErr: false},
		{name: "nested branch", input: "feature/x", wantErr: false},
		{name: "leading dash", input: "-x", wantErr: true},
		{name: "option injection", input: "--upload-pack=x", wantErr: true},
		{name: "traversal", input: "a..b", wantErr: true},
		{name: "space", input: "a b", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := validateGitRef(tc.input)
			if tc.wantErr && err == nil {
				t.Fatalf("validateGitRef(%q) = nil, want error", tc.input)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("validateGitRef(%q) = %v, want nil", tc.input, err)
			}
		})
	}
}

func TestValidateCloneURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "https", input: "https://github.com/o/r.git", wantErr: false},
		{name: "ssh scheme", input: "ssh://git@example.com/o/r.git", wantErr: false},
		{name: "scp-like", input: "git@github.com:o/r.git", wantErr: false},
		{name: "absolute path", input: "/srv/git/r.git", wantErr: false},
		{name: "absolute path with a space", input: "/srv/my repos/r", wantErr: false},
		{name: "empty", input: "", wantErr: true},
		{name: "leading dash", input: "--upload-pack=evil", wantErr: true},
		{name: "leading dash scp-like", input: "-x@example.com:o/r", wantErr: true},
		{name: "leading dash host", input: "ssh://-oProxyCommand=evil/r", wantErr: true},
		{name: "no scheme", input: "github.com/o/r", wantErr: true},
		{name: "relative path", input: "../r", wantErr: true},
		{name: "scheme only", input: "https://", wantErr: true},
		{name: "space in URL", input: "https://example.com/a b", wantErr: true},
		{name: "http", input: "http://example.com/o/r.git", wantErr: true},
		{name: "git scheme", input: "git://example.com/o/r.git", wantErr: true},
		{name: "ftp scheme", input: "ftp://example.com/o/r.git", wantErr: true},
		{name: "file scheme", input: "file:///etc/passwd", wantErr: true},
		{name: "ext transport", input: "ext::sh -c evil", wantErr: true},
		{name: "fd transport", input: "fd::17", wantErr: true},
		{name: "helper around https", input: "https::https://example.com/r", wantErr: true},
		{name: "helper-like scp", input: "git@example.com::o/r", wantErr: true},
		{name: "second line", input: "https://example.com/r\next::sh", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := validateCloneURL(tc.input)
			if tc.wantErr && err == nil {
				t.Fatalf("validateCloneURL(%q) = nil, want error", tc.input)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("validateCloneURL(%q) = %v, want nil", tc.input, err)
			}
		})
	}
}
