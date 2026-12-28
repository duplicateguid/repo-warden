package updater

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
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
			runCommand = func(_ context.Context, _ time.Duration, name string, args ...string) ([]byte, error) {
				if len(args) > 0 && args[0] == ghReleaseCommand {
					downloadCount++
					if testCase.downloadErr != nil {
						return nil, testCase.downloadErr
					}
					return fakeReleaseDownload(t.Context(), time.Minute, name, args...)
				}
				queryCount++
				assertLatestReleaseQuery(t, name, args)
				return []byte(testCase.latestTag), testCase.latestErr
			}
			runCommandPassthrough = func(_ context.Context, name string, args ...string) error {
				return nil
			}

			gotTag, err := CheckAndUpdate(t.Context(), testCase.currentVersion)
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
	runCommand = func(_ context.Context, _ time.Duration, name string, args ...string) ([]byte, error) {
		if len(args) > 0 && args[0] == ghReleaseCommand {
			downloadCount++
			return fakeReleaseDownload(t.Context(), time.Minute, name, args...)
		}
		queryCount++
		assertLatestReleaseQuery(t, name, args)
		return []byte(testLatestVersion), nil
	}
	runCommandPassthrough = func(_ context.Context, name string, args ...string) error {
		return nil
	}

	gotTag, err := ForceUpdate(t.Context(), testCurrentVersion)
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
	runCommand = func(_ context.Context, _ time.Duration, name string, args ...string) ([]byte, error) {
		calls = append(calls, commandCall{name: name, args: append([]string(nil), args...)})
		if len(args) > 0 && args[0] == ghReleaseCommand {
			return fakeReleaseDownload(t.Context(), time.Minute, name, args...)
		}
		assertSpecificReleaseQuery(t, name, args, wantTag)
		return []byte(wantTag), nil
	}
	runCommandPassthrough = func(_ context.Context, name string, args ...string) error {
		calls = append(calls, commandCall{name: name, args: append([]string(nil), args...)})
		return nil
	}

	gotTag, err := ForceUpdateToVersion(t.Context(), testCurrentVersion, testTargetVersion)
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
	runCommand = func(_ context.Context, _ time.Duration, name string, args ...string) ([]byte, error) {
		assertReleaseBodyQuery(t, name, args, testTargetVersion)
		return []byte(testReleaseNotes), nil
	}

	body, err := FetchReleaseBody(t.Context(), testTargetVersion)
	if err != nil {
		t.Fatalf("FetchReleaseBody() error = %v", err)
	}
	if body != testReleaseNotes {
		t.Fatalf("FetchReleaseBody() = %q, want %q", body, testReleaseNotes)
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
	runCommandPassthrough = func(context.Context, string, ...string) error {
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
