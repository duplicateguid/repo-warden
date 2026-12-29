package plugin

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	keepName = "keep.txt"
	keepBody = "installed"
	tarName  = "a.tgz"
	destName = "dest"
)

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

// installedRune writes an installed rune holding a file that must survive.
func installedRune(t *testing.T, root string) string {
	t.Helper()
	dir := filepath.Join(root, updName)
	writeRune(t, dir, updName, oldVersion, "")
	writeFile(t, filepath.Join(dir, keepName), keepBody)
	return dir
}

func assertFile(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Errorf("%s = %q, %v; want %q", path, got, err, want)
	}
}

func assertEntries(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if !slices.Equal(got, want) {
		t.Errorf("entries of %s = %v, want %v", dir, got, want)
	}
}

func TestForceInstallKeepsAWorkingPlugin(t *testing.T) {
	tests := []struct {
		name    string
		source  func(t *testing.T, installed string) string
		hookErr error
		wantErr bool
		keeps   bool // the installed files are still there afterwards
	}{
		{name: "source is the install directory", keeps: true,
			source: func(_ *testing.T, installed string) string { return installed }},
		{name: "source is a symlink to a plugin", source: func(t *testing.T, _ string) string {
			real, link := t.TempDir(), filepath.Join(t.TempDir(), "link")
			writeRune(t, real, updName, newVersion, "")
			symlink(t, real, link)
			return link
		}},
		{name: "manifest is a symlink inside the source", source: func(t *testing.T, _ string) string {
			dir := t.TempDir()
			writeRune(t, filepath.Join(dir, "meta"), updName, newVersion, "")
			symlink(t, filepath.Join("meta", ManifestFileName), filepath.Join(dir, ManifestFileName))
			return dir
		}},
		{name: "manifest is a symlink out of the source", wantErr: true, keeps: true,
			source: func(t *testing.T, _ string) string {
				other, dir := t.TempDir(), t.TempDir()
				writeRune(t, other, updName, newVersion, "")
				symlink(t, filepath.Join(other, ManifestFileName), filepath.Join(dir, ManifestFileName))
				return dir
			}},
		{name: "install hook fails", hookErr: errors.New("boom"), wantErr: true, keeps: true,
			source: func(t *testing.T, _ string) string {
				dir := t.TempDir()
				writeRune(t, dir, updName, newVersion, "hooks:\n  install: build\n")
				return dir
			}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := installedRune(t, root)
			stubShell(t, tc.hookErr)

			_, err := Install(t.Context(), tc.source(t, dir), root, InstallOpts{Force: true})
			if (err != nil) != tc.wantErr {
				t.Fatalf("Install() error = %v, wantErr %v", err, tc.wantErr)
			}
			if _, err := ParseManifest(filepath.Join(dir, ManifestFileName)); err != nil {
				t.Errorf("no working plugin left: %v", err)
			}
			if tc.keeps {
				assertFile(t, filepath.Join(dir, keepName), keepBody)
			}
			if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
				t.Errorf("installed plugin must be a directory of its own: %v, %v", info, err)
			}
			assertEntries(t, root, updName)
		})
	}
}

func TestFailedFreshInstallCanBeRetried(t *testing.T) {
	source, root := t.TempDir(), t.TempDir()
	writeRune(t, source, updName, oldVersion, "hooks:\n  install: build\n")
	stubShell(t, errors.New("boom"))
	if _, err := Install(t.Context(), source, root, InstallOpts{}); err == nil {
		t.Fatal("expected error")
	}
	assertEntries(t, root)
	stubShell(t, nil)
	if _, err := Install(t.Context(), source, root, InstallOpts{}); err != nil {
		t.Fatalf("retry error: %v", err)
	}
}

func TestUpdateCopiesASymlinkedLocalSource(t *testing.T) {
	source, link, root := t.TempDir(), filepath.Join(t.TempDir(), "current"), t.TempDir()
	writeRune(t, source, updName, newVersion, "")
	symlink(t, source, link)
	dir := installedWithSource(t, root, SourceInfo{Type: sourceTypeLocal, LocalPath: link}, "")
	if _, err := Update(t.Context(), updName, root); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		t.Errorf("installed plugin must be a directory of its own: %v, %v", info, err)
	}
}

func TestLocalSourceIsResolvedOnceAndRecordedAsGiven(t *testing.T) {
	base := t.TempDir()
	real, link := filepath.Join(base, "real"), filepath.Join(base, "link")
	writeRune(t, real, updName, newVersion, "")
	symlink(t, real, link)
	t.Chdir(base)
	wantDir, err := filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	wantLink, err := filepath.Abs("link")
	if err != nil {
		t.Fatal(err)
	}

	for _, source := range []string{wantLink, "./link", "real/../link"} {
		t.Run(source, func(t *testing.T) {
			staged, err := stageLocal(source)
			if err != nil {
				t.Fatal(err)
			}
			if staged.dir != wantDir || staged.source.LocalPath != wantLink || staged.move {
				t.Errorf("stageLocal() = %+v, want a copy of %q recorded as %q", staged, wantDir, wantLink)
			}

			recorded := SourceInfo{Type: sourceTypeLocal, LocalPath: source}
			staged, err = stageLocalUpdate(updName, recorded)
			if err != nil || staged == nil {
				t.Fatalf("stageLocalUpdate() = %v, %v", staged, err)
			}
			if staged.dir != wantDir || staged.source != recorded || staged.move {
				t.Errorf("stageLocalUpdate() = %+v, want a copy of %q recorded as %+v", staged, wantDir, recorded)
			}
		})
	}
}

func TestInterruptedCleanUpKeepsTheNewCopy(t *testing.T) {
	source, root := t.TempDir(), t.TempDir()
	writeRune(t, source, updName, newVersion, "")
	dir := installedWithSource(t, root, SourceInfo{Type: sourceTypeLocal, LocalPath: source}, "")
	orig := osRemoveAll
	t.Cleanup(func() { osRemoveAll = orig })
	osRemoveAll = func(string) error { return errors.New("killed") }
	if _, err := Update(t.Context(), updName, root); err != nil {
		t.Fatal(err)
	}
	osRemoveAll = orig
	if err := recoverPlugin(dir); err != nil {
		t.Fatal(err)
	}
	got, _, err := LoadRune(root, updName)
	if err != nil || got.Version != newVersion {
		t.Fatalf("manifest = %+v, %v", got, err)
	}
	assertEntries(t, root, updName)
}

// hookLeavingReadOnlyDir makes a failed copy that cannot be deleted.
func hookLeavingReadOnlyDir(t *testing.T, root string) {
	t.Helper()
	orig := runShellFn
	t.Cleanup(func() {
		runShellFn = orig
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, _ error) error {
			if d != nil && d.IsDir() {
				_ = os.Chmod(path, 0o755)
			}
			return nil
		})
	})
	runShellFn = func(_ context.Context, dir, _ string) error {
		writeFile(t, filepath.Join(dir, "ro", "f"), "")
		if err := os.Chmod(filepath.Join(dir, "ro"), 0o500); err != nil {
			return err
		}
		return errors.New("hook failed")
	}
}

func TestRollbackNeverDeletesTheOnlyGoodCopy(t *testing.T) {
	local := func(t *testing.T) (string, string) {
		root, source := t.TempDir(), t.TempDir()
		writeRune(t, source, updName, newVersion, "hooks:\n  update: build\n")
		installedWithSource(t, root, SourceInfo{Type: sourceTypeLocal, LocalPath: source}, "")
		return root, filepath.Join(root, updName)
	}

	t.Run("failed copy cannot be deleted", func(t *testing.T) {
		root, dir := local(t)
		hookLeavingReadOnlyDir(t, root)
		if _, err := Update(t.Context(), updName, root); err == nil {
			t.Fatal("expected error")
		}
		assertFile(t, filepath.Join(dir, staleFileName), "old")
	})

	t.Run("previous copy cannot be restored", func(t *testing.T) {
		root, dir := local(t)
		stubShell(t, errors.New("boom"))
		orig := osRename
		t.Cleanup(func() { osRename = orig })
		osRename = func(from, to string) error {
			if filepath.Base(from) == previousName {
				return errors.New("no rename")
			}
			return orig(from, to)
		}
		_, err := Update(t.Context(), updName, root)
		kept, _ := filepath.Glob(filepath.Join(root, holdingPrefix+"*"))
		if len(kept) != 1 || err == nil || !strings.Contains(err.Error(), kept[0]) {
			t.Fatalf("kept = %v, error = %v", kept, err)
		}
		assertFile(t, filepath.Join(kept[0], previousName, staleFileName), "old")

		osRename = orig
		if err := recoverPlugin(dir); err != nil {
			t.Fatal(err)
		}
		assertFile(t, filepath.Join(dir, staleFileName), "old")
		assertEntries(t, root, updName)
	})
}

// seedInterrupted writes what an interrupted operation on dir leaves behind,
// next to another plugin's leftover, whose name it returns.
func seedInterrupted(t *testing.T, dir string, leftovers []string, installed string) string {
	t.Helper()
	for _, f := range leftovers {
		writeFile(t, filepath.Join(filepath.Dir(dir), holdingNamePrefix(dir)+"1", f), "previous")
	}
	if installed != "" {
		writeFile(t, filepath.Join(dir, keepName), installed)
	}
	other := holdingNamePrefix(dir+"-other") + "1"
	writeFile(t, filepath.Join(filepath.Dir(dir), other, previousName), "")
	return other
}

func TestInterruptedOperationsAreRecovered(t *testing.T) {
	tests := []struct {
		name      string
		leftovers []string // files inside the holding directory
		installed string   // content of the installed keep file, "" for none
		want      string   // content afterwards, "" for no plugin
		warns     bool
	}{
		{name: "half-written update", leftovers: []string{previousName + "/" + keepName}, installed: "half", want: "previous", warns: true},
		{name: "killed before placing", leftovers: []string{previousName + "/" + keepName}, want: "previous", warns: true},
		{name: "half-written fresh install", leftovers: []string{freshName}, installed: "half", warns: true},
		{name: "killed while staging", leftovers: []string{stagedName + "/" + keepName}, installed: keepBody, want: keepBody},
		{name: "killed during clean-up", leftovers: []string{doneName + "/" + keepName}, installed: keepBody, want: keepBody},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, updName)
			other := seedInterrupted(t, dir, tc.leftovers, tc.installed)
			var warned bool
			orig := logWarnFn
			t.Cleanup(func() { logWarnFn = orig })
			SetWarnLogger(func(string, ...any) { warned = true })

			if err := recoverPlugin(dir); err != nil {
				t.Fatal(err)
			}
			want := []string{other}
			if tc.want != "" {
				assertFile(t, filepath.Join(dir, keepName), tc.want)
				want = append(want, updName)
			}
			assertEntries(t, root, want...)
			if warned != tc.warns {
				t.Errorf("warned = %v, want %v", warned, tc.warns)
			}
		})
	}
}

func TestEveryOperationRecoversFirst(t *testing.T) {
	tests := []struct {
		name string
		call func(root, source string) error
	}{
		{name: "install", call: func(root, source string) error {
			_, err := Install(t.Context(), source, root, InstallOpts{})
			if err == nil || !strings.Contains(err.Error(), "already installed") {
				return fmt.Errorf("error = %v", err)
			}
			return nil
		}},
		{name: "update", call: func(root, _ string) error { _, err := Update(t.Context(), updName, root); return err }},
		{name: "remove", call: func(root, _ string) error { return Remove(updName, root) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root, source := t.TempDir(), t.TempDir()
			writeRune(t, source, updName, newVersion, "")
			holding := filepath.Join(root, holdingNamePrefix(filepath.Join(root, updName))+"1")
			writeRune(t, filepath.Join(holding, previousName), updName, oldVersion, "")
			if err := tc.call(root, source); err != nil {
				t.Fatal(err)
			}
			if pathExists(holding) {
				t.Error("leftover was not dealt with")
			}
		})
	}
}

func TestRecoveryLeavesARunningOperationAlone(t *testing.T) {
	root := t.TempDir()
	dir := installedRune(t, root)
	holding := filepath.Join(root, holdingNamePrefix(dir)+"1")
	writeFile(t, filepath.Join(holding, previousName, keepName), "previous")
	release, err := lockDir(holding)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := Remove(updName, root); err == nil || !strings.Contains(err.Error(), "in progress") {
		t.Fatalf("error = %v", err)
	}
	assertFile(t, filepath.Join(dir, keepName), keepBody)
}

func TestAspectEntrypointMustBeARegularFile(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret")
	writeFile(t, outside, "secret")
	tests := []struct {
		name  string
		entry string
		ok    bool
	}{
		{name: "file", entry: "dist/b.js", ok: true},
		{name: "not built yet", entry: "dist/later.js", ok: true},
		{name: "directory", entry: "dist"},
		{name: "symlink outside", entry: "link"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), updName)
			writeFile(t, filepath.Join(dir, "dist", "b.js"), "js")
			symlink(t, outside, filepath.Join(dir, "link"))
			writeFile(t, filepath.Join(dir, AspectManifestFileName), aspectYAML(updName, oldVersion, "entrypoint: "+tc.entry+"\n"))
			if _, err := loadAspectDir(dir); (err == nil) != tc.ok {
				t.Errorf("loadAspectDir() error = %v, want ok %v", err, tc.ok)
			}
			_, err := discoverAspect(dir)
			if wantOK := tc.ok && tc.entry == "dist/b.js"; (err == nil) != wantOK {
				t.Errorf("discoverAspect() error = %v, want ok %v", err, wantOK)
			}
		})
	}
}

func TestRuneCommandMayNotLeaveThePlugin(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"outside", "plugin/run"} {
		writeFile(t, filepath.Join(root, f), "")
		if err := os.Chmod(filepath.Join(root, f), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for command, ok := range map[string]bool{"run": true, "../outside": false} {
		m := &PluginManifest{Command: command}
		if _, err := m.ResolveCommand(filepath.Join(root, "plugin")); (err == nil) != ok {
			t.Errorf("ResolveCommand(%q) error = %v", command, err)
		}
	}
}

func TestVersionOrdering(t *testing.T) {
	// Oldest first.
	ordered := []string{"1.1.9", "1.2.0-alpha", "1.2.0-alpha.1", "1.2.0-alpha.beta", "1.2.0-beta.2",
		"1.2.0-beta.11", "1.2.0-rc1", "1.2.0", "1.2.1"}
	for i, a := range ordered {
		for j, b := range ordered {
			want := min(max(i-j, -1), 1)
			if got := compareSemver(a, b); got != want {
				t.Errorf("compareSemver(%q, %q) = %d, want %d", a, b, got, want)
			}
		}
	}
	if compareSemver("1.2.3+b", "1.2.3") != 0 || compareSemver("v1.2.3+b-1", "1.2.3+c") != 0 {
		t.Error("build metadata was not ignored")
	}
}

func TestManagersSerialiseChanges(t *testing.T) {
	type manager struct {
		install, remove, update, disable func() error
	}
	runeManager := func(root, source string) manager {
		m := NewManager(root)
		return manager{
			install: func() error { _, err := m.Install(t.Context(), source, InstallOpts{Force: true}); return err },
			remove:  func() error { return m.Remove("other") },
			update:  func() error { _, err := m.Update(t.Context(), "other"); return err },
			disable: func() error { return m.SetEnabled("other", false) },
		}
	}
	aspectManager := func(root, source string) manager {
		m := NewAspectManager(root)
		return manager{
			install: func() error { _, err := m.Install(t.Context(), source, InstallOpts{Force: true}); return err },
			remove:  func() error { return m.Remove("other") },
			update:  func() error { _, err := m.Update(t.Context(), "other"); return err },
			disable: func() error { return m.SetEnabled("other", false) },
		}
	}
	kinds := map[string]struct {
		build func(root, source string) manager
		write func(dir, name string)
	}{
		"runes": {runeManager, func(dir, name string) {
			writeRune(t, dir, name, oldVersion, "hooks:\n  install: build\n")
		}},
		"aspects": {aspectManager, func(dir, name string) {
			writeFile(t, filepath.Join(dir, AspectManifestFileName),
				aspectYAML(name, oldVersion, "hooks:\n  install: build\n"))
		}},
	}
	for kind, k := range kinds {
		for op, pick := range map[string]func(manager) func() error{
			"remove":  func(m manager) func() error { return m.remove },
			"update":  func(m manager) func() error { return m.update },
			"disable": func(m manager) func() error { return m.disable },
			"install": func(m manager) func() error { return m.install },
		} {
			t.Run(kind+"/"+op, func(t *testing.T) {
				root, source := t.TempDir(), t.TempDir()
				k.write(source, updName)
				k.write(filepath.Join(root, "other"), "other")
				m := k.build(root, source)

				entered, release := make(chan struct{}, 2), make(chan struct{})
				orig := runShellFn
				t.Cleanup(func() { runShellFn = orig })
				runShellFn = func(context.Context, string, string) error {
					entered <- struct{}{}
					<-release
					return nil
				}
				first, second := make(chan error, 1), make(chan error, 1)
				go func() { first <- m.install() }()
				<-entered
				go func() { second <- pick(m)() }()
				select {
				case err := <-second:
					t.Errorf("%s ran during an install: %v", op, err)
					second <- err
				case <-entered:
					t.Errorf("%s ran during an install", op)
				case <-time.After(100 * time.Millisecond):
				}
				close(release)
				if err := errors.Join(<-first, <-second); err != nil {
					t.Error(err)
				}
			})
		}
	}
}
