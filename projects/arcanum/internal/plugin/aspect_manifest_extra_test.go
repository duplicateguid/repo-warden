package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAspectManifestValidationMissingFields(t *testing.T) {
	tests := []struct {
		name      string
		content   string
		errSubstr string
	}{
		{
			name: "missing_api_version",
			content: `name: aspect
version: 1.0.0
shortDescription: Aspect
type: dashboard-widget
`,
			errSubstr: "apiVersion",
		},
		{
			name: "wrong_api_version",
			content: `apiVersion: wrong/v1
name: aspect
version: 1.0.0
shortDescription: Aspect
type: dashboard-widget
`,
			errSubstr: "unsupported apiVersion",
		},
		{
			name: "missing_name",
			content: `apiVersion: arcanum.dev/v1
version: 1.0.0
shortDescription: Aspect
type: dashboard-widget
`,
			errSubstr: "name",
		},
		{
			name: "missing_version",
			content: `apiVersion: arcanum.dev/v1
name: aspect
shortDescription: Aspect
type: dashboard-widget
`,
			errSubstr: "version",
		},
		{
			name: "missing_short_description",
			content: `apiVersion: arcanum.dev/v1
name: aspect
version: 1.0.0
type: dashboard-widget
`,
			errSubstr: "shortDescription",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), AspectManifestFileName)
			if err := os.WriteFile(path, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := ParseAspectManifest(path)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !strings.Contains(err.Error(), tc.errSubstr) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.errSubstr)
			}
		})
	}
}

func TestParseAspectManifestReadAndParseErrors(t *testing.T) {
	tests := []struct {
		name      string
		writeFile bool
		content   string
		errSubstr string
	}{
		{name: "file_not_found", errSubstr: "reading aspect manifest"},
		{name: "invalid_yaml", writeFile: true, content: "[invalid yaml: }{", errSubstr: "parsing aspect manifest"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), AspectManifestFileName)
			if tc.writeFile {
				if err := os.WriteFile(path, []byte(tc.content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			_, err := ParseAspectManifest(path)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !strings.Contains(err.Error(), tc.errSubstr) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.errSubstr)
			}
		})
	}
}

func TestDiscoverAspectErrorBranches(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(t *testing.T, dir string)
		wantErr string
	}{
		{
			name: "missing_manifest",
			setup: func(t *testing.T, dir string) {
				t.Helper()
			},
			wantErr: "manifest not found",
		},
		{
			name: "name_mismatch",
			setup: func(t *testing.T, dir string) {
				t.Helper()
				writeAspectFixture(t, filepath.Dir(dir), "different-name", nil)
				if err := os.Remove(dir); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(filepath.Join(filepath.Dir(dir), "different-name"), dir); err != nil {
					t.Fatal(err)
				}
			},
			wantErr: "does not match",
		},
		{
			name: "missing_entrypoint",
			setup: func(t *testing.T, dir string) {
				t.Helper()
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				content := `apiVersion: arcanum.dev/v1
name: bad-entrypoint
version: 1.0.0
shortDescription: Bad
type: dashboard-widget
entrypoint: ./dist/missing.js
`
				if err := os.WriteFile(filepath.Join(dir, AspectManifestFileName), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			},
			wantErr: "entrypoint",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "bad-entrypoint")
			if tc.name != "missing_manifest" {
				dir = filepath.Join(filepath.Dir(dir), "bad-entrypoint")
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			tc.setup(t, dir)
			_, err := discoverAspect(dir)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}
}
