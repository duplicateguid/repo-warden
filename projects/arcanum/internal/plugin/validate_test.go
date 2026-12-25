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
		{name: "http", input: "http://example.com/o/r.git", wantErr: false},
		{name: "git scheme", input: "git://example.com/o/r.git", wantErr: false},
		{name: "ssh scheme", input: "ssh://git@example.com/o/r.git", wantErr: false},
		{name: "scp-like", input: "git@github.com:o/r.git", wantErr: false},
		{name: "empty", input: "", wantErr: true},
		{name: "leading dash", input: "--upload-pack=evil", wantErr: true},
		{name: "no scheme", input: "github.com/o/r", wantErr: true},
		{name: "file scheme rejected", input: "file:///etc/passwd", wantErr: true},
		{name: "ext transport rejected", input: "ext::sh -c evil", wantErr: true},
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
