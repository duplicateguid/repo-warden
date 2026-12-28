package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/plugin/plugintest"
)

func TestManagerReadOperations(t *testing.T) {
	tests := []struct {
		name       string
		setup      func(t *testing.T, dir string)
		wantNames  []string
		getName    string
		wantGetErr bool
	}{
		{
			name: "discovers_existing_plugins",
			setup: func(t *testing.T, dir string) {
				t.Helper()
				createTestPlugin(t, dir, "beta", "beta")
				createTestPlugin(t, dir, "alpha", "alpha")
			},
			wantNames: []string{"alpha", "beta"},
			getName:   "alpha",
		},
		{
			name:       "missing_plugin_returns_error",
			setup:      func(t *testing.T, dir string) { t.Helper() },
			wantNames:  nil,
			getName:    "missing",
			wantGetErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			tc.setup(t, dir)

			mgr := NewManager(dir)
			if got := mgr.PluginDir(); got != dir {
				t.Fatalf("PluginDir() = %q, want %q", got, dir)
			}
			if err := mgr.Refresh(); err != nil {
				t.Fatalf("Refresh() error: %v", err)
			}

			assertManagerNames(t, mgr.List(), tc.wantNames)
			got, err := mgr.Get(tc.getName)
			if tc.wantGetErr {
				if err == nil {
					t.Fatal("expected Get error, got nil")
				}
				if !strings.Contains(err.Error(), tc.getName) {
					t.Fatalf("Get error = %q, want name %q", err.Error(), tc.getName)
				}
				return
			}
			if err != nil {
				t.Fatalf("Get() error: %v", err)
			}
			if got.Manifest.Name != tc.getName {
				t.Fatalf("Get().Name = %q, want %q", got.Manifest.Name, tc.getName)
			}
		})
	}
}

func TestManagerWriteOperations(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T, mgr *Manager, pluginDir string)
	}{
		{
			name: "install_refreshes_list",
			run: func(t *testing.T, mgr *Manager, pluginDir string) {
				t.Helper()
				source := filepath.Join(t.TempDir(), "installable")
				if err := os.MkdirAll(source, 0o755); err != nil {
					t.Fatal(err)
				}
				writeTestManifest(t, source, "installable", "1.0.0")

				manifest, err := mgr.Install(t.Context(), source, InstallOpts{})
				if err != nil {
					t.Fatalf("Install() error: %v", err)
				}
				if manifest.Name != "installable" {
					t.Fatalf("installed name = %q, want installable", manifest.Name)
				}
				if _, err := mgr.Get("installable"); err != nil {
					t.Fatalf("Get() after install error: %v", err)
				}
			},
		},
		{
			name: "remove_refreshes_list",
			run: func(t *testing.T, mgr *Manager, pluginDir string) {
				t.Helper()
				createTestPlugin(t, pluginDir, "removable", "removable")
				if err := mgr.Refresh(); err != nil {
					t.Fatalf("Refresh() error: %v", err)
				}
				if err := mgr.Remove("removable"); err != nil {
					t.Fatalf("Remove() error: %v", err)
				}
				if _, err := mgr.Get("removable"); err == nil {
					t.Fatal("expected Get error after remove")
				}
			},
		},
		{
			name: "set_enabled_refreshes_manifest",
			run: func(t *testing.T, mgr *Manager, pluginDir string) {
				t.Helper()
				createTestPlugin(t, pluginDir, "toggle", "toggle")
				if err := mgr.Refresh(); err != nil {
					t.Fatalf("Refresh() error: %v", err)
				}
				if err := mgr.SetEnabled("toggle", false); err != nil {
					t.Fatalf("SetEnabled() error: %v", err)
				}
				got, err := mgr.Get("toggle")
				if err != nil {
					t.Fatalf("Get() error: %v", err)
				}
				if got.Manifest.IsEnabled() {
					t.Fatal("plugin should be disabled")
				}
			},
		},
		{
			name: "update_refreshes_manifest",
			run: func(t *testing.T, mgr *Manager, pluginDir string) {
				t.Helper()
				source := filepath.Join(t.TempDir(), "updatable")
				if err := os.MkdirAll(source, 0o755); err != nil {
					t.Fatal(err)
				}
				writeTestManifest(t, source, "updatable", "2.0.0")
				installed := filepath.Join(pluginDir, "updatable")
				if err := os.MkdirAll(installed, 0o755); err != nil {
					t.Fatal(err)
				}
				writeTestManifest(t, installed, "updatable", "1.0.0")
				manifest, err := ParseManifest(filepath.Join(installed, ManifestFileName))
				if err != nil {
					t.Fatalf("ParseManifest() error: %v", err)
				}
				manifest.Source = &SourceInfo{Type: sourceTypeLocal, LocalPath: source}
				if err := plugintest.WriteManifest(filepath.Join(installed, ManifestFileName), manifest); err != nil {
					t.Fatalf("WriteManifest() error: %v", err)
				}
				if err := mgr.Refresh(); err != nil {
					t.Fatalf("Refresh() error: %v", err)
				}

				result, err := mgr.Update(t.Context(), "updatable")
				if err != nil {
					t.Fatalf("Update() error: %v", err)
				}
				if result.NewVersion != "2.0.0" {
					t.Fatalf("NewVersion = %q, want 2.0.0", result.NewVersion)
				}
				got, err := mgr.Get("updatable")
				if err != nil {
					t.Fatalf("Get() after update error: %v", err)
				}
				if got.Manifest.Version != "2.0.0" {
					t.Fatalf("manifest version = %q, want 2.0.0", got.Manifest.Version)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pluginDir := t.TempDir()
			mgr := NewManager(pluginDir)
			tc.run(t, mgr, pluginDir)
		})
	}
}

func TestManagerErrorBranches(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T, mgr *Manager)
	}{
		{name: "install_error", run: func(t *testing.T, mgr *Manager) {
			t.Helper()
			if _, err := mgr.Install(t.Context(), filepath.Join(t.TempDir(), "missing"), InstallOpts{}); err == nil {
				t.Fatal("expected Install error")
			}
		}},
		{name: "remove_error", run: func(t *testing.T, mgr *Manager) {
			t.Helper()
			if mgr.Remove("missing") == nil {
				t.Fatal("expected Remove error")
			}
		}},
		{name: "set_enabled_error", run: func(t *testing.T, mgr *Manager) {
			t.Helper()
			if mgr.SetEnabled("missing", true) == nil {
				t.Fatal("expected SetEnabled error")
			}
		}},
		{name: "update_error", run: func(t *testing.T, mgr *Manager) {
			t.Helper()
			if _, err := mgr.Update(t.Context(), "missing"); err == nil {
				t.Fatal("expected Update error")
			}
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mgr := NewManager(t.TempDir())
			tc.run(t, mgr)
		})
	}
}

func assertManagerNames(t *testing.T, plugins []*DiscoveredPlugin, want []string) {
	t.Helper()
	if len(plugins) != len(want) {
		t.Fatalf("len = %d, want %d", len(plugins), len(want))
	}
	seen := make(map[string]bool, len(plugins))
	for _, plugin := range plugins {
		seen[plugin.Manifest.Name] = true
	}
	for _, name := range want {
		if !seen[name] {
			t.Fatalf("plugin %q not found in %v", name, seen)
		}
	}
}

func writeAspectFixture(t *testing.T, dir, name string, enabled *bool) {
	t.Helper()
	aspectDir := filepath.Join(dir, name)
	if err := os.MkdirAll(aspectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "apiVersion: arcanum.dev/v1\n" +
		"name: " + name + "\n" +
		"version: 1.0.0\n" +
		"shortDescription: Test aspect\n" +
		"type: dashboard-widget\n" +
		"entrypoint: inline\n"
	if enabled != nil {
		content += "enabled: " + boolString(*enabled) + "\n"
	}
	if err := os.WriteFile(filepath.Join(aspectDir, AspectManifestFileName), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func boolString(v bool) string {
	if v {
		return "true"
	}
	return "false"
}
