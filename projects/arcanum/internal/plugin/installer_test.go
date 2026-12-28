package plugin

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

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

func TestCloneRepoUsesInjectedGit(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		runErr  error
		wantArg string
		wantErr bool
	}{
		{name: "without ref", wantArg: "clone --depth 1 -- https://github.com/o/r dest"},
		{name: "with ref", ref: "v1.2.3", wantArg: "clone --depth 1 --branch v1.2.3 -- https://github.com/o/r dest"},
		{name: "git error", runErr: fmt.Errorf("boom"), wantArg: "clone --depth 1 -- https://github.com/o/r dest", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			orig := runGitFn
			t.Cleanup(func() { runGitFn = orig })
			var got string
			runGitFn = func(_ context.Context, args ...string) (string, error) {
				got = strings.Join(args, " ")
				return "", tc.runErr
			}
			err := cloneRepo(t.Context(), "https://github.com/o/r", tc.ref, "dest")
			if tc.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.wantArg {
				t.Fatalf("args = %q, want %q", got, tc.wantArg)
			}
		})
	}
}

func TestFetchReleaseAssetUsesGitHubCLIOutput(t *testing.T) {
	expectedName := "arc-rune-demo-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
	tests := []struct {
		name       string
		tag        string
		pluginName string
		output     string
		runErr     error
		wantURL    string
		wantErr    bool
	}{
		{name: "latest release", output: expectedName + " https://example.test/asset.tgz\n", wantURL: "https://example.test/asset.tgz"},
		{name: "tagged release", tag: "v1.0.0", output: expectedName + " https://example.test/tag.tgz\n", wantURL: "https://example.test/tag.tgz"},
		{name: "plugin scoped release", pluginName: "demo", output: expectedName + " https://example.test/plugin.tgz\n", wantURL: "https://example.test/plugin.tgz"},
		{name: "command error", runErr: fmt.Errorf("gh failed"), wantErr: true},
		{name: "no matching asset", output: "notes.txt https://example.test/notes.txt\n", wantErr: true},
		{name: "malformed line skipped", output: "bad-line\n" + expectedName + " https://example.test/good.tgz\n", wantURL: "https://example.test/good.tgz"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			orig := runCommandFn
			t.Cleanup(func() { runCommandFn = orig })
			runCommandFn = func(_ context.Context, _ time.Duration, name string, args ...string) ([]byte, error) {
				if name != "gh" {
					t.Fatalf("command = %q, want gh", name)
				}
				return []byte(tc.output), tc.runErr
			}
			url, asset, err := fetchReleaseAsset(t.Context(), runeKind, "owner", "repo", tc.tag, tc.pluginName)
			if tc.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantURL != "" && url != tc.wantURL {
				t.Fatalf("url = %q, want %q", url, tc.wantURL)
			}
			if tc.wantURL != "" && asset != expectedName {
				t.Fatalf("asset = %q, want %q", asset, expectedName)
			}
		})
	}
}

func TestDownloadFileUsesCurl(t *testing.T) {
	tests := []struct {
		name    string
		runErr  error
		wantErr bool
	}{
		{name: "success"},
		{name: "error", runErr: fmt.Errorf("curl failed"), wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			orig := runCommandFn
			t.Cleanup(func() { runCommandFn = orig })
			runCommandFn = func(_ context.Context, _ time.Duration, name string, args ...string) ([]byte, error) {
				if name != "curl" {
					t.Fatalf("command = %q, want curl", name)
				}
				got := strings.Join(args, " ")
				if !strings.Contains(got, "https://example.test/a.tgz") {
					t.Fatalf("args = %q, want URL", got)
				}
				return []byte("curl output"), tc.runErr
			}
			err := downloadFile(t.Context(), "https://example.test/a.tgz", filepath.Join(t.TempDir(), "a.tgz"))
			if tc.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestExtractTarGz(t *testing.T) {
	tests := []struct {
		name    string
		entries []tarEntry
		wantErr bool
		want    string
	}{
		{name: "extracts regular file", entries: []tarEntry{{name: "plugin/run.sh", body: "echo ok", mode: 0o755}}, want: "plugin/run.sh"},
		{name: "rejects traversal", entries: []tarEntry{{name: "../evil", body: "no", mode: 0o600}}, wantErr: true},
		{name: "ignores unsupported type", entries: []tarEntry{{name: "link", mode: 0o600, typeFlag: tar.TypeSymlink}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			tarPath := filepath.Join(dir, "plugin.tgz")
			writeTarGz(t, tarPath, tc.entries)
			dest := filepath.Join(dir, "dest")
			if err := os.MkdirAll(dest, 0o755); err != nil {
				t.Fatal(err)
			}
			err := extractTarGz(tarPath, dest)
			if tc.wantErr && err == nil {
				t.Fatal("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.want != "" {
				if _, err := os.Stat(filepath.Join(dest, tc.want)); err != nil {
					t.Fatalf("expected extracted file: %v", err)
				}
			}

		})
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

type tarEntry struct {
	name     string
	body     string
	mode     int64
	typeFlag byte
}

func writeTarGz(t *testing.T, path string, entries []tarEntry) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for _, entry := range entries {
		typeFlag := entry.typeFlag
		if typeFlag == 0 {
			typeFlag = tar.TypeReg
		}
		header := &tar.Header{
			Name:     entry.name,
			Mode:     entry.mode,
			Size:     int64(len(entry.body)),
			Typeflag: typeFlag,
		}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if entry.body != "" {
			if _, err := io.WriteString(tw, entry.body); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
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

func TestIsLocalPath(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"./path", true},
		{"/absolute/path", true},
		{"~/path", true},
		{"org/repo", false},
		{"name", false},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			got := isLocalPath(tc.input)
			if got != tc.want {
				t.Errorf("isLocalPath(%q) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}

func TestParseSource(t *testing.T) {
	tests := []struct {
		input   string
		wantURL string
		wantRef string
		wantErr bool
	}{
		{"org/repo", "https://github.com/org/repo.git", "", false},
		{"org/repo@v1.0", "https://github.com/org/repo.git", "v1.0", false},
		{"https://github.com/org/repo.git", "https://github.com/org/repo.git", "", false},
		{"https://github.com/org/repo.git@v2.0", "https://github.com/org/repo.git", "v2.0", false},
		{"git@github.com:org/repo.git", "git@github.com:org/repo.git", "", false},
		{"", "", "", true},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			url, ref, err := parseSource(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if url != tc.wantURL {
				t.Errorf("url = %q, want %q", url, tc.wantURL)
			}
			if ref != tc.wantRef {
				t.Errorf("ref = %q, want %q", ref, tc.wantRef)
			}
		})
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

func TestCopyDir(t *testing.T) {
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "file.txt"), []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sub", "nested.txt"), []byte("world"), 0644); err != nil {
		t.Fatal(err)
	}

	dst := filepath.Join(t.TempDir(), "copy")
	if err := copyDir(src, dst); err != nil {
		t.Fatalf("copyDir error: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dst, "file.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello" {
		t.Errorf("file.txt = %q, want %q", string(data), "hello")
	}

	data, err = os.ReadFile(filepath.Join(dst, "sub", "nested.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "world" {
		t.Errorf("sub/nested.txt = %q, want %q", string(data), "world")
	}
}

func TestInstallerFileHelperEdges(t *testing.T) {
	t.Run("move dir rename error", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		dst := filepath.Join(dir, "dst")
		if err := os.MkdirAll(src, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dst, "existing"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if moveDir(src, dst) == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("copy file source missing", func(t *testing.T) {
		dir := t.TempDir()
		err := copyFile(filepath.Join(dir, "missing"), filepath.Join(dir, "out"), 0o600)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("copy file destination is directory", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "src")
		if err := os.WriteFile(src, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if copyFile(src, dir, 0o600) == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("extract tar creates directory", func(t *testing.T) {
		dir := t.TempDir()
		tarPath := filepath.Join(dir, "plugin.tgz")
		writeTarGz(t, tarPath, []tarEntry{{name: "plugin-dir", mode: 0o755, typeFlag: tar.TypeDir}})
		dest := filepath.Join(dir, "dest")
		if err := extractTarGz(tarPath, dest); err != nil {
			t.Fatalf("extractTarGz() error: %v", err)
		}
		if info, err := os.Stat(filepath.Join(dest, "plugin-dir")); err != nil || !info.IsDir() {
			t.Fatalf("expected extracted directory, info=%v err=%v", info, err)
		}
	})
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

func TestCopyDirSkipsSpecialEntries(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, src string)
	}{
		{
			name: "symlink",
			setup: func(t *testing.T, src string) {
				t.Helper()
				target := filepath.Join(src, "target")
				err := os.WriteFile(target, []byte("x"), 0o600)
				if err != nil {
					t.Fatal(err)
				}
				err = os.Symlink(target, filepath.Join(src, "link"))
				if err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "fifo",
			setup: func(t *testing.T, src string) {
				t.Helper()
				err := syscall.Mkfifo(filepath.Join(src, "pipe"), 0o600)
				if err != nil {
					t.Fatal(err)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "src")
			dst := filepath.Join(dir, "dst")
			err := os.MkdirAll(src, 0o755)
			if err != nil {
				t.Fatal(err)
			}
			tc.setup(t, src)

			err = copyDir(src, dst)
			if err != nil {
				t.Fatalf("copyDir() error: %v", err)
			}
		})
	}
}

func TestExpandTilde(t *testing.T) {
	home, _ := os.UserHomeDir()

	tests := []struct {
		input string
		want  string
	}{
		{"~/foo", filepath.Join(home, "foo")},
		{"~", home},
		{"/absolute", "/absolute"},
		{"relative", "relative"},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			got := expandTilde(tc.input)
			if got != tc.want {
				t.Errorf("expandTilde(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
