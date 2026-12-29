package plugin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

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
	_, err := Install(t.Context(), source, root, opts)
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
	runGitFn = func(_ context.Context, args ...string) (string, error) {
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
	_, err := Install(t.Context(), updName, t.TempDir(), InstallOpts{FromSource: "o/r"})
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
			_, err := Update(t.Context(), updName, root)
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
			if err := cloneRepo(t.Context(), tc.url, tc.ref, destName); err == nil || len(*calls) != 0 {
				t.Fatalf("error = %v, git calls = %v", err, *calls)
			}
		})
	}
}

func TestBadRefNeverReachesTheAPI(t *testing.T) {
	orig := runCommandFn
	t.Cleanup(func() { runCommandFn = orig })
	runCommandFn = func(_ context.Context, _ time.Duration, _ string, args ...string) ([]byte, error) {
		t.Errorf("API called: %v", args)
		return nil, nil
	}
	const ref = "../../x"
	if _, _, err := fetchReleaseAsset(t.Context(), runeKind, "o", "r", ref, ""); err == nil {
		t.Error("fetchReleaseAsset() accepted the ref")
	}
	if _, err := Install(t.Context(), "o/r@"+ref, t.TempDir(), InstallOpts{}); err == nil {
		t.Error("Install() accepted the ref")
	}
	if _, _, err := fetchReleaseAsset(t.Context(), runeKind, "o", "r", "", ".."); err == nil {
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
	runCommandFn = func(_ context.Context, _ time.Duration, name string, args ...string) ([]byte, error) {
		t.Errorf("%s called: %v", name, args)
		return nil, errors.New("unexpected")
	}
	stubClone(t, func(dest string) { writeRune(t, dest, updName, oldVersion, "") })
	root := t.TempDir()
	if _, err := Install(t.Context(), "https://gitlab.com/org/repo.git", root, InstallOpts{}); err != nil {
		t.Fatal(err)
	}
	installedWithSource(t, root, SourceInfo{Type: sourceTypeRelease, URL: "https://gitlab.com/org/repo.git"}, "")
	if result, err := Update(t.Context(), updName, root); err != nil || !result.Skipped {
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
	if _, err := Install(t.Context(), testCredURL, root, InstallOpts{}); err != nil {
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
			runGitFn = func(_ context.Context, args ...string) (string, error) {
				if args[0] == failing {
					return "", leak
				}
				return "", nil
			}
			root := t.TempDir()
			installedWithSource(t, root, SourceInfo{Type: sourceTypeGit, URL: testCredURL, Path: repoRootSubdir}, "")
			_, installErr := Install(t.Context(), testCredURL, t.TempDir(), InstallOpts{})
			_, updateErr := Update(t.Context(), updName, root)
			assertNoSecret(t, installErr, updateErr)
		})
	}

	t.Run("unparsable", func(t *testing.T) {
		_, err := Install(t.Context(), "https://user:"+testSecret+"@[bad", t.TempDir(), InstallOpts{})
		assertNoSecret(t, err)
	})
}

// stubReleases replaces gh, recording the release endpoints and filters asked for.
func stubReleases(t *testing.T, tagged, latest string) (paths, filters *[]string) {
	t.Helper()
	paths, filters = new([]string), new([]string)
	orig := runCommandFn
	t.Cleanup(func() { runCommandFn = orig })
	runCommandFn = func(_ context.Context, _ time.Duration, _ string, args ...string) ([]byte, error) {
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
			_, name, err := fetchReleaseAsset(t.Context(), tc.kind, "o", "r", "", tc.plugin)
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
	runCommandFn = func(context.Context, time.Duration, string, ...string) ([]byte, error) {
		return []byte(releaseAssetName("one") + " u\n" + releaseAssetName("two") + " u"), nil
	}
	calls := stubClone(t, func(string) {})
	if _, err := Install(t.Context(), "o/r", t.TempDir(), InstallOpts{}); !errors.Is(err, errAmbiguousAsset) || len(*calls) != 0 {
		t.Errorf("Install() error = %v, git = %v", err, *calls)
	}
	root := t.TempDir()
	installedWithSource(t, root, SourceInfo{Type: sourceTypeRelease, URL: testRepoURL}, "")
	if _, err := Update(t.Context(), updName, root); !errors.Is(err, errAmbiguousAsset) {
		t.Errorf("Update() error = %v", err)
	}
}
