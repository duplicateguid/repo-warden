package plugin

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseManifest(t *testing.T) {
	tests := []struct {
		name      string
		content   string
		useFile   bool
		wantErr   bool
		errSubstr string
	}{
		{
			name: "valid_minimal",
			content: `apiVersion: arcanum.dev/v1
name: my-plugin
version: 1.0.0
shortDescription: A test plugin
command: my-plugin
examples:
  - "arc my-plugin"
`,
			useFile: true,
			wantErr: false,
		},
		{
			name: "valid_full",
			content: `apiVersion: arcanum.dev/v1
name: my-plugin
version: 1.2.3
shortDescription: A test plugin
longDescription: A longer description of the test plugin
command: my-plugin
author: Test Author
homepage: https://example.com
minArcanumVersion: 0.5.0
parent: status
examples:
  - "arc status my-plugin"
  - "arc status my-plugin --verbose"
platforms:
  - os: linux
    arch: amd64
    command: my-plugin-linux
  - os: darwin
    arch: arm64
    command: my-plugin-darwin
source:
  type: git
  url: https://github.com/example/plugin.git
  ref: v1.2.3
hooks:
  install: make install
  update: make update
subcommands:
  - name: build
    description: Build the project
  - name: test
    description: Run tests
    default: true
`,
			useFile: true,
			wantErr: false,
		},
		{
			name: "missing_name",
			content: `apiVersion: arcanum.dev/v1
version: 1.0.0
shortDescription: A test plugin
command: my-plugin
examples:
  - "arc my-plugin"
`,
			useFile:   true,
			wantErr:   true,
			errSubstr: "name",
		},
		{
			name: "missing_version",
			content: `apiVersion: arcanum.dev/v1
name: my-plugin
shortDescription: A test plugin
command: my-plugin
examples:
  - "arc my-plugin"
`,
			useFile:   true,
			wantErr:   true,
			errSubstr: "version",
		},
		{
			name: "missing_api_version",
			content: `name: my-plugin
version: 1.0.0
shortDescription: A test plugin
command: my-plugin
examples:
  - "arc my-plugin"
`,
			useFile:   true,
			wantErr:   true,
			errSubstr: "apiVersion",
		},
		{
			name: "wrong_api_version",
			content: `apiVersion: golem.dev/v1
name: my-plugin
version: 1.0.0
shortDescription: A test plugin
command: my-plugin
examples:
  - "arc my-plugin"
`,
			useFile:   true,
			wantErr:   true,
			errSubstr: "unsupported apiVersion",
		},
		{
			name: "missing_short_description",
			content: `apiVersion: arcanum.dev/v1
name: my-plugin
version: 1.0.0
command: my-plugin
examples:
  - "arc my-plugin"
`,
			useFile:   true,
			wantErr:   true,
			errSubstr: "shortDescription",
		},
		{
			name: "missing_command",
			content: `apiVersion: arcanum.dev/v1
name: my-plugin
version: 1.0.0
shortDescription: A test plugin
examples:
  - "arc my-plugin"
`,
			useFile:   true,
			wantErr:   true,
			errSubstr: "command",
		},
		{
			name: "missing_examples",
			content: `apiVersion: arcanum.dev/v1
name: my-plugin
version: 1.0.0
shortDescription: A test plugin
command: my-plugin
`,
			useFile:   true,
			wantErr:   true,
			errSubstr: "examples",
		},
		{
			name: "empty_example",
			content: `apiVersion: arcanum.dev/v1
name: my-plugin
version: 1.0.0
shortDescription: A test plugin
command: my-plugin
examples:
  - ""
`,
			useFile:   true,
			wantErr:   true,
			errSubstr: "examples[0] must not be empty",
		},
		{
			name: "duplicate_subcommand",
			content: `apiVersion: arcanum.dev/v1
name: my-plugin
version: 1.0.0
shortDescription: A test plugin
command: my-plugin
examples:
  - "arc my-plugin build"
subcommands:
  - name: build
    description: Build the project
  - name: build
    description: Build again
`,
			useFile:   true,
			wantErr:   true,
			errSubstr: "duplicate subcommand",
		},
		{
			name: "multiple_default_subcommands",
			content: `apiVersion: arcanum.dev/v1
name: my-plugin
version: 1.0.0
shortDescription: A test plugin
command: my-plugin
examples:
  - "arc my-plugin"
subcommands:
  - name: build
    description: Build the project
    default: true
  - name: test
    description: Run tests
    default: true
`,
			useFile:   true,
			wantErr:   true,
			errSubstr: "at most one subcommand",
		},
		{
			name: "subcommand_missing_name",
			content: `apiVersion: arcanum.dev/v1
name: my-plugin
version: 1.0.0
shortDescription: A test plugin
command: my-plugin
examples:
  - "arc my-plugin"
subcommands:
  - description: Build the project
`,
			useFile:   true,
			wantErr:   true,
			errSubstr: "subcommand missing required field: name",
		},
		{
			name: "subcommand_missing_description",
			content: `apiVersion: arcanum.dev/v1
name: my-plugin
version: 1.0.0
shortDescription: A test plugin
command: my-plugin
examples:
  - "arc my-plugin"
subcommands:
  - name: build
`,
			useFile:   true,
			wantErr:   true,
			errSubstr: `subcommand "build" missing required field: description`,
		},
		{
			name:      "file_not_found",
			useFile:   false,
			wantErr:   true,
			errSubstr: "reading manifest",
		},
		{
			name:      "invalid_yaml",
			content:   `[invalid yaml: }{`,
			useFile:   true,
			wantErr:   true,
			errSubstr: "parsing manifest",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			manifestPath := filepath.Join(dir, ManifestFileName)

			if tc.useFile {
				if err := os.WriteFile(manifestPath, []byte(tc.content), 0644); err != nil {
					t.Fatal(err)
				}
			}

			m, err := ParseManifest(manifestPath)

			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if tc.errSubstr != "" && !strings.Contains(err.Error(), tc.errSubstr) {
					t.Errorf("error = %q, want substring %q", err.Error(), tc.errSubstr)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if m.Name != "my-plugin" {
				t.Errorf("Name = %q, want %q", m.Name, "my-plugin")
			}
		})
	}
}

func TestIsEnabled(t *testing.T) {
	t.Parallel()

	boolTrue := true
	boolFalse := false

	tests := []struct {
		name    string
		enabled *bool
		want    bool
	}{
		{"nil_enabled", nil, true},
		{"true_enabled", &boolTrue, true},
		{"false_enabled", &boolFalse, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := &PluginManifest{Enabled: tc.enabled}
			if got := m.IsEnabled(); got != tc.want {
				t.Errorf("IsEnabled() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDefaultSubcommand(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		subs []Subcommand
		want *string
	}{
		{
			"no_subcommands",
			nil,
			nil,
		},
		{
			"no_default",
			[]Subcommand{
				{Name: "build", Description: "Build"},
				{Name: "test", Description: "Test"},
			},
			nil,
		},
		{
			"has_default",
			[]Subcommand{
				{Name: "build", Description: "Build"},
				{Name: "test", Description: "Test", Default: true},
			},
			strPtr("test"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := &PluginManifest{Subcommands: tc.subs}
			got := m.DefaultSubcommand()
			if tc.want == nil {
				if got != nil {
					t.Errorf("DefaultSubcommand() = %v, want nil", got)
				}
			} else {
				if got == nil {
					t.Fatal("DefaultSubcommand() = nil, want non-nil")
				}
				if got.Name != *tc.want {
					t.Errorf("DefaultSubcommand().Name = %q, want %q", got.Name, *tc.want)
				}
			}
		})
	}
}

func TestResolveCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("skipping on Windows")
	}

	dir := t.TempDir()

	// Create an executable
	execPath := filepath.Join(dir, "my-plugin")
	if err := os.WriteFile(execPath, []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		manifest  PluginManifest
		wantErr   bool
		errSubstr string
	}{
		{
			name:     "basic_resolve",
			manifest: PluginManifest{Command: "my-plugin"},
			wantErr:  false,
		},
		{
			name: "platform_match",
			manifest: PluginManifest{
				Command: "my-plugin",
				Platforms: []Platform{
					{OS: runtime.GOOS, Arch: runtime.GOARCH, Command: "my-plugin"},
				},
			},
			wantErr: false,
		},
		{
			name: "platform_no_match",
			manifest: PluginManifest{
				Command: "my-plugin",
				Platforms: []Platform{
					{OS: "fakeos", Arch: "fakearch"},
				},
			},
			wantErr:   true,
			errSubstr: "does not support",
		},
		{
			name:      "path_escape",
			manifest:  PluginManifest{Command: "../../../etc/passwd"},
			wantErr:   true,
			errSubstr: "escapes plugin directory",
		},
		{
			name:      "not_found",
			manifest:  PluginManifest{Command: "nonexistent"},
			wantErr:   true,
			errSubstr: "command not found",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := tc.manifest.ResolveCommand(dir)

			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if tc.errSubstr != "" && !strings.Contains(err.Error(), tc.errSubstr) {
					t.Errorf("error = %q, want substring %q", err.Error(), tc.errSubstr)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !filepath.IsAbs(result) {
				t.Errorf("result %q is not absolute", result)
			}
		})
	}
}

func TestResolveCommand_NotExecutable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("skipping on Windows")
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "not-executable")
	if err := os.WriteFile(path, []byte("data"), 0644); err != nil {
		t.Fatal(err)
	}

	m := &PluginManifest{Command: "not-executable"}
	_, err := m.ResolveCommand(dir)
	if err == nil {
		t.Fatal("expected error for non-executable")
	}
	if !strings.Contains(err.Error(), "not executable") {
		t.Errorf("error = %q, want substring %q", err.Error(), "not executable")
	}
}

func TestSetEnabled(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("skipping on Windows")
	}

	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "my-plugin")
	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		t.Fatal(err)
	}

	content := `apiVersion: arcanum.dev/v1
# This is a comment that should be preserved
name: my-plugin
version: 1.0.0
shortDescription: Test plugin
command: my-plugin
examples:
  - "arc my-plugin"
`
	manifestPath := filepath.Join(pluginDir, ManifestFileName)
	if err := os.WriteFile(manifestPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	// Disable the plugin
	if err := SetEnabled(dir, "my-plugin", false); err != nil {
		t.Fatalf("SetEnabled(false) error: %v", err)
	}

	// Read back and verify
	m, err := ParseManifest(manifestPath)
	if err != nil {
		t.Fatalf("ParseManifest after disable: %v", err)
	}
	if m.IsEnabled() {
		t.Error("expected plugin to be disabled")
	}

	// Re-enable
	if err := SetEnabled(dir, "my-plugin", true); err != nil {
		t.Fatalf("SetEnabled(true) error: %v", err)
	}

	m, err = ParseManifest(manifestPath)
	if err != nil {
		t.Fatalf("ParseManifest after enable: %v", err)
	}
	if !m.IsEnabled() {
		t.Error("expected plugin to be enabled")
	}

	// Verify comment was preserved
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "This is a comment that should be preserved") {
		t.Error("comment was not preserved during YAML round-trip")
	}
}

func TestWriteManifest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ManifestFileName)

	m := &PluginManifest{
		APIVersion:       SupportedAPIVersion,
		Name:             "test-plugin",
		Version:          "1.0.0",
		ShortDescription: "A test plugin",
		Command:          "test-plugin",
		Examples:         []string{"arc test-plugin"},
	}

	if err := WriteManifest(path, m); err != nil {
		t.Fatalf("WriteManifest error: %v", err)
	}

	// Read it back
	got, err := ParseManifest(path)
	if err != nil {
		t.Fatalf("ParseManifest error: %v", err)
	}

	if got.Name != m.Name {
		t.Errorf("Name = %q, want %q", got.Name, m.Name)
	}
	if got.Version != m.Version {
		t.Errorf("Version = %q, want %q", got.Version, m.Version)
	}
}

func strPtr(s string) *string {
	return &s
}
