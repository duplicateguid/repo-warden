package plugin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	updName       = "upd"
	oldVersion    = "1.0.0"
	newVersion    = "2.0.0"
	testRepoURL   = "https://github.com/o/r.git"
	staleFileName = "stale"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func aspectYAML(name, version, extra string) string {
	return "apiVersion: arcanum.dev/v1\nname: " + name + "\nversion: " + version +
		"\nshortDescription: test\ntype: dashboard-widget\n" + extra
}

func writeRune(t *testing.T, dir, name, version, extra string) {
	t.Helper()
	writeFile(t, filepath.Join(dir, ManifestFileName), "apiVersion: arcanum.dev/v1\nname: "+name+
		"\nversion: "+version+"\nshortDescription: test\ncommand: "+name+"\nexamples:\n  - arc "+name+"\n"+extra)
}

// installedWithSource writes an installed rune recorded as coming from source.
func installedWithSource(t *testing.T, root string, source SourceInfo, extra string) string {
	t.Helper()
	dir := filepath.Join(root, updName)
	writeRune(t, dir, updName, oldVersion, extra)
	writeFile(t, filepath.Join(dir, staleFileName), "old")
	if err := writeInstallMetadata(filepath.Join(dir, ManifestFileName), source, nil); err != nil {
		t.Fatal(err)
	}
	return dir
}

func stubShell(t *testing.T, err error) *[]string {
	t.Helper()
	var hooks []string
	orig := runShellFn
	t.Cleanup(func() { runShellFn = orig })
	runShellFn = func(_ context.Context, _, hook string) error {
		hooks = append(hooks, hook)
		return err
	}
	return &hooks
}

func TestAspectInstallAndUpdateFromAspectManifestOnly(t *testing.T) {
	source := filepath.Join(t.TempDir(), "src")
	writeFile(t, filepath.Join(source, AspectManifestFileName), aspectYAML(updName, oldVersion, "# keep me\n"))
	root := t.TempDir()

	manifest, err := InstallAspect(t.Context(), source, root, InstallOpts{})
	if err != nil {
		t.Fatalf("InstallAspect() error: %v", err)
	}
	if manifest.Source == nil || manifest.Source.LocalPath != source {
		t.Fatalf("Source = %+v", manifest.Source)
	}
	if err := SetAspectEnabled(root, updName, false); err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(source, AspectManifestFileName), aspectYAML(updName, newVersion, ""))
	result, err := UpdateAspect(t.Context(), updName, root)
	if err != nil {
		t.Fatalf("UpdateAspect() error: %v", err)
	}
	if result.NewVersion != newVersion || result.UpToDate {
		t.Fatalf("result = %+v", result)
	}
	got, err := ParseAspectManifest(filepath.Join(root, updName, AspectManifestFileName))
	if err != nil {
		t.Fatal(err)
	}
	if got.IsEnabled() || got.Source == nil || got.Source.LocalPath != source {
		t.Fatalf("enabled = %v, source = %+v", got.IsEnabled(), got.Source)
	}
}

func TestAspectInstallAndUpdateErrors(t *testing.T) {
	tests := []struct {
		name     string
		manifest string
	}{
		{name: "no aspect manifest"},
		{name: "invalid type", manifest: strings.Replace(aspectYAML(updName, oldVersion, ""), "dashboard-widget", "nope", 1)},
		{name: "escaping entrypoint", manifest: aspectYAML(updName, oldVersion, "entrypoint: ../x.js\n")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			source := t.TempDir()
			writeRune(t, source, updName, oldVersion, "")
			if tc.manifest != "" {
				writeFile(t, filepath.Join(source, AspectManifestFileName), tc.manifest)
			}
			if _, err := InstallAspect(t.Context(), source, t.TempDir(), InstallOpts{}); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestUpdateAspectWithoutSourceSkips(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, updName, AspectManifestFileName), aspectYAML(updName, oldVersion, "entrypoint: inline\n"))
	result, err := UpdateAspect(t.Context(), updName, root)
	if err != nil || !result.Skipped {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
}

func TestUpdateFromGitReclones(t *testing.T) {
	tests := []struct {
		name       string
		path       string // recorded SourceInfo.Path
		wholeRepo  bool   // installed directory has .git
		sourceDir  string // where the clone holds the plugin
		newVersion string
	}{
		{name: "recorded subdirectory", path: "projects/other", sourceDir: "projects/other", newVersion: newVersion},
		{name: "recorded root", path: repoRootSubdir, sourceDir: repoRootSubdir, newVersion: newVersion},
		{name: "unrecorded from-source install", sourceDir: "projects/upd", newVersion: newVersion},
		{name: "unrecorded whole-repository install", wholeRepo: true, sourceDir: repoRootSubdir, newVersion: newVersion},
		{name: "same version is still reinstalled", path: repoRootSubdir, sourceDir: repoRootSubdir, newVersion: oldVersion},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			source := SourceInfo{Type: sourceTypeGit, URL: testRepoURL, Ref: "v1", Path: tc.path}
			dir := installedWithSource(t, root, source, "enabled: false\n")
			if tc.wholeRepo {
				writeFile(t, filepath.Join(dir, ".git", "HEAD"), "ref")
			}
			hooks := stubShell(t, nil)
			orig := runGitFn
			t.Cleanup(func() { runGitFn = orig })
			runGitFn = func(_ context.Context, args ...string) (string, error) {
				if args[0] != "clone" || !slices.Contains(args, "v1") {
					return "", fmt.Errorf("unexpected git command %v", args)
				}
				writeRune(t, filepath.Join(args[len(args)-1], tc.sourceDir), updName, tc.newVersion, "hooks:\n  install: build\n")
				return "", nil
			}

			result, err := Update(t.Context(), updName, root)
			if err != nil {
				t.Fatalf("Update() error: %v", err)
			}
			if result.NewVersion != tc.newVersion || result.UpToDate != (tc.newVersion == oldVersion) {
				t.Fatalf("result = %+v", result)
			}
			got, _, err := LoadRune(root, updName)
			if err != nil {
				t.Fatal(err)
			}
			want := source
			want.Path = tc.sourceDir
			if got.Source == nil || *got.Source != want || got.IsEnabled() {
				t.Fatalf("source = %+v, enabled = %v", got.Source, got.IsEnabled())
			}
			if _, err := os.Stat(filepath.Join(dir, staleFileName)); !os.IsNotExist(err) {
				t.Errorf("old files were not replaced: %v", err)
			}
			if !slices.Equal(*hooks, []string{"build"}) {
				t.Errorf("hooks = %v", *hooks)
			}
		})
	}
}

func TestUpdateFailuresKeepTheInstalledPlugin(t *testing.T) {
	tests := []struct {
		name       string
		sourceName string
		hookErr    error
		cloneErr   error
		renameErr  error
		want       string
	}{
		{name: "clone fails", sourceName: updName, cloneErr: fmt.Errorf("boom"), want: "fetching updates"},
		{name: "renamed plugin", sourceName: "other", want: "now provides"},
		{name: "invalid manifest", want: "reading updated manifest"},
		{name: "update hook fails", sourceName: updName, hookErr: fmt.Errorf("boom"), want: "running update hook"},
		{name: "cannot set aside", sourceName: updName, renameErr: fmt.Errorf("boom"), want: "setting aside"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := installedWithSource(t, root, SourceInfo{Type: sourceTypeGit, URL: testRepoURL, Path: repoRootSubdir}, "")
			stubShell(t, tc.hookErr)
			origGit, origRename := runGitFn, osRename
			t.Cleanup(func() { runGitFn, osRename = origGit, origRename })
			if tc.renameErr != nil {
				osRename = func(string, string) error { return tc.renameErr }
			}
			runGitFn = func(_ context.Context, args ...string) (string, error) {
				writeRune(t, args[len(args)-1], tc.sourceName, newVersion, "hooks:\n  update: build\n")
				return "", tc.cloneErr
			}

			if _, err := Update(t.Context(), updName, root); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if _, err := os.Stat(filepath.Join(dir, staleFileName)); err != nil {
				t.Errorf("installed plugin was not kept: %v", err)
			}
			entries, err := os.ReadDir(root)
			if err != nil || len(entries) != 1 {
				t.Errorf("leftover entries: %v, %v", entries, err)
			}
		})
	}
}

func TestUpdateFromReleaseAndLocalSources(t *testing.T) {
	release := SourceInfo{Type: sourceTypeRelease, URL: testRepoURL}
	tests := []struct {
		name     string
		source   func(t *testing.T) SourceInfo
		release  string // version the release tarball provides
		ghErr    error
		wantSkip bool
		wantUpTo bool
	}{
		{name: "newer release", release: newVersion},
		{name: "same release", release: oldVersion, wantUpTo: true},
		{name: "no release", release: newVersion, ghErr: fmt.Errorf("gh failed"), wantSkip: true},
		{name: "unparsable release URL", wantSkip: true, source: func(*testing.T) SourceInfo {
			return SourceInfo{Type: sourceTypeRelease, URL: "not-a-git-url"}
		}},
		{name: "empty git URL", wantSkip: true, source: func(*testing.T) SourceInfo { return SourceInfo{Type: sourceTypeGit} }},
		{name: "empty local path", wantSkip: true, source: func(*testing.T) SourceInfo { return SourceInfo{Type: sourceTypeLocal} }},
		{name: "missing local path", wantSkip: true, source: func(t *testing.T) SourceInfo {
			return SourceInfo{Type: sourceTypeLocal, LocalPath: filepath.Join(t.TempDir(), "gone")}
		}},
		{name: "older local source", wantUpTo: true, source: func(t *testing.T) SourceInfo {
			dir := t.TempDir()
			writeRune(t, dir, updName, "0.9.0", "")
			return SourceInfo{Type: sourceTypeLocal, LocalPath: dir}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			setTestTempDir(t)
			source := release
			if tc.source != nil {
				source = tc.source(t)
			}
			root := t.TempDir()
			installedWithSource(t, root, source, "")
			stubRunCommandForReleaseTar(t, updName, tc.release)
			if tc.ghErr != nil {
				runCommandFn = func(context.Context, time.Duration, string, ...string) ([]byte, error) { return nil, tc.ghErr }
			}

			result, err := Update(t.Context(), updName, root)
			if err != nil {
				t.Fatalf("Update() error: %v", err)
			}
			if result.Skipped != tc.wantSkip || result.UpToDate != tc.wantUpTo {
				t.Fatalf("result = %+v", result)
			}
		})
	}
}

func TestDownloadFileFailsOnHTTPErrors(t *testing.T) {
	orig := runCommandFn
	t.Cleanup(func() { runCommandFn = orig })
	runCommandFn = func(_ context.Context, _ time.Duration, _ string, args ...string) ([]byte, error) {
		if !strings.HasPrefix(args[0], "-f") {
			t.Errorf("args = %v, want -f", args)
		}
		return []byte("404"), fmt.Errorf("exit status 22")
	}
	err := downloadFile(t.Context(), "https://example.test/a.tgz", filepath.Join(t.TempDir(), "a"))
	if err == nil || !strings.Contains(err.Error(), "failed: 404") {
		t.Fatalf("error = %v", err)
	}
}

func TestManagerListsAreSortedByName(t *testing.T) {
	names := []string{"delta", "alpha", "echo", "charlie", "bravo"}
	want := []string{"alpha", "bravo", "charlie", "delta", "echo"}
	runes, aspects := t.TempDir(), t.TempDir()
	for _, name := range names {
		writeRune(t, filepath.Join(runes, name), name, oldVersion, "")
		if err := os.WriteFile(filepath.Join(runes, name, name), nil, 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(aspects, name, AspectManifestFileName), aspectYAML(name, oldVersion, ""))
	}
	tests := []struct {
		name string
		got  func() []string
	}{
		{name: "runes", got: func() (out []string) {
			for _, p := range NewManager(runes).List() {
				out = append(out, p.Manifest.Name)
			}
			return out
		}},
		{name: "aspects", got: func() (out []string) {
			for _, a := range NewAspectManager(aspects).List() {
				out = append(out, a.Manifest.Name)
			}
			return out
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.got(); !slices.Equal(got, want) {
				t.Errorf("List() = %v, want %v", got, want)
			}
		})
	}
}

func TestAspectEntrypointContainment(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret")
	writeFile(t, outside, "secret")
	tests := []struct {
		name  string
		entry string
		link  string // symlink target for "link"
		ok    bool
	}{
		{name: "file inside", entry: "./dist/bundle.js", ok: true},
		{name: "inline", entry: "inline", ok: true},
		{name: "symlink inside", entry: "link", link: "dist/bundle.js", ok: true},
		{name: "absolute", entry: outside},
		{name: "parent traversal", entry: "../upd/dist/bundle.js"},
		{name: "symlink to outside file", entry: "link", link: outside},
		{name: "symlinked directory", entry: "link/secret", link: filepath.Dir(outside)},
		{name: "the aspect directory", entry: "."},
		{name: "missing file", entry: "nope.js"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), updName)
			writeFile(t, filepath.Join(dir, "dist", "bundle.js"), "js")
			writeFile(t, filepath.Join(dir, AspectManifestFileName), aspectYAML(updName, oldVersion, "entrypoint: "+tc.entry+"\n"))
			if tc.link != "" {
				if err := os.Symlink(tc.link, filepath.Join(dir, "link")); err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
			}
			_, err := discoverAspect(dir)
			if (err == nil) != tc.ok {
				t.Fatalf("discoverAspect() error = %v, want ok %v", err, tc.ok)
			}
		})
	}
}

func TestMinArcanumVersion(t *testing.T) {
	tests := []struct {
		name string
		host string
		min  string
		ok   bool
	}{
		{name: "unset minimum", host: "1.0.0", ok: true},
		{name: "new enough", host: "v1.2.0", min: "1.2.0", ok: true},
		{name: "too old", host: "1.1.9", min: "1.2.0"},
		{name: "development build", host: "dev", min: "9.0.0", ok: true},
		{name: "unset host", min: "9.0.0", ok: true},
		{name: "malformed minimum", host: "1.0.0", min: "latest"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			orig := hostVersion
			t.Cleanup(func() { hostVersion = orig })
			SetHostVersion(tc.host)
			dir := t.TempDir()
			extra := ""
			if tc.min != "" {
				extra = "minArcanumVersion: " + tc.min + "\n"
			}
			writeRune(t, dir, updName, oldVersion, extra)
			_, err := ParseManifest(filepath.Join(dir, ManifestFileName))
			if (err == nil) != tc.ok {
				t.Fatalf("ParseManifest() error = %v, want ok %v", err, tc.ok)
			}
		})
	}
}

func TestLoadRune(t *testing.T) {
	root := t.TempDir()
	writeRune(t, filepath.Join(root, updName), updName, oldVersion, "")
	tests := []struct {
		name string
		arg  string
		ok   bool
	}{
		{name: "installed", arg: updName, ok: true},
		{name: "missing", arg: "nope"},
		{name: "traversal", arg: "../" + updName},
		{name: "empty", arg: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := LoadRune(root, tc.arg)
			if (err == nil) != tc.ok {
				t.Fatalf("LoadRune(%q) error = %v", tc.arg, err)
			}
		})
	}
}

func TestDiscoverWarnsOnlyAboutBrokenPlugins(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "not-a-plugin", "readme"), "")
	writeFile(t, filepath.Join(root, "broken", ManifestFileName), "name: [")
	var warned []any
	orig := logWarnFn
	t.Cleanup(func() { logWarnFn = orig })
	SetWarnLogger(func(_ string, keyvals ...any) { warned = append(warned, keyvals[1]) })
	if _, err := Discover(root); err != nil {
		t.Fatal(err)
	}
	if len(warned) != 1 || warned[0] != filepath.Join(root, "broken") {
		t.Errorf("warned = %v", warned)
	}
}
