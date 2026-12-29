package plugin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/plugin/plugintest"
)

func TestInstall_Local(t *testing.T) {
	// Create a source plugin directory
	srcDir := t.TempDir()
	pluginDir := filepath.Join(srcDir, "my-rune")
	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		t.Fatal(err)
	}

	manifest := &PluginManifest{
		APIVersion:       SupportedAPIVersion,
		Name:             "my-rune",
		Version:          "1.0.0",
		ShortDescription: "Test rune",
		Command:          "my-rune",
		Examples:         []string{"arc my-rune"},
	}
	if err := plugintest.WriteManifest(filepath.Join(pluginDir, ManifestFileName), manifest); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "my-rune"), []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}

	// Install
	destDir := t.TempDir()
	got, err := Install(t.Context(), pluginDir, destDir, InstallOpts{})
	if err != nil {
		t.Fatalf("Install error: %v", err)
	}

	if got.Name != "my-rune" {
		t.Errorf("Name = %q, want %q", got.Name, "my-rune")
	}
	if got.Source == nil || got.Source.Type != sourceTypeLocal {
		t.Errorf("Source type = %v, want local", got.Source)
	}

	// Verify files were copied
	if _, err := os.Stat(filepath.Join(destDir, "my-rune", ManifestFileName)); err != nil {
		t.Errorf("manifest not found in dest: %v", err)
	}
	if _, err := os.Stat(filepath.Join(destDir, "my-rune", "my-rune")); err != nil {
		t.Errorf("binary not found in dest: %v", err)
	}
}

func TestInstallerHelperErrorBranches(t *testing.T) {
	t.Run("activate hook error", func(t *testing.T) {
		dir := t.TempDir()
		writeTestManifest(t, dir, "hooked", "1.0.0")
		orig := runShellFn
		t.Cleanup(func() { runShellFn = orig })
		runShellFn = func(context.Context, string, string) error { return fmt.Errorf("hook failed") }
		err := activate(t.Context(), runeKind, dir, activation{source: SourceInfo{Type: sourceTypeLocal}, hook: "exit 1", hookName: "install"})
		if err == nil || !strings.Contains(err.Error(), "running install hook") {
			t.Fatalf("error = %v, want install hook failure", err)
		}
	})

	t.Run("move dir rename success", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		dst := filepath.Join(dir, "dst")
		if err := os.MkdirAll(src, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, "file"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := moveDir(src, dst); err != nil {
			t.Fatalf("moveDir() error: %v", err)
		}
		if _, err := os.Stat(filepath.Join(dst, "file")); err != nil {
			t.Fatalf("moved file missing: %v", err)
		}
	})

	t.Run("extract tar rejects invalid gzip", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "bad.tgz")
		if err := os.WriteFile(path, []byte("not gzip"), 0o600); err != nil {
			t.Fatal(err)
		}
		if extractTarGz(path, filepath.Join(dir, "dest")) == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func writeTestManifest(t *testing.T, dir, name, version string) {
	t.Helper()
	manifest := &PluginManifest{
		APIVersion:       SupportedAPIVersion,
		Name:             name,
		Version:          version,
		ShortDescription: name,
		Command:          name,
		Examples:         []string{"arc " + name},
	}
	if err := plugintest.WriteManifest(filepath.Join(dir, ManifestFileName), manifest); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestInstall_Local_AlreadyExists(t *testing.T) {
	srcDir := t.TempDir()
	pluginDir := filepath.Join(srcDir, "my-rune")
	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		t.Fatal(err)
	}
	manifest := &PluginManifest{
		APIVersion:       SupportedAPIVersion,
		Name:             "my-rune",
		Version:          "1.0.0",
		ShortDescription: "Test rune",
		Command:          "my-rune",
		Examples:         []string{"arc my-rune"},
	}
	if err := plugintest.WriteManifest(filepath.Join(pluginDir, ManifestFileName), manifest); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "my-rune"), []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}

	destDir := t.TempDir()

	// First install
	if _, err := Install(t.Context(), pluginDir, destDir, InstallOpts{}); err != nil {
		t.Fatalf("first install error: %v", err)
	}

	// Second install without force should fail
	_, err := Install(t.Context(), pluginDir, destDir, InstallOpts{})
	if err == nil {
		t.Fatal("expected error for duplicate install")
	}

	// With force should succeed
	_, err = Install(t.Context(), pluginDir, destDir, InstallOpts{Force: true})
	if err != nil {
		t.Fatalf("force install error: %v", err)
	}
}

func TestInstall_Local_WithHook(t *testing.T) {
	srcDir := t.TempDir()
	pluginDir := filepath.Join(srcDir, "hook-rune")
	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		t.Fatal(err)
	}

	manifest := &PluginManifest{
		APIVersion:       SupportedAPIVersion,
		Name:             "hook-rune",
		Version:          "1.0.0",
		ShortDescription: "Rune with hook",
		Command:          "hook-rune",
		Examples:         []string{"arc hook-rune"},
		Hooks:            &Hooks{Install: "touch installed.marker"},
	}
	if err := plugintest.WriteManifest(filepath.Join(pluginDir, ManifestFileName), manifest); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "hook-rune"), []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}

	destDir := t.TempDir()
	_, err := Install(t.Context(), pluginDir, destDir, InstallOpts{})
	if err != nil {
		t.Fatalf("Install error: %v", err)
	}

	// Check hook ran
	markerPath := filepath.Join(destDir, "hook-rune", "installed.marker")
	if _, err := os.Stat(markerPath); err != nil {
		t.Errorf("install hook did not run: marker file not found: %v", err)
	}
}

func TestRemove(t *testing.T) {
	dir := t.TempDir()
	createTestPlugin(t, dir, "removable", "removable")

	if err := Remove("removable", dir); err != nil {
		t.Fatalf("Remove error: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "removable")); !os.IsNotExist(err) {
		t.Error("plugin directory should be removed")
	}
}

func TestRemove_NotFound(t *testing.T) {
	dir := t.TempDir()
	err := Remove("nonexistent", dir)
	if err == nil {
		t.Fatal("expected error for nonexistent plugin")
	}
}

func TestCompareSemver(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"1.0.1", "1.0.0", 1},
		{"1.0.0", "1.0.1", -1},
		{"2.0.0", "1.9.9", 1},
		{"1.9.9", "2.0.0", -1},
		{"1.2.0", "1.1.9", 1},
		{"1.1.9", "1.2.0", -1},
		{"v1.0.0", "1.0.0", 0},
		{"1.0.0-beta", "1.0.0-alpha", 1},
	}

	for _, tc := range tests {
		t.Run(tc.a+"_vs_"+tc.b, func(t *testing.T) {
			got := compareSemver(tc.a, tc.b)
			if got != tc.want {
				t.Errorf("compareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

func TestUpdateFromLocal(t *testing.T) {
	// Create source with newer version
	srcDir := t.TempDir()
	pluginDir := filepath.Join(srcDir, "updatable")
	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		t.Fatal(err)
	}
	srcManifest := &PluginManifest{
		APIVersion:       SupportedAPIVersion,
		Name:             "updatable",
		Version:          "2.0.0",
		ShortDescription: "Updated rune",
		Command:          "updatable",
		Examples:         []string{"arc updatable"},
	}
	if err := plugintest.WriteManifest(filepath.Join(pluginDir, ManifestFileName), srcManifest); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "updatable"), []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}

	// Create installed version
	destDir := t.TempDir()
	installedDir := filepath.Join(destDir, "updatable")
	if err := os.MkdirAll(installedDir, 0755); err != nil {
		t.Fatal(err)
	}
	installedManifest := &PluginManifest{
		APIVersion:       SupportedAPIVersion,
		Name:             "updatable",
		Version:          "1.0.0",
		ShortDescription: "Installed rune",
		Command:          "updatable",
		Examples:         []string{"arc updatable"},
		Source:           &SourceInfo{Type: sourceTypeLocal, LocalPath: pluginDir},
	}
	if err := plugintest.WriteManifest(filepath.Join(installedDir, ManifestFileName), installedManifest); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(installedDir, "updatable"), []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatal(err)
	}

	result, err := Update(t.Context(), "updatable", destDir)
	if err != nil {
		t.Fatalf("Update error: %v", err)
	}

	if result.UpToDate {
		t.Error("expected update, got up-to-date")
	}
	if result.OldVersion != "1.0.0" {
		t.Errorf("OldVersion = %q, want %q", result.OldVersion, "1.0.0")
	}
	if result.NewVersion != "2.0.0" {
		t.Errorf("NewVersion = %q, want %q", result.NewVersion, "2.0.0")
	}
}

func TestUpdate_NoSource(t *testing.T) {
	dir := t.TempDir()
	createTestPlugin(t, dir, "no-source", "no-source")

	result, err := Update(t.Context(), "no-source", dir)
	if err != nil {
		t.Fatalf("Update error: %v", err)
	}
	if !result.Skipped {
		t.Error("expected Skipped for plugin with no source")
	}
}

func TestInstallHelperRemainingErrorEdges(t *testing.T) {
	t.Run("install plugin directory creation error", func(t *testing.T) {
		dir := t.TempDir()
		orig := osMkdirAll
		t.Cleanup(func() { osMkdirAll = orig })
		osMkdirAll = func(string, os.FileMode) error { return fmt.Errorf("mkdir failed") }

		_, err := Install(t.Context(), filepath.Join(dir, "source"), filepath.Join(dir, "plugins"), InstallOpts{})
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("install invalid release source", func(t *testing.T) {
		dir := t.TempDir()
		_, err := Install(t.Context(), "not a valid source", filepath.Join(dir, "plugins"), InstallOpts{})
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("install local missing manifest", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		err := os.MkdirAll(src, 0o755)
		if err != nil {
			t.Fatal(err)
		}

		_, err = Install(t.Context(), src, filepath.Join(dir, "plugins"), InstallOpts{})
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("install local copy error", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		err := os.MkdirAll(src, 0o755)
		if err != nil {
			t.Fatal(err)
		}
		writeTestManifest(t, src, "copy-error", "1.0.0")
		pluginDirFile := filepath.Join(dir, "plugins-file")
		err = os.WriteFile(pluginDirFile, []byte("not a directory"), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		_, err = Install(t.Context(), src, pluginDirFile, InstallOpts{})
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}
