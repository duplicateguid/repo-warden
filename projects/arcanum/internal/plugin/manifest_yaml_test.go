package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetEnabledPreservesManifestYAML(t *testing.T) {
	tests := manifestEnabledTestCases()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			manifestPath := writePluginManifestForEnabledTest(t, dir, tt.hasEnabled, !tt.enabled)

			if err := SetEnabled(dir, "yaml-helper", tt.enabled); err != nil {
				t.Fatalf("SetEnabled() error: %v", err)
			}

			manifest, err := ParseManifest(manifestPath)
			if err != nil {
				t.Fatalf("ParseManifest() error: %v", err)
			}
			assertEnabledValue(t, manifest.IsEnabled(), tt.enabled)
			assertManifestYAMLPreserved(t, manifestPath, "plugin comment", "examples:\n    - \"arc yaml-helper\"")
		})
	}
}

func TestSetAspectEnabledPreservesManifestYAML(t *testing.T) {
	tests := manifestEnabledTestCases()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			manifestPath := writeAspectManifestForEnabledTest(t, dir, tt.hasEnabled, !tt.enabled)

			if err := SetAspectEnabled(dir, "yaml-aspect", tt.enabled); err != nil {
				t.Fatalf("SetAspectEnabled() error: %v", err)
			}

			manifest, err := ParseAspectManifest(manifestPath)
			if err != nil {
				t.Fatalf("ParseAspectManifest() error: %v", err)
			}
			assertEnabledValue(t, manifest.IsEnabled(), tt.enabled)
			assertManifestYAMLPreserved(t, manifestPath, "aspect comment", "tabs:\n    - id: overview")
		})
	}
}

func TestSetManifestEnabledErrorLabels(t *testing.T) {
	tests := []struct {
		name    string
		toggle  func(string) error
		wantErr string
	}{
		{
			name: "plugin",
			toggle: func(dir string) error {
				return SetEnabled(dir, "missing-plugin", false)
			},
			wantErr: `reading plugin "missing-plugin"`,
		},
		{
			name: "aspect",
			toggle: func(dir string) error {
				return SetAspectEnabled(dir, "missing-aspect", false)
			},
			wantErr: `reading aspect "missing-aspect"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.toggle(t.TempDir())
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tt.wantErr)
			}
		})
	}
}

type manifestEnabledTestCase struct {
	name       string
	enabled    bool
	hasEnabled bool
}

func manifestEnabledTestCases() []manifestEnabledTestCase {
	return []manifestEnabledTestCase{
		{name: "enable_existing_field", enabled: true, hasEnabled: true},
		{name: "disable_existing_field", enabled: false, hasEnabled: true},
		{name: "enable_missing_field", enabled: true, hasEnabled: false},
		{name: "disable_missing_field", enabled: false, hasEnabled: false},
	}
}

func writePluginManifestForEnabledTest(t *testing.T, dir string, hasEnabled, initialEnabled bool) string {
	t.Helper()

	pluginDir := filepath.Join(dir, "yaml-helper")
	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		t.Fatal(err)
	}

	manifestPath := filepath.Join(pluginDir, ManifestFileName)
	if err := os.WriteFile(manifestPath, []byte(pluginManifestYAMLForEnabledTest(hasEnabled, initialEnabled)), 0644); err != nil {
		t.Fatal(err)
	}
	return manifestPath
}

func writeAspectManifestForEnabledTest(t *testing.T, dir string, hasEnabled, initialEnabled bool) string {
	t.Helper()

	aspectDir := filepath.Join(dir, "yaml-aspect")
	if err := os.MkdirAll(aspectDir, 0755); err != nil {
		t.Fatal(err)
	}

	manifestPath := filepath.Join(aspectDir, AspectManifestFileName)
	if err := os.WriteFile(manifestPath, []byte(aspectManifestYAMLForEnabledTest(hasEnabled, initialEnabled)), 0644); err != nil {
		t.Fatal(err)
	}
	return manifestPath
}

func pluginManifestYAMLForEnabledTest(hasEnabled, enabled bool) string {
	return joinManifestYAMLForEnabledTest([]string{
		"apiVersion: arcanum.dev/v1",
		"# plugin comment",
		"name: yaml-helper",
		"version: 1.0.0",
		"shortDescription: YAML helper",
		enabledLineForTest(hasEnabled, enabled),
		"command: yaml-helper",
		"examples:",
		"  - \"arc yaml-helper\"",
	})
}

func aspectManifestYAMLForEnabledTest(hasEnabled, enabled bool) string {
	return joinManifestYAMLForEnabledTest([]string{
		"apiVersion: arcanum.dev/v1",
		"# aspect comment",
		"name: yaml-aspect",
		"version: 1.0.0",
		"shortDescription: YAML aspect",
		enabledLineForTest(hasEnabled, enabled),
		"type: dashboard-widget",
		"entrypoint: ./dist/widget.js",
		"tabs:",
		"  - id: overview",
		"    label: Overview",
		"    icon: graph",
	})
}

func enabledLineForTest(hasEnabled, enabled bool) string {
	if !hasEnabled {
		return ""
	}
	if enabled {
		return "enabled: true"
	}
	return "enabled: false"
}

func joinManifestYAMLForEnabledTest(lines []string) string {
	var b strings.Builder
	for _, line := range lines {
		if line == "" {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

func assertEnabledValue(t *testing.T, got, want bool) {
	t.Helper()
	if got != want {
		t.Fatalf("enabled = %v, want %v", got, want)
	}
}

func assertManifestYAMLPreserved(t *testing.T, manifestPath, comment, formattedBlock string) {
	t.Helper()

	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if !strings.Contains(content, comment) {
		t.Fatalf("manifest %s missing preserved comment %q:\n%s", manifestPath, comment, content)
	}
	if !strings.Contains(content, formattedBlock) {
		t.Fatalf("manifest %s missing preserved formatting %q:\n%s", manifestPath, formattedBlock, content)
	}
}
