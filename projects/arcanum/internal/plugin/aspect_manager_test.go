package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAspectManagerReadOperations(t *testing.T) {
	tests := []struct {
		name       string
		setup      func(t *testing.T, dir string)
		wantNames  []string
		getName    string
		wantGetErr bool
	}{
		{
			name: "discovers_existing_aspects",
			setup: func(t *testing.T, dir string) {
				t.Helper()
				writeAspectFixture(t, dir, "zeta", nil)
				writeAspectFixture(t, dir, "alpha", nil)
			},
			wantNames: []string{"alpha", "zeta"},
			getName:   "alpha",
		},
		{
			name:       "missing_aspect_returns_error",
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

			mgr := NewAspectManager(dir)
			if got := mgr.AspectDir(); got != dir {
				t.Fatalf("AspectDir() = %q, want %q", got, dir)
			}
			if err := mgr.Refresh(); err != nil {
				t.Fatalf("Refresh() error: %v", err)
			}

			assertAspectNames(t, mgr.List(), tc.wantNames)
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

func TestAspectManagerWriteOperations(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T, mgr *AspectManager, aspectDir string)
	}{
		{
			name: "install_refreshes_list",
			run: func(t *testing.T, mgr *AspectManager, aspectDir string) {
				t.Helper()
				source := filepath.Join(t.TempDir(), "installable-aspect")
				writeAspectInstallSource(t, source, "installable-aspect", "1.0.0")

				manifest, err := mgr.Install(t.Context(), source, InstallOpts{})
				if err != nil {
					t.Fatalf("Install() error: %v", err)
				}
				if manifest.Name != "installable-aspect" {
					t.Fatalf("installed name = %q, want installable-aspect", manifest.Name)
				}
				if _, err := mgr.Get("installable-aspect"); err != nil {
					t.Fatalf("Get() after install error: %v", err)
				}
			},
		},
		{
			name: "remove_refreshes_list",
			run: func(t *testing.T, mgr *AspectManager, aspectDir string) {
				t.Helper()
				writeAspectFixture(t, aspectDir, "removable-aspect", nil)
				if err := mgr.Refresh(); err != nil {
					t.Fatalf("Refresh() error: %v", err)
				}
				if err := mgr.Remove("removable-aspect"); err != nil {
					t.Fatalf("Remove() error: %v", err)
				}
				if _, err := mgr.Get("removable-aspect"); err == nil {
					t.Fatal("expected Get error after remove")
				}
			},
		},
		{
			name: "set_enabled_refreshes_manifest",
			run: func(t *testing.T, mgr *AspectManager, aspectDir string) {
				t.Helper()
				writeAspectFixture(t, aspectDir, "toggle-aspect", nil)
				if err := mgr.Refresh(); err != nil {
					t.Fatalf("Refresh() error: %v", err)
				}
				if err := mgr.SetEnabled("toggle-aspect", false); err != nil {
					t.Fatalf("SetEnabled() error: %v", err)
				}
				got, err := mgr.Get("toggle-aspect")
				if err != nil {
					t.Fatalf("Get() error: %v", err)
				}
				if got.Manifest.IsEnabled() {
					t.Fatal("aspect should be disabled")
				}
			},
		},
		{
			name: "update_refreshes_manifest",
			run: func(t *testing.T, mgr *AspectManager, aspectDir string) {
				t.Helper()
				source := filepath.Join(t.TempDir(), "updatable-aspect")
				writeAspectInstallSource(t, source, "updatable-aspect", "2.0.0")
				installed := filepath.Join(aspectDir, "updatable-aspect")
				writeAspectInstallSource(t, installed, "updatable-aspect", "1.0.0")
				manifestPath := filepath.Join(installed, AspectManifestFileName)
				if err := writeInstallMetadata(manifestPath, SourceInfo{Type: sourceTypeLocal, LocalPath: source}, nil); err != nil {
					t.Fatalf("writeInstallMetadata() error: %v", err)
				}
				if err := mgr.Refresh(); err != nil {
					t.Fatalf("Refresh() error: %v", err)
				}

				result, err := mgr.Update(t.Context(), "updatable-aspect")
				if err != nil {
					t.Fatalf("Update() error: %v", err)
				}
				if result.NewVersion != "2.0.0" {
					t.Fatalf("NewVersion = %q, want 2.0.0", result.NewVersion)
				}
				got, err := mgr.Get("updatable-aspect")
				if err != nil {
					t.Fatalf("Get() after update error: %v", err)
				}
				if got.Manifest.Version != "2.0.0" {
					t.Fatalf("aspect version = %q, want 2.0.0", got.Manifest.Version)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			aspectDir := t.TempDir()
			mgr := NewAspectManager(aspectDir)
			tc.run(t, mgr, aspectDir)
		})
	}
}

func TestAspectManagerErrorBranches(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T, mgr *AspectManager)
	}{
		{name: "install_error", run: func(t *testing.T, mgr *AspectManager) {
			t.Helper()
			if _, err := mgr.Install(t.Context(), filepath.Join(t.TempDir(), "missing"), InstallOpts{}); err == nil {
				t.Fatal("expected Install error")
			}
		}},
		{name: "remove_error", run: func(t *testing.T, mgr *AspectManager) {
			t.Helper()
			if mgr.Remove("missing") == nil {
				t.Fatal("expected Remove error")
			}
		}},
		{name: "set_enabled_error", run: func(t *testing.T, mgr *AspectManager) {
			t.Helper()
			if mgr.SetEnabled("missing", true) == nil {
				t.Fatal("expected SetEnabled error")
			}
		}},
		{name: "update_error", run: func(t *testing.T, mgr *AspectManager) {
			t.Helper()
			if _, err := mgr.Update(t.Context(), "missing"); err == nil {
				t.Fatal("expected Update error")
			}
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mgr := NewAspectManager(t.TempDir())
			tc.run(t, mgr)
		})
	}
}

func writeAspectInstallSource(t *testing.T, dir, name, version string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(dir, AspectManifestFileName)
	content := "apiVersion: arcanum.dev/v1\n" +
		"name: " + name + "\n" +
		"version: " + version + "\n" +
		"shortDescription: Test aspect\n" +
		"type: dashboard-widget\n" +
		"entrypoint: inline\n"
	if err := os.WriteFile(manifestPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertAspectNames(t *testing.T, aspects []*DiscoveredAspect, want []string) {
	t.Helper()
	if len(aspects) != len(want) {
		t.Fatalf("len = %d, want %d", len(aspects), len(want))
	}
	seen := make(map[string]bool, len(aspects))
	for _, aspect := range aspects {
		seen[aspect.Manifest.Name] = true
	}
	for _, name := range want {
		if !seen[name] {
			t.Fatalf("aspect %q not found in %v", name, seen)
		}
	}
}
