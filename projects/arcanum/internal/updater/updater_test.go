package updater

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
)

const (
	testCurrentVersion = "v1.2.3"
	testLatestVersion  = "v1.2.4"
	testTargetVersion  = "v2.0.0"
	testReleaseNotes   = "- Added updater support"
	stateDirToken      = "STATE_DIR"
)

type commandCall struct {
	name string
	args []string
}

func TestIsNewer(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		current string
		latest  string
		want    bool
	}{
		{name: "same version", current: "1.2.3", latest: "1.2.3", want: false},
		{name: "newer major", current: "1.2.3", latest: "2.0.0", want: true},
		{name: "newer minor", current: "1.2.3", latest: "1.3.0", want: true},
		{name: "newer patch", current: "1.2.3", latest: "1.2.4", want: true},
		{name: "older version", current: "2.0.0", latest: "1.9.9", want: false},
		{name: "prerelease to release", current: "1.0.0-rc.1", latest: "1.0.0", want: true},
		{name: "release not newer than prerelease", current: "1.0.0", latest: "1.0.0-rc.1", want: false},
		{name: "prerelease ordering", current: "1.0.0-beta.2", latest: "1.0.0-beta.11", want: true},
		{name: "build metadata ignored", current: "v1.2.3+build.1", latest: "1.2.3+build.2", want: false},
		{name: "empty current", current: "", latest: "1.2.3", want: false},
		{name: "empty latest", current: "1.2.3", latest: "", want: false},
		{name: "dev build", current: devVersion, latest: "1.2.3", want: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if got := isNewer(testCase.current, testCase.latest); got != testCase.want {
				t.Fatalf("isNewer(%q, %q) = %t, want %t", testCase.current, testCase.latest, got, testCase.want)
			}
		})
	}
}

func TestCheckAndUpdate(t *testing.T) {
	testCases := []struct {
		name             string
		currentVersion   string
		autoUpdate       bool
		lookPathErr      error
		lastChecked      time.Time
		latestTag        string
		latestErr        error
		downloadErr      error
		wantTag          string
		wantErr          error
		wantQueries      int
		wantDownloads    int
		wantCheckWritten bool
	}{
		{name: "dev build skipped", currentVersion: devVersion, autoUpdate: true},
		{name: "gh missing skipped", currentVersion: testCurrentVersion, autoUpdate: true, lookPathErr: errors.New("not found")},
		{name: "recent check skipped", currentVersion: testCurrentVersion, autoUpdate: true, lastChecked: time.Unix(1_700_000_000, 0)},
		{name: "no newer version available", currentVersion: testCurrentVersion, autoUpdate: true, latestTag: testCurrentVersion, wantQueries: 1, wantCheckWritten: true},
		{name: "newer version downloads release", currentVersion: testCurrentVersion, autoUpdate: true, latestTag: testLatestVersion, wantTag: testLatestVersion, wantErr: ErrUpdateApplied, wantQueries: 1, wantDownloads: 1, wantCheckWritten: true},
		{name: "download failure is non fatal", currentVersion: testCurrentVersion, autoUpdate: true, latestTag: testLatestVersion, downloadErr: errors.New("download failed"), wantQueries: 1, wantDownloads: 1, wantCheckWritten: true},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			fixedNow := time.Unix(1_700_000_000, 0)
			stateDir := configureTestUpdater(t, fixedNow)
			setAutoUpdateEnabled(testCase.autoUpdate)
			if !testCase.lastChecked.IsZero() {
				writeTimestampFile(t, stateDir, testCase.lastChecked)
			}

			queryCount := 0
			downloadCount := 0

			lookPath = func(file string) (string, error) {
				if testCase.lookPathErr != nil {
					return "", testCase.lookPathErr
				}
				return file, nil
			}
			runCommand = func(name string, args ...string) ([]byte, error) {
				if len(args) > 0 && args[0] == ghReleaseCommand {
					downloadCount++
					if testCase.downloadErr != nil {
						return nil, testCase.downloadErr
					}
					return fakeReleaseDownload(name, args...)
				}
				queryCount++
				assertLatestReleaseQuery(t, name, args)
				return []byte(testCase.latestTag), testCase.latestErr
			}
			runCommandPassthrough = func(name string, args ...string) error {
				return nil
			}

			gotTag, err := CheckAndUpdate(testCase.currentVersion)
			if gotTag != testCase.wantTag {
				t.Fatalf("CheckAndUpdate() tag = %q, want %q", gotTag, testCase.wantTag)
			}
			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("CheckAndUpdate() error = %v, want %v", err, testCase.wantErr)
			}
			if queryCount != testCase.wantQueries {
				t.Fatalf("query count = %d, want %d", queryCount, testCase.wantQueries)
			}
			if downloadCount != testCase.wantDownloads {
				t.Fatalf("download count = %d, want %d", downloadCount, testCase.wantDownloads)
			}

			gotCheckTime := lastCheckTime()
			if testCase.wantCheckWritten && !gotCheckTime.Equal(fixedNow) {
				t.Fatalf("lastCheckTime() = %v, want %v", gotCheckTime, fixedNow)
			}
			if !testCase.wantCheckWritten && !testCase.lastChecked.IsZero() && !gotCheckTime.Equal(testCase.lastChecked) {
				t.Fatalf("lastCheckTime() = %v, want %v (pre-existing)", gotCheckTime, testCase.lastChecked)
			}
			if !testCase.wantCheckWritten && testCase.lastChecked.IsZero() && !gotCheckTime.IsZero() {
				t.Fatalf("lastCheckTime() = %v, want zero time", gotCheckTime)
			}
		})
	}
}

func TestForceUpdate(t *testing.T) {
	fixedNow := time.Unix(1_700_000_000, 0)
	stateDir := configureTestUpdater(t, fixedNow)
	setAutoUpdateEnabled(false)
	writeTimestampFile(t, stateDir, fixedNow)

	queryCount := 0
	downloadCount := 0
	lookPath = func(file string) (string, error) {
		return file, nil
	}
	runCommand = func(name string, args ...string) ([]byte, error) {
		if len(args) > 0 && args[0] == ghReleaseCommand {
			downloadCount++
			return fakeReleaseDownload(name, args...)
		}
		queryCount++
		assertLatestReleaseQuery(t, name, args)
		return []byte(testLatestVersion), nil
	}
	runCommandPassthrough = func(name string, args ...string) error {
		return nil
	}

	gotTag, err := ForceUpdate(testCurrentVersion)
	if gotTag != testLatestVersion {
		t.Fatalf("ForceUpdate() tag = %q, want %q", gotTag, testLatestVersion)
	}
	if !errors.Is(err, ErrUpdateApplied) {
		t.Fatalf("ForceUpdate() error = %v, want %v", err, ErrUpdateApplied)
	}
	if queryCount != 1 {
		t.Fatalf("query count = %d, want 1", queryCount)
	}
	if downloadCount != 1 {
		t.Fatalf("download count = %d, want 1", downloadCount)
	}
}

func TestForceUpdateToVersion(t *testing.T) {
	configureTestUpdater(t, time.Unix(1_700_000_000, 0))

	wantTag := strings.TrimPrefix(testTargetVersion, "v")
	var calls []commandCall
	lookPath = func(file string) (string, error) {
		return file, nil
	}
	runCommand = func(name string, args ...string) ([]byte, error) {
		calls = append(calls, commandCall{name: name, args: append([]string(nil), args...)})
		if len(args) > 0 && args[0] == ghReleaseCommand {
			return fakeReleaseDownload(name, args...)
		}
		assertSpecificReleaseQuery(t, name, args, wantTag)
		return []byte(wantTag), nil
	}
	runCommandPassthrough = func(name string, args ...string) error {
		calls = append(calls, commandCall{name: name, args: append([]string(nil), args...)})
		return nil
	}

	gotTag, err := ForceUpdateToVersion(testCurrentVersion, testTargetVersion)
	if gotTag != wantTag {
		t.Fatalf("ForceUpdateToVersion() tag = %q, want %q", gotTag, wantTag)
	}
	if !errors.Is(err, ErrUpdateApplied) {
		t.Fatalf("ForceUpdateToVersion() error = %v, want %v", err, ErrUpdateApplied)
	}
	if len(calls) != 2 {
		t.Fatalf("call count = %d, want 2", len(calls))
	}
}

func TestFetchReleaseBody(t *testing.T) {
	configureTestUpdater(t, time.Unix(1_700_000_000, 0))
	runCommand = func(name string, args ...string) ([]byte, error) {
		assertReleaseBodyQuery(t, name, args, testTargetVersion)
		return []byte(testReleaseNotes), nil
	}

	body, err := FetchReleaseBody(testTargetVersion)
	if err != nil {
		t.Fatalf("FetchReleaseBody() error = %v", err)
	}
	if body != testReleaseNotes {
		t.Fatalf("FetchReleaseBody() = %q, want %q", body, testReleaseNotes)
	}
}

func TestDownloadRelease(t *testing.T) {
	testCases := []struct {
		name           string
		executablePath string
		sudo           bool
		wantCommands   []commandCall
	}{
		{
			name:           "user directory download",
			executablePath: filepath.Join("/home/test/bin", unixBinaryName),
			wantCommands: []commandCall{{
				name: ghBinary,
				args: []string{"release", "download", testTargetVersion, "--repo", DefaultRepo, "-p", unixBinaryName, "-p", checksumsFileName, "-D", filepath.Join(stateDirToken, "temp-download"), "--clobber"},
			}},
		},
		{
			name:           "system directory download",
			executablePath: filepath.Join("/usr/local/bin", unixBinaryName),
			sudo:           true,
			wantCommands: []commandCall{
				{name: ghBinary, args: []string{"release", "download", testTargetVersion, "--repo", DefaultRepo, "-p", unixBinaryName, "-p", checksumsFileName, "-D", filepath.Join(stateDirToken, "temp-download"), "--clobber"}},
				{name: sudoBinary, args: []string{sudoNonInteractive, installCommand, "-m", installMode, filepath.Join(stateDirToken, "temp-download", unixBinaryName), filepath.Join("/usr/local/bin", unixBinaryName+stagedBinarySuffix)}},
				{name: sudoBinary, args: []string{sudoNonInteractive, moveCommand, forceFlag, filepath.Join("/usr/local/bin", unixBinaryName+stagedBinarySuffix), filepath.Join("/usr/local/bin", unixBinaryName)}},
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			stateDir := configureTestUpdater(t, time.Unix(1_700_000_000, 0))
			tempDownloadDir := filepath.Join(stateDir, "temp-download")

			var calls []commandCall
			var moves [][2]string
			var chmodTargets []string
			var removes []string
			cleanedUp := ""

			execPath := testCase.executablePath
			executablePath = func() (string, error) {
				return execPath, nil
			}
			removeFile = func(path string) error {
				removes = append(removes, path)
				return nil
			}
			chmodFile = func(path string, mode os.FileMode) error {
				chmodTargets = append(chmodTargets, path)
				if mode != 0o755 {
					t.Fatalf("chmod mode = %v, want %v", mode, os.FileMode(0o755))
				}
				return nil
			}
			moveFile = func(source, dest string) error {
				moves = append(moves, [2]string{source, dest})
				return nil
			}
			osMkdirTemp = func(dir, pattern string) (string, error) {
				if dir != stateDir {
					t.Fatalf("osMkdirTemp dir = %q, want %q", dir, stateDir)
				}
				if pattern != updateTempDirPattern {
					t.Fatalf("osMkdirTemp pattern = %q, want %q", pattern, updateTempDirPattern)
				}
				return tempDownloadDir, nil
			}
			osRemoveAll = func(path string) error {
				cleanedUp = path
				return nil
			}
			runCommand = func(name string, args ...string) ([]byte, error) {
				calls = append(calls, commandCall{name: name, args: append([]string(nil), args...)})
				return fakeReleaseDownload(name, args...)
			}
			runCommandPassthrough = func(name string, args ...string) error {
				calls = append(calls, commandCall{name: name, args: append([]string(nil), args...)})
				return nil
			}

			if err := downloadRelease(testTargetVersion); err != nil {
				t.Fatalf("downloadRelease() error = %v", err)
			}

			if testCase.sudo {
				assertNoInstallSeams(t, moves, chmodTargets, removes)
			} else {
				assertUserInstallSequence(t, tempDownloadDir, execPath, moves, chmodTargets, removes)
			}
			if cleanedUp != tempDownloadDir {
				t.Fatalf("cleanup path = %q, want %q", cleanedUp, tempDownloadDir)
			}

			wantCommands := replaceStateDirPlaceholder(stateDir, testCase.wantCommands)
			if !reflect.DeepEqual(calls, wantCommands) {
				t.Fatalf("commands = %#v, want %#v", calls, wantCommands)
			}
		})
	}
}

// assertNoInstallSeams verifies the sudo install path never touches the
// user-directory move/chmod/remove seams.
func assertNoInstallSeams(t *testing.T, moves [][2]string, chmodTargets, removes []string) {
	t.Helper()

	if len(moves) != 0 {
		t.Fatalf("moveFile called %d times, want 0 for sudo path", len(moves))
	}
	if len(chmodTargets) != 0 {
		t.Fatalf("chmod called %d times, want 0 for sudo path", len(chmodTargets))
	}
	if len(removes) != 0 {
		t.Fatalf("removeFile called %d times, want 0 for sudo path", len(removes))
	}
}

// assertUserInstallSequence verifies the stage/swap flow: the download is
// staged next to the target and renamed over it in one step, so the existing
// binary is never moved aside or removed.
func assertUserInstallSequence(t *testing.T, tempDownloadDir, execPath string, moves [][2]string, chmodTargets, removes []string) {
	t.Helper()

	stagePath := execPath + stagedBinarySuffix
	wantMoves := [][2]string{
		{filepath.Join(tempDownloadDir, unixBinaryName), stagePath},
		{stagePath, execPath},
	}
	if !reflect.DeepEqual(moves, wantMoves) {
		t.Fatalf("moves = %#v, want %#v", moves, wantMoves)
	}
	if !reflect.DeepEqual(chmodTargets, []string{stagePath}) {
		t.Fatalf("chmod targets = %#v, want %#v", chmodTargets, []string{stagePath})
	}
	if !reflect.DeepEqual(removes, []string{stagePath}) {
		t.Fatalf("removes = %#v, want only the stale stage clear %#v", removes, []string{stagePath})
	}
}

func TestDownloadReleaseUserDirPreservesBinaryOnFailure(t *testing.T) {
	stateDir := configureTestUpdater(t, time.Unix(1_700_000_000, 0))
	execPath := filepath.Join(stateDir, "bin", unixBinaryName)

	removed := false
	moved := false
	cleanedUp := ""

	executablePath = func() (string, error) {
		return execPath, nil
	}
	osMkdirTemp = func(dir, pattern string) (string, error) {
		return filepath.Join(dir, "temp-download"), nil
	}
	osRemoveAll = func(path string) error {
		cleanedUp = path
		return nil
	}
	removeFile = func(string) error {
		removed = true
		return nil
	}
	moveFile = func(string, string) error {
		moved = true
		return nil
	}
	runCommand = func(name string, args ...string) ([]byte, error) {
		if len(args) > 0 && args[0] == ghReleaseCommand {
			return []byte("release v0.40.0 not found"), errors.New("exit status 1")
		}
		return nil, nil
	}

	err := downloadRelease(testTargetVersion)
	if err == nil {
		t.Fatal("downloadRelease() error = nil, want download failure")
	}
	if !strings.Contains(err.Error(), "release v0.40.0 not found") {
		t.Fatalf("error = %q, want captured gh output", err.Error())
	}
	if !strings.Contains(err.Error(), "exit status 1") {
		t.Fatalf("error = %q, want underlying exit status", err.Error())
	}
	if removed {
		t.Fatal("existing binary was removed despite failed download")
	}
	if moved {
		t.Fatal("moveFile called despite failed download")
	}
	if cleanedUp == "" {
		t.Fatal("temporary download directory was not cleaned up")
	}
}

func TestDownloadReleaseUserDirMissingBinaryAfterDownload(t *testing.T) {
	stateDir := configureTestUpdater(t, time.Unix(1_700_000_000, 0))
	execPath := filepath.Join(stateDir, "bin", unixBinaryName)

	removed := false

	executablePath = func() (string, error) {
		return execPath, nil
	}
	osMkdirTemp = func(dir, pattern string) (string, error) {
		return filepath.Join(dir, "temp-download"), nil
	}
	runCommand = func(string, ...string) ([]byte, error) {
		return nil, nil
	}
	removeFile = func(string) error {
		removed = true
		return nil
	}

	err := downloadRelease(testTargetVersion)
	if err == nil {
		t.Fatal("downloadRelease() error = nil, want missing-binary error")
	}
	if !strings.Contains(err.Error(), "downloaded binary missing") {
		t.Fatalf("error = %q, want missing-binary message", err.Error())
	}
	if removed {
		t.Fatal("existing binary was removed despite missing download")
	}
}

func TestDownloadReleaseSudoFailureReturnsActionableError(t *testing.T) {
	_ = configureTestUpdater(t, time.Unix(1_700_000_000, 0))

	executablePath = func() (string, error) {
		return filepath.Join("/usr/local/bin", unixBinaryName), nil
	}
	osMkdirTemp = func(dir, pattern string) (string, error) {
		return filepath.Join(dir, "temp-download"), nil
	}
	runCommandPassthrough = func(name string, _ ...string) error {
		if name == sudoBinary {
			return errors.New("sudo: a password is required")
		}
		return nil
	}

	err := downloadRelease(testTargetVersion)
	if err == nil {
		t.Fatal("downloadRelease() error = nil, want elevated privileges error")
	}
	if !errors.Is(err, errElevatedPrivileges) {
		t.Fatalf("downloadRelease() error = %v, want wrapped errElevatedPrivileges", err)
	}
}

func TestNewDownloadError(t *testing.T) {
	t.Parallel()

	baseErr := errors.New("exit status 1")

	testCases := []struct {
		name       string
		output     []byte
		wantExact  error
		wantSubstr string
	}{
		{name: "empty output returns underlying error", output: nil, wantExact: baseErr},
		{name: "whitespace output returns underlying error", output: []byte("  \n\t "), wantExact: baseErr},
		{name: "output appended to error", output: []byte("release not found\n"), wantSubstr: "release not found"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := newDownloadError(baseErr, testCase.output)
			if !errors.Is(err, baseErr) {
				t.Fatalf("newDownloadError() error = %v, want wrapping %v", err, baseErr)
			}
			if testCase.wantExact != nil && err != testCase.wantExact {
				t.Fatalf("newDownloadError() = %v, want exact %v", err, testCase.wantExact)
			}
			if testCase.wantSubstr != "" && !strings.Contains(err.Error(), testCase.wantSubstr) {
				t.Fatalf("newDownloadError() = %q, want substring %q", err.Error(), testCase.wantSubstr)
			}
		})
	}
}

func TestDefaultMoveFile(t *testing.T) {
	t.Run("rename within same directory", func(t *testing.T) {
		dir := t.TempDir()
		source := filepath.Join(dir, "source")
		dest := filepath.Join(dir, "dest")
		if err := os.WriteFile(source, []byte("payload"), 0o755); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}

		if err := defaultMoveFile(source, dest); err != nil {
			t.Fatalf("defaultMoveFile() error = %v", err)
		}
		assertFileContent(t, dest, "payload")
		if _, err := os.Stat(source); !os.IsNotExist(err) {
			t.Fatalf("source still present after move, err = %v", err)
		}
	})

	t.Run("copy fallback overwrites destination", func(t *testing.T) {
		dir := t.TempDir()
		source := filepath.Join(dir, "source")
		dest := filepath.Join(dir, "dest")
		if err := os.WriteFile(source, []byte("new"), 0o755); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}
		if err := os.WriteFile(dest, []byte("stale-and-longer"), 0o755); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}

		if err := copyFileContents(source, dest); err != nil {
			t.Fatalf("copyFileContents() error = %v", err)
		}
		assertFileContent(t, dest, "new")
	})

	t.Run("copy fallback fails when source missing", func(t *testing.T) {
		dir := t.TempDir()
		source := filepath.Join(dir, "missing")
		dest := filepath.Join(dir, "dest")

		renameFile = func(string, string) error { return syscall.EXDEV }
		defer func() { renameFile = os.Rename }()

		if defaultMoveFile(source, dest) == nil {
			t.Fatal("defaultMoveFile() error = nil, want failure for missing source")
		}
	})

	t.Run("rename success skips copy fallback", func(t *testing.T) {
		renameFile = func(string, string) error { return nil }
		defer func() { renameFile = os.Rename }()

		// Source and dest do not exist, so any copy fallback would fail; a nil
		// return proves the copy path was not taken after a successful rename.
		if err := defaultMoveFile("/does/not/exist/source", "/does/not/exist/dest"); err != nil {
			t.Fatalf("defaultMoveFile() error = %v, want nil after successful rename", err)
		}
	})

	t.Run("exdev error triggers copy fallback", func(t *testing.T) {
		dir := t.TempDir()
		source := filepath.Join(dir, "source")
		dest := filepath.Join(dir, "dest")
		if err := os.WriteFile(source, []byte("payload"), 0o755); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}

		renameFile = func(string, string) error { return syscall.EXDEV }
		defer func() { renameFile = os.Rename }()

		if err := defaultMoveFile(source, dest); err != nil {
			t.Fatalf("defaultMoveFile() error = %v, want copy fallback success", err)
		}
		assertFileContent(t, dest, "payload")
		// Move semantics: the source must be gone after a cross-filesystem copy.
		if _, err := os.Stat(source); !os.IsNotExist(err) {
			t.Fatalf("source still present after EXDEV move, err = %v", err)
		}
	})

	t.Run("exdev copy succeeds even if source removal reports not-exist", func(t *testing.T) {
		dir := t.TempDir()
		source := filepath.Join(dir, "source")
		dest := filepath.Join(dir, "dest")
		if err := os.WriteFile(source, []byte("payload"), 0o755); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}

		renameFile = func(string, string) error { return syscall.EXDEV }
		removeFile = func(string) error { return os.ErrNotExist }
		defer func() {
			renameFile = os.Rename
			removeFile = os.Remove
		}()

		if err := defaultMoveFile(source, dest); err != nil {
			t.Fatalf("defaultMoveFile() error = %v, want ErrNotExist on removal to be ignored", err)
		}
		assertFileContent(t, dest, "payload")
	})

	t.Run("exdev copy surfaces a non-not-exist source removal error", func(t *testing.T) {
		dir := t.TempDir()
		source := filepath.Join(dir, "source")
		dest := filepath.Join(dir, "dest")
		if err := os.WriteFile(source, []byte("payload"), 0o755); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}

		renameFile = func(string, string) error { return syscall.EXDEV }
		removeFile = func(string) error { return os.ErrPermission }
		defer func() {
			renameFile = os.Rename
			removeFile = os.Remove
		}()

		err := defaultMoveFile(source, dest)
		if err == nil {
			t.Fatal("defaultMoveFile() error = nil, want source removal failure surfaced")
		}
		if !errors.Is(err, os.ErrPermission) {
			t.Fatalf("defaultMoveFile() error = %v, want wrapped permission error", err)
		}
	})

	t.Run("non-exdev error returned without copy fallback", func(t *testing.T) {
		sentinel := fmt.Errorf("rename failed: %w", os.ErrPermission)
		renameFile = func(string, string) error { return sentinel }
		defer func() { renameFile = os.Rename }()

		// Source does not exist, so a copy fallback would surface a different
		// (not-exist) error. Getting the permission error back proves the copy
		// path was skipped for a non-EXDEV rename failure.
		err := defaultMoveFile("/does/not/exist/source", "/does/not/exist/dest")
		if err == nil {
			t.Fatal("defaultMoveFile() error = nil, want the original rename error")
		}
		if !errors.Is(err, os.ErrPermission) {
			t.Fatalf("defaultMoveFile() error = %v, want wrapped permission error", err)
		}
	})
}

func assertFileContent(t *testing.T, path, want string) {
	t.Helper()

	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if string(contents) != want {
		t.Fatalf("file content = %q, want %q", string(contents), want)
	}
}

func TestDownloadReleaseUserDirInstallFailures(t *testing.T) {
	baseExec := func(stateDir string) string {
		return filepath.Join(stateDir, "bin", unixBinaryName)
	}

	testCases := []struct {
		name        string
		moveFail    func(execPath, source, dest string) bool
		chmodErr    error
		mkdirErr    error
		mkdirTmpErr error
		wantSubstr  string
	}{
		{
			name:       "staging downloaded binary fails",
			moveFail:   func(execPath, _, dest string) bool { return dest == execPath+stagedBinarySuffix },
			wantSubstr: "staging downloaded binary",
		},
		{
			name:       "making staged binary executable fails",
			chmodErr:   errors.New("permission denied"),
			wantSubstr: "setting executable permissions",
		},
		{
			name: "swap fails",
			moveFail: func(execPath, source, dest string) bool {
				return source == execPath+stagedBinarySuffix && dest == execPath
			},
			wantSubstr: "installing downloaded binary",
		},
		{name: "state dir creation fails", mkdirErr: errors.New("read-only"), wantSubstr: "creating updater state directory"},
		{name: "temp dir creation fails", mkdirTmpErr: errors.New("no space"), wantSubstr: "creating temporary download directory"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			stateDir := configureTestUpdater(t, time.Unix(1_700_000_000, 0))
			execPath := baseExec(stateDir)

			executablePath = func() (string, error) {
				return execPath, nil
			}
			mkdirAll = func(string, os.FileMode) error {
				return testCase.mkdirErr
			}
			osMkdirTemp = func(dir, _ string) (string, error) {
				if testCase.mkdirTmpErr != nil {
					return "", testCase.mkdirTmpErr
				}
				return filepath.Join(dir, "temp-download"), nil
			}
			chmodFile = func(string, os.FileMode) error {
				return testCase.chmodErr
			}
			moveFile = func(source, dest string) error {
				if testCase.moveFail != nil && testCase.moveFail(execPath, source, dest) {
					return errors.New("move failed")
				}
				return nil
			}

			err := downloadRelease(testTargetVersion)
			if err == nil {
				t.Fatal("downloadRelease() error = nil, want failure")
			}
			if !strings.Contains(err.Error(), testCase.wantSubstr) {
				t.Fatalf("error = %q, want substring %q", err.Error(), testCase.wantSubstr)
			}
		})
	}
}

func TestInstallDownloadedBinary(t *testing.T) {
	const (
		sourcePath = "/downloads/arc"
		execPath   = "/home/test/bin/arc"
	)
	stagePath := execPath + stagedBinarySuffix
	stage := [2]string{sourcePath, stagePath}
	swap := [2]string{stagePath, execPath}

	testCases := []struct {
		name        string
		swapErr     error
		removeErr   error
		wantSubstr  string
		wantMoves   [][2]string
		wantRemoves []string
	}{
		{name: "swaps in one rename", wantMoves: [][2]string{stage, swap}, wantRemoves: []string{stagePath}},
		{name: "swap failure removes only the staged file", swapErr: errors.New("swap failed"), wantSubstr: "installing downloaded binary", wantMoves: [][2]string{stage, swap}, wantRemoves: []string{stagePath, stagePath}},
		{name: "stale staged file removal error is surfaced", removeErr: os.ErrPermission, wantSubstr: "clearing stale file", wantRemoves: []string{stagePath}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			restore := captureUpdaterState()
			defer restore()
			currentOS = "linux"

			var moves [][2]string
			var removes []string
			chmodFile = func(string, os.FileMode) error { return nil }
			moveFile = func(source, dest string) error {
				moves = append(moves, [2]string{source, dest})
				if dest == execPath {
					return testCase.swapErr
				}
				return nil
			}
			removeFile = func(path string) error {
				removes = append(removes, path)
				return testCase.removeErr
			}

			err := installDownloadedBinary(sourcePath, execPath)
			assertErrorContains(t, err, testCase.wantSubstr)
			if !reflect.DeepEqual(moves, testCase.wantMoves) {
				t.Fatalf("moves = %#v, want %#v", moves, testCase.wantMoves)
			}
			if !reflect.DeepEqual(removes, testCase.wantRemoves) {
				t.Fatalf("removes = %#v, want %#v", removes, testCase.wantRemoves)
			}
		})
	}
}

// assertErrorContains wants no error for an empty substring.
func assertErrorContains(t *testing.T, err error, substr string) {
	t.Helper()

	if substr == "" {
		if err != nil {
			t.Fatalf("error = %v, want nil", err)
		}
		return
	}
	if err == nil || !strings.Contains(err.Error(), substr) {
		t.Fatalf("error = %v, want substring %q", err, substr)
	}
}

func TestInstallWithSudo(t *testing.T) {
	const (
		sourcePath = "/downloads/arc"
		execPath   = "/usr/local/bin/arc"
	)
	stagePath := execPath + stagedBinarySuffix
	install := []string{sudoNonInteractive, installCommand, "-m", installMode, sourcePath, stagePath}
	move := []string{sudoNonInteractive, moveCommand, forceFlag, stagePath, execPath}
	remove := []string{sudoNonInteractive, removeCommand, forceFlag, stagePath}

	testCases := []struct {
		name    string
		failing map[string]bool
		wantErr error
		want    [][]string
	}{
		{name: "installs beside the target then renames", want: [][]string{install, move}},
		{name: "failed write leaves the target alone", failing: map[string]bool{installCommand: true}, wantErr: errElevatedPrivileges, want: [][]string{install, remove}},
		{name: "failed rename removes the new file", failing: map[string]bool{moveCommand: true}, wantErr: errElevatedPrivileges, want: [][]string{install, move, remove}},
		{name: "failed cleanup still returns the first error", failing: map[string]bool{installCommand: true, removeCommand: true}, wantErr: errElevatedPrivileges, want: [][]string{install, remove}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			restore := captureUpdaterState()
			defer restore()

			var calls [][]string
			runCommandPassthrough = func(_ string, args ...string) error {
				calls = append(calls, args)
				if testCase.failing[args[1]] {
					return errors.New(args[1] + " failed")
				}
				return nil
			}

			if err := installWithSudo(sourcePath, execPath); !errors.Is(err, testCase.wantErr) {
				t.Fatalf("installWithSudo() error = %v, want %v", err, testCase.wantErr)
			}
			if !reflect.DeepEqual(calls, testCase.want) {
				t.Fatalf("calls = %#v, want %#v", calls, testCase.want)
			}
		})
	}
}

func TestLastCheckTime(t *testing.T) {
	stateDir := configureTestUpdater(t, time.Unix(1_700_000_000, 0))

	t.Run("missing file", func(t *testing.T) {
		if got := lastCheckTime(); !got.IsZero() {
			t.Fatalf("lastCheckTime() = %v, want zero time", got)
		}
	})

	t.Run("invalid file", func(t *testing.T) {
		path := filepath.Join(stateDir, updateCheckFileName)
		if err := os.WriteFile(path, []byte("invalid"), 0o644); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}
		if got := lastCheckTime(); !got.IsZero() {
			t.Fatalf("lastCheckTime() = %v, want zero time", got)
		}
	})

	t.Run("record and read", func(t *testing.T) {
		fixedNow := time.Unix(1_700_000_123, 0)
		timeNow = func() time.Time { return fixedNow }
		recordCheckTime()

		got := lastCheckTime()
		if !got.Equal(fixedNow) {
			t.Fatalf("lastCheckTime() = %v, want %v", got, fixedNow)
		}

		contents, err := os.ReadFile(filepath.Join(stateDir, updateCheckFileName))
		if err != nil {
			t.Fatalf("ReadFile() error = %v", err)
		}
		want := strconv.FormatInt(fixedNow.Unix(), 10)
		if string(contents) != want {
			t.Fatalf("timestamp file = %q, want %q", string(contents), want)
		}
	})
}

func configureTestUpdater(t *testing.T, now time.Time) string {
	t.Helper()

	stateDir := t.TempDir()
	reset := captureUpdaterState()
	t.Cleanup(reset)

	currentOS = "linux"
	currentArch = "amd64"
	configDirFn = func() string {
		return stateDir
	}
	loadConfigFn = func() (*config.Config, error) {
		enabled := true
		return &config.Config{AutoUpdate: &enabled}, nil
	}
	lookPath = func(file string) (string, error) {
		return file, nil
	}
	timeNow = func() time.Time {
		return now
	}
	executablePath = func() (string, error) {
		return filepath.Join(stateDir, "bin", unixBinaryName), nil
	}
	removeFile = func(string) error {
		return nil
	}
	chmodFile = func(string, os.FileMode) error {
		return nil
	}
	osMkdirTemp = func(dir, pattern string) (string, error) {
		return filepath.Join(dir, "temp-download"), nil
	}
	osRemoveAll = func(string) error {
		return nil
	}
	moveFile = func(string, string) error {
		return nil
	}
	renameFile = os.Rename
	runCommand = fakeReleaseDownload
	runCommandPassthrough = func(string, ...string) error {
		return nil
	}
	readFile = os.ReadFile
	writeFile = os.WriteFile
	mkdirAll = os.MkdirAll

	return stateDir
}

func captureUpdaterState() func() {
	originalRunCommand := runCommand
	originalRunCommandPassthrough := runCommandPassthrough
	originalLookPath := lookPath
	originalRemoveFile := removeFile
	originalChmodFile := chmodFile
	originalMkdirTemp := osMkdirTemp
	originalRemoveAll := osRemoveAll
	originalMoveFile := moveFile
	originalRenameFile := renameFile
	originalTimeNow := timeNow
	originalExecutablePath := executablePath
	originalConfigDirFn := configDirFn
	originalLoadConfigFn := loadConfigFn
	originalReadFile := readFile
	originalWriteFile := writeFile
	originalMkdirAll := mkdirAll
	originalCurrentOS := currentOS
	originalCurrentArch := currentArch

	return func() {
		runCommand = originalRunCommand
		runCommandPassthrough = originalRunCommandPassthrough
		lookPath = originalLookPath
		removeFile = originalRemoveFile
		chmodFile = originalChmodFile
		osMkdirTemp = originalMkdirTemp
		osRemoveAll = originalRemoveAll
		moveFile = originalMoveFile
		renameFile = originalRenameFile
		timeNow = originalTimeNow
		executablePath = originalExecutablePath
		configDirFn = originalConfigDirFn
		loadConfigFn = originalLoadConfigFn
		readFile = originalReadFile
		writeFile = originalWriteFile
		mkdirAll = originalMkdirAll
		currentOS = originalCurrentOS
		currentArch = originalCurrentArch
	}
}

func setAutoUpdateEnabled(enabled bool) {
	loadConfigFn = func() (*config.Config, error) {
		return &config.Config{AutoUpdate: &enabled}, nil
	}
}

func writeTimestampFile(t *testing.T, stateDir string, timestamp time.Time) {
	t.Helper()

	path := filepath.Join(stateDir, updateCheckFileName)
	value := strconv.FormatInt(timestamp.Unix(), 10)
	if err := os.WriteFile(path, []byte(value), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
}

func assertLatestReleaseQuery(t *testing.T, name string, args []string) {
	t.Helper()
	assertCommand(t, name, ghBinary, args, []string{"api", latestReleasePath(), "--jq", jqTagName})
}

func assertSpecificReleaseQuery(t *testing.T, name string, args []string, tag string) {
	t.Helper()
	assertCommand(t, name, ghBinary, args, []string{"api", releaseTagPath(tag), "--jq", jqTagName})
}

func assertReleaseBodyQuery(t *testing.T, name string, args []string, tag string) {
	t.Helper()
	assertCommand(t, name, ghBinary, args, []string{"api", releaseTagPath(tag), "--jq", jqBody})
}

func assertCommand(t *testing.T, gotName, wantName string, gotArgs, wantArgs []string) {
	t.Helper()

	if gotName != wantName {
		t.Fatalf("command name = %q, want %q", gotName, wantName)
	}
	if !reflect.DeepEqual(gotArgs, wantArgs) {
		t.Fatalf("command args = %#v, want %#v", gotArgs, wantArgs)
	}
}

func replaceStateDirPlaceholder(stateDir string, calls []commandCall) []commandCall {
	replaced := make([]commandCall, 0, len(calls))
	for _, call := range calls {
		replacedCall := commandCall{name: call.name, args: make([]string, 0, len(call.args))}
		for _, arg := range call.args {
			replacedCall.args = append(replacedCall.args, strings.ReplaceAll(arg, stateDirToken, stateDir))
		}
		replaced = append(replaced, replacedCall)
	}

	return replaced
}
