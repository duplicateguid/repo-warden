package plugin

import (
	"archive/tar"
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

			_, err := Install(tc.source(t, dir), root, InstallOpts{Force: true})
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
	if _, err := Install(source, root, InstallOpts{}); err == nil {
		t.Fatal("expected error")
	}
	assertEntries(t, root)
	stubShell(t, nil)
	if _, err := Install(source, root, InstallOpts{}); err != nil {
		t.Fatalf("retry error: %v", err)
	}
}

func TestUpdateCopiesASymlinkedLocalSource(t *testing.T) {
	source, link, root := t.TempDir(), filepath.Join(t.TempDir(), "current"), t.TempDir()
	writeRune(t, source, updName, newVersion, "")
	symlink(t, source, link)
	dir := installedWithSource(t, root, SourceInfo{Type: sourceTypeLocal, LocalPath: link}, "")
	if _, err := Update(updName, root); err != nil {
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

func TestCopyTarget(t *testing.T) {
	src, dst := filepath.Join(t.TempDir(), "src"), filepath.Join(t.TempDir(), destName)
	tests := []struct {
		name string
		path string
		want string // empty means refused
	}{
		{name: "the source itself", path: src, want: dst},
		{name: "nested file", path: filepath.Join(src, "a", "b"), want: filepath.Join(dst, "a", "b")},
		{name: "name starting with dots", path: filepath.Join(src, "..a"), want: filepath.Join(dst, "..a")},
		{name: "parent", path: filepath.Dir(src)},
		{name: "sibling sharing the prefix", path: src + "-other"},
		{name: "unrelatable", path: "relative"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := copyTarget(src, dst, tc.path)
			if got != tc.want || (err == nil) != (tc.want != "") {
				t.Errorf("copyTarget() = %q, %v; want %q", got, err, tc.want)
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
	if _, err := Update(updName, root); err != nil {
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
	runShellFn = func(dir, _ string) error {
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
		if _, err := Update(updName, root); err == nil {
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
		_, err := Update(updName, root)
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
			_, err := Install(source, root, InstallOpts{})
			if err == nil || !strings.Contains(err.Error(), "already installed") {
				return fmt.Errorf("error = %v", err)
			}
			return nil
		}},
		{name: "update", call: func(root, _ string) error { _, err := Update(updName, root); return err }},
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

const (
	fromLocal        = "local"
	fromWholeClone   = "whole repository clone"
	fromSubdirectory = "repository subdirectory"
)

// installLinked installs, from the given kind of source, a rune holding a
// symlink called "entry" that points at target.
func installLinked(t *testing.T, sourceKind, target, root string) error {
	t.Helper()
	setTestTempDir(t)
	build := func(dir string) {
		writeRune(t, dir, updName, oldVersion, "")
		writeFile(t, filepath.Join(dir, "data"), "d")
		symlink(t, target, filepath.Join(dir, "entry"))
	}
	stubClone(t, func(dest string) {
		if sourceKind == fromSubdirectory {
			dest = filepath.Join(dest, projectSubdir(updName))
		}
		build(dest)
	})
	source, opts := "https://example.test/o/r.git", InstallOpts{}
	switch sourceKind {
	case fromLocal:
		source = t.TempDir()
		build(source)
	case fromSubdirectory:
		source, opts = updName, InstallOpts{FromSource: source}
	}
	_, err := Install(source, root, opts)
	return err
}

func TestSymlinksMustStayInsideThePlugin(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret")
	writeFile(t, outside, "secret")
	tests := []struct {
		name   string
		target string
		ok     bool
	}{
		{name: "relative inside", target: "data", ok: true},
		{name: "outside", target: outside},
		{name: "parent", target: ".."},
		{name: "dangling", target: "nothing"},
	}
	for _, sourceKind := range []string{fromLocal, fromWholeClone, fromSubdirectory} {
		for _, tc := range tests {
			t.Run(sourceKind+"/"+tc.name, func(t *testing.T) {
				root := t.TempDir()
				err := installLinked(t, sourceKind, tc.target, root)
				if tc.ok {
					assertFile(t, filepath.Join(root, updName, "entry"), "d")
					return
				}
				if err == nil || !strings.Contains(err.Error(), `"entry"`) {
					t.Fatalf("error = %v, want one naming the entry", err)
				}
				assertEntries(t, root)
			})
		}
	}
}

// stubClone replaces git, calling build with the destination of each clone, and
// returns the arguments of every git command.
func stubClone(t *testing.T, build func(dest string)) *[][]string {
	t.Helper()
	var calls [][]string
	orig := runGitFn
	t.Cleanup(func() { runGitFn = orig })
	runGitFn = func(args ...string) (string, error) {
		calls = append(calls, args)
		if args[0] == "clone" {
			build(args[len(args)-1])
		}
		return "", nil
	}
	return &calls
}

func TestRepositorySubdirectoryMayNotLeaveTheClone(t *testing.T) {
	outside := t.TempDir()
	writeRune(t, filepath.Join(outside, updName), updName, oldVersion, "")
	stubClone(t, func(dest string) { symlink(t, outside, filepath.Join(dest, "projects")) })
	_, err := Install(updName, t.TempDir(), InstallOpts{FromSource: "o/r"})
	if err == nil || !strings.Contains(err.Error(), "invalid repository subdirectory") {
		t.Fatalf("error = %v", err)
	}
}

func TestRecordedSubdirectoryIsChecked(t *testing.T) {
	for _, path := range []string{"../other", "/etc"} {
		t.Run(path, func(t *testing.T) {
			root := t.TempDir()
			installedWithSource(t, root, SourceInfo{Type: sourceTypeGit, URL: testRepoURL, Path: path}, "")
			calls := stubClone(t, func(string) {})
			_, err := Update(updName, root)
			if err == nil || !strings.Contains(err.Error(), "invalid repository subdirectory") || len(*calls) != 0 {
				t.Fatalf("error = %v, git calls = %v", err, *calls)
			}
		})
	}
}

func TestCloneRepoValidatesBeforeRunningGit(t *testing.T) {
	tests := []struct{ name, url, ref string }{
		{name: "option as URL", url: "--upload-pack=x"},
		{name: "unsupported transport", url: "file:///etc"},
		{name: "remote helper", url: "ext::sh -c x"},
		{name: "unencrypted transport", url: "http://example.com/o/r"},
		{name: "option as ref", url: testRepoURL, ref: "-x"},
		{name: "traversing ref", url: testRepoURL, ref: "a/../b"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := stubClone(t, func(string) {})
			if err := cloneRepo(tc.url, tc.ref, destName); err == nil || len(*calls) != 0 {
				t.Fatalf("error = %v, git calls = %v", err, *calls)
			}
		})
	}
}

func TestBadRefNeverReachesTheAPI(t *testing.T) {
	orig := runCommandFn
	t.Cleanup(func() { runCommandFn = orig })
	runCommandFn = func(_ string, args ...string) ([]byte, error) {
		t.Errorf("API called: %v", args)
		return nil, nil
	}
	const ref = "../../x"
	if _, _, err := fetchReleaseAsset(runeKind, "o", "r", ref, ""); err == nil {
		t.Error("fetchReleaseAsset() accepted the ref")
	}
	if _, err := Install("o/r@"+ref, t.TempDir(), InstallOpts{}); err == nil {
		t.Error("Install() accepted the ref")
	}
	if _, _, err := fetchReleaseAsset(runeKind, "o", "r", "", ".."); err == nil {
		t.Error("fetchReleaseAsset() accepted the plugin name")
	}
}

func TestOnlyGitHubReleasesAreUsed(t *testing.T) {
	tests := []struct {
		url  string
		want string // owner/repository, "" when releases must not be used
	}{
		{url: "https://github.com/org/repo.git", want: "org/repo"},
		{url: "git@github.com:org/repo.git", want: "org/repo"},
		{url: "ssh://git@github.com/org/repo/", want: "org/repo"},
		{url: "https://gitlab.com/org/repo.git"},
		{url: "git@example.test:org/repo.git"},
		{url: "https://github.com.example.test/org/repo"},
		{url: "https://github.com/group/sub/repo"},
		{url: "https://github.com/../repo"},
		{url: "https://github.com/org/re%3Fpo"},
		{url: "://bad"},
	}
	for _, tc := range tests {
		t.Run(tc.url, func(t *testing.T) {
			org, repo, ok := githubRepo(tc.url)
			got := ""
			if ok {
				got = org + "/" + repo
			}
			if got != tc.want {
				t.Errorf("githubRepo() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestOtherHostsAreClonedDirectly(t *testing.T) {
	orig := runCommandFn
	t.Cleanup(func() { runCommandFn = orig })
	runCommandFn = func(name string, args ...string) ([]byte, error) {
		t.Errorf("%s called: %v", name, args)
		return nil, errors.New("unexpected")
	}
	stubClone(t, func(dest string) { writeRune(t, dest, updName, oldVersion, "") })
	root := t.TempDir()
	if _, err := Install("https://gitlab.com/org/repo.git", root, InstallOpts{}); err != nil {
		t.Fatal(err)
	}
	installedWithSource(t, root, SourceInfo{Type: sourceTypeRelease, URL: "https://gitlab.com/org/repo.git"}, "")
	if result, err := Update(updName, root); err != nil || !result.Skipped {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
}

func TestParseSourceWithUserinfo(t *testing.T) {
	tests := []struct{ source, url, ref string }{
		{source: "ssh://git@github.com/org/repo.git", url: "ssh://git@github.com/org/repo.git"},
		{source: "ssh://git@github.com/org/repo.git@v1", url: "ssh://git@github.com/org/repo.git", ref: "v1"},
		{source: "https://user:secret@host/team/tool.git", url: "https://user:secret@host/team/tool.git"},
		{source: "https://user:secret@host/team/tool.git@release/1", url: "https://user:secret@host/team/tool.git", ref: "release/1"},
		{source: "https://host", url: "https://host"},
		{source: "deploy@host:team/tool.git@v2", url: "deploy@host:team/tool.git", ref: "v2"},
		{source: "git@host:org/repo", url: "git@host:org/repo"},
	}
	for _, tc := range tests {
		t.Run(tc.source, func(t *testing.T) {
			url, ref, err := parseSource(tc.source)
			if err != nil || url != tc.url || ref != tc.ref {
				t.Errorf("parseSource() = %q, %q, %v", url, ref, err)
			}
		})
	}
}

func TestRecordableURL(t *testing.T) {
	tests := []struct{ url, want string }{
		{url: "https://user:secret@host/r.git", want: "https://host/r.git"},
		{url: "https://token@host/r.git", want: "https://host/r.git"},
		{url: "ssh://git:secret@host/r.git", want: "ssh://git@host/r.git"},
		{url: "ssh://git@host/r.git", want: "ssh://git@host/r.git"},
		{url: "git@host:o/r", want: "git@host:o/r"},
		{url: "https://host/r", want: "https://host/r"},
		{url: "https://u:p@[bad", want: "https://[bad"},
		{url: "", want: ""},
	}
	for _, tc := range tests {
		t.Run(tc.url, func(t *testing.T) {
			if got := recordableURL(tc.url); got != tc.want {
				t.Errorf("recordableURL() = %q, want %q", got, tc.want)
			}
		})
	}
}

const (
	testSecret  = "s3cr3t"
	testCredURL = "https://user:" + testSecret + "@host.test/team/tool.git"
)

func assertNoSecret(t *testing.T, errs ...error) {
	t.Helper()
	for _, err := range errs {
		if err == nil || strings.Contains(err.Error(), testSecret) {
			t.Errorf("error = %v, want one without the password", err)
		}
	}
}

func TestCredentialsAreNotRecorded(t *testing.T) {
	setTestTempDir(t)
	calls := stubClone(t, func(dest string) { writeRune(t, dest, updName, oldVersion, "") })
	root := t.TempDir()
	if _, err := Install(testCredURL, root, InstallOpts{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, updName, ManifestFileName))
	if err != nil || strings.Contains(string(data), testSecret) || !strings.Contains(string(data), "host.test") {
		t.Errorf("manifest = %s, %v", data, err)
	}
	last := (*calls)[len(*calls)-1]
	if !slices.Contains(last, "set-url") || strings.Contains(last[len(last)-1], testSecret) {
		t.Errorf("clone configuration not cleaned: %v", last)
	}
}

func TestCredentialsAreNotReported(t *testing.T) {
	leak := fmt.Errorf("fatal: %s", testCredURL)
	failures := map[string]string{"clone fails": "clone", "remote cannot be cleaned": "-C"}
	for name, failing := range failures {
		t.Run(name, func(t *testing.T) {
			orig := runGitFn
			t.Cleanup(func() { runGitFn = orig })
			runGitFn = func(args ...string) (string, error) {
				if args[0] == failing {
					return "", leak
				}
				return "", nil
			}
			root := t.TempDir()
			installedWithSource(t, root, SourceInfo{Type: sourceTypeGit, URL: testCredURL, Path: repoRootSubdir}, "")
			_, installErr := Install(testCredURL, t.TempDir(), InstallOpts{})
			_, updateErr := Update(updName, root)
			assertNoSecret(t, installErr, updateErr)
		})
	}

	t.Run("unparsable", func(t *testing.T) {
		_, err := Install("https://user:"+testSecret+"@[bad", t.TempDir(), InstallOpts{})
		assertNoSecret(t, err)
	})
}

// stubReleases replaces gh, recording the release endpoints and filters asked for.
func stubReleases(t *testing.T, tagged, latest string) (paths, filters *[]string) {
	t.Helper()
	paths, filters = new([]string), new([]string)
	orig := runCommandFn
	t.Cleanup(func() { runCommandFn = orig })
	runCommandFn = func(_ string, args ...string) ([]byte, error) {
		path := strings.TrimPrefix(args[1], "repos/o/r/releases")
		*paths, *filters = append(*paths, path), append(*filters, args[3])
		if path == "/latest" {
			return []byte(latest), nil
		}
		return []byte(tagged), nil
	}
	return paths, filters
}

func TestReleaseAssetsByKind(t *testing.T) {
	rune1 := releaseAssetName("one")
	rune2 := releaseAssetName("two")
	aspect := strings.Replace(rune1, "arc-rune-", "arc-aspect-", 1)
	listing := func(names ...string) string {
		var lines []string
		for _, n := range names {
			lines = append(lines, n+" https://example.test/"+n)
		}
		return strings.Join(lines, "\n")
	}
	tests := []struct {
		name     string
		kind     pluginKind
		plugin   string
		tagged   string // reply for the prefixed releases
		latest   string
		want     string
		wantErr  error
		wantJQ   string
		wantPath []string
	}{
		{name: "aspect asset", kind: aspectKind, latest: listing(rune1, aspect), want: aspect, wantPath: []string{"/latest"}},
		{name: "rune asset", kind: runeKind, latest: listing(aspect, rune1), want: rune1, wantPath: []string{"/latest"}},
		{name: "prefixed aspect tag", kind: aspectKind, plugin: "one", tagged: "aspects/one/v1\n" + listing(aspect),
			want: aspect, wantJQ: `startswith("aspects/one/")`, wantPath: []string{"?per_page=100"}},
		{name: "no prefixed tag", kind: runeKind, plugin: "one", latest: listing(rune1), want: rune1,
			wantJQ: `startswith("runes/one/")`, wantPath: []string{"?per_page=100", "/latest"}},
		{name: "prefixed release without assets", kind: runeKind, plugin: "one", tagged: "runes/one/v1",
			latest: listing(rune1), wantErr: errNoReleaseAsset, wantPath: []string{"?per_page=100"}},
		{name: "no asset of the kind", kind: aspectKind, latest: listing(rune1), wantErr: errNoReleaseAsset, wantPath: []string{"/latest"}},
		{name: "ambiguous", kind: runeKind, latest: listing(rune1, rune2), wantErr: errAmbiguousAsset, wantPath: []string{"/latest"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			paths, filters := stubReleases(t, tc.tagged, tc.latest)
			_, name, err := fetchReleaseAsset(tc.kind, "o", "r", "", tc.plugin)
			if !errors.Is(err, tc.wantErr) || name != tc.want {
				t.Fatalf("fetchReleaseAsset() = %q, %v", name, err)
			}
			if !slices.Equal(*paths, tc.wantPath) || !strings.Contains(strings.Join(*filters, " "), tc.wantJQ) {
				t.Errorf("paths = %v, filters = %v", *paths, *filters)
			}
		})
	}
}

func TestAmbiguousReleaseIsRefused(t *testing.T) {
	orig := runCommandFn
	t.Cleanup(func() { runCommandFn = orig })
	runCommandFn = func(string, ...string) ([]byte, error) {
		return []byte(releaseAssetName("one") + " u\n" + releaseAssetName("two") + " u"), nil
	}
	calls := stubClone(t, func(string) {})
	if _, err := Install("o/r", t.TempDir(), InstallOpts{}); !errors.Is(err, errAmbiguousAsset) || len(*calls) != 0 {
		t.Errorf("Install() error = %v, git = %v", err, *calls)
	}
	root := t.TempDir()
	installedWithSource(t, root, SourceInfo{Type: sourceTypeRelease, URL: testRepoURL}, "")
	if _, err := Update(updName, root); !errors.Is(err, errAmbiguousAsset) {
		t.Errorf("Update() error = %v", err)
	}
}

func TestTarRootEntry(t *testing.T) {
	tests := []struct {
		name  string
		entry tarEntry
		ok    bool
	}{
		{name: "root directory", entry: tarEntry{name: "./", mode: 0o755, typeFlag: tar.TypeDir}, ok: true},
		{name: "file at the root itself", entry: tarEntry{name: ".", body: "x", mode: 0o644}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tarName)
			writeTarGz(t, path, []tarEntry{tc.entry, {name: "./file", body: "x", mode: 0o644}})
			err := extractTarGz(path, filepath.Join(t.TempDir(), destName))
			if (err == nil) != tc.ok {
				t.Fatalf("extractTarGz() error = %v, want ok %v", err, tc.ok)
			}
		})
	}
}

func TestTarEntryContainment(t *testing.T) {
	const (
		body       = "x"
		parentEvil = "../evil"
	)
	tests := []struct {
		name  string
		entry tarEntry
		want  string // path below the parent of the destination; empty means refused
	}{
		{name: "normal file", entry: tarEntry{name: "plugin/run.sh"}, want: "dest/plugin/run.sh"},
		{name: "inner dot-dot that stays inside", entry: tarEntry{name: "a/../b"}, want: "dest/b"},
		{name: "absolute path lands below the root", entry: tarEntry{name: "/abs/file"}, want: "dest/abs/file"},
		{name: "absolute path with dot-dot", entry: tarEntry{name: "/../evil"}},
		{name: "parent file", entry: tarEntry{name: parentEvil}},
		{name: "nested escape", entry: tarEntry{name: "a/../../evil"}},
		{name: "sibling sharing the root's prefix", entry: tarEntry{name: "../dest-evil/file"}},
		{name: "parent directory", entry: tarEntry{name: parentEvil, typeFlag: tar.TypeDir}},
		{name: "symlink at the root itself", entry: tarEntry{name: ".", typeFlag: tar.TypeSymlink}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tarName)
			tc.entry.mode = 0o755
			if tc.entry.typeFlag == 0 {
				tc.entry.body = body
			}
			writeTarGz(t, path, []tarEntry{tc.entry})
			parent := t.TempDir()
			err := extractTarGz(path, filepath.Join(parent, destName))
			if tc.want != "" {
				got, readErr := os.ReadFile(filepath.Join(parent, tc.want))
				if err != nil || readErr != nil || string(got) != body {
					t.Fatalf("extractTarGz() error = %v, file = %q, %v", err, got, readErr)
				}
				return
			}
			if err == nil {
				t.Fatal("extractTarGz() accepted an entry outside the root")
			}
			left, readErr := os.ReadDir(parent)
			if readErr != nil || len(left) != 0 {
				t.Errorf("refused entry left %v, %v", left, readErr)
			}
		})
	}
}

func TestTarEntryConflicts(t *testing.T) {
	const taken = "taken"
	file := tarEntry{name: taken, body: "x", mode: 0o644}
	tests := []struct {
		name    string
		entries []tarEntry
	}{
		{name: "parent is a file", entries: []tarEntry{file, {name: taken + "/child", mode: 0o644}}},
		{name: "file over a directory", entries: []tarEntry{{name: taken, mode: 0o755, typeFlag: tar.TypeDir}, file}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tarName)
			writeTarGz(t, path, tc.entries)
			if err := extractTarGz(path, filepath.Join(t.TempDir(), destName)); err == nil {
				t.Fatal("extractTarGz() ignored the conflict")
			}
		})
	}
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
			install: func() error { _, err := m.Install(source, InstallOpts{Force: true}); return err },
			remove:  func() error { return m.Remove("other") },
			update:  func() error { _, err := m.Update("other"); return err },
			disable: func() error { return m.SetEnabled("other", false) },
		}
	}
	aspectManager := func(root, source string) manager {
		m := NewAspectManager(root)
		return manager{
			install: func() error { _, err := m.Install(source, InstallOpts{Force: true}); return err },
			remove:  func() error { return m.Remove("other") },
			update:  func() error { _, err := m.Update("other"); return err },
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
				runShellFn = func(string, string) error {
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
