package updater

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	testOldBinary = "old binary"
	testNewBinary = "new binary"
	testAssetPath = "/"
	testTampered  = "tampered"
)

func checksumLine(content, name string) string {
	return fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(content)), name)
}

// ghFlagValues returns every value passed for flag.
func ghFlagValues(args []string, flag string) []string {
	var values []string
	for index := 0; index+1 < len(args); index++ {
		if args[index] == flag {
			values = append(values, args[index+1])
		}
	}

	return values
}

// fakeReleaseDownload stands in for `gh release download` of a sound release.
func fakeReleaseDownload(_ context.Context, _ time.Duration, _ string, args ...string) ([]byte, error) {
	assets := map[string]string{
		unixBinaryName:    testNewBinary,
		checksumsFileName: checksumLine(testNewBinary, unixBinaryName),
	}
	for _, dir := range ghFlagValues(args, ghDirectoryFlag) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		for _, name := range ghFlagValues(args, ghPatternFlag) {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(assets[name]), 0o644); err != nil {
				return nil, err
			}
		}
	}

	return nil, nil
}

// serveRelease starts a server for the assets and returns a runCommand that
// downloads from it. Like gh, it skips a pattern that matches no asset as long
// as another pattern matched.
func serveRelease(t *testing.T, assets map[string]string) func(context.Context, time.Duration, string, ...string) ([]byte, error) {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content, ok := assets[strings.TrimPrefix(r.URL.Path, testAssetPath)]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, content)
	}))
	t.Cleanup(server.Close)

	return func(_ context.Context, _ time.Duration, _ string, args ...string) ([]byte, error) {
		dir := ghFlagValues(args, ghDirectoryFlag)[0]
		matched := false
		for _, name := range ghFlagValues(args, ghPatternFlag) {
			found, err := fetchAsset(server.URL+testAssetPath+name, filepath.Join(dir, name))
			if err != nil {
				return nil, err
			}
			matched = matched || found
		}
		if !matched {
			return []byte("no assets match the file pattern"), errors.New("exit status 1")
		}
		return nil, nil
	}
}

func fetchAsset(url, dest string) (bool, error) {
	response, err := http.Get(url)
	if err != nil {
		return false, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return false, nil
	}

	content, err := io.ReadAll(response.Body)
	if err != nil {
		return false, err
	}

	return true, os.WriteFile(dest, content, 0o644)
}

// useRealFilesystem undoes the filesystem fakes of configureTestUpdater and
// installs an old binary, whose path it returns.
func useRealFilesystem(t *testing.T, stateDir string) string {
	t.Helper()

	removeFile, chmodFile = os.Remove, os.Chmod
	osMkdirTemp, osRemoveAll, moveFile = os.MkdirTemp, os.RemoveAll, defaultMoveFile

	execPath := filepath.Join(stateDir, unixBinaryName)
	if err := os.WriteFile(execPath, []byte(testOldBinary), 0o755); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	executablePath = func() (string, error) { return execPath, nil }

	return execPath
}

func TestDownloadReleaseVerification(t *testing.T) {
	goodSums := checksumLine(testNewBinary, unixBinaryName)
	testCases := []struct {
		name    string
		goos    string
		goarch  string
		assets  map[string]string
		wantErr error
	}{
		{name: "good checksum", assets: map[string]string{unixBinaryName: testNewBinary, checksumsFileName: goodSums}},
		{name: "bad checksum", assets: map[string]string{unixBinaryName: testTampered, checksumsFileName: goodSums}, wantErr: errChecksumMismatch},
		{name: "missing line", assets: map[string]string{unixBinaryName: testNewBinary, checksumsFileName: checksumLine(testNewBinary, "other")}, wantErr: errChecksumNotListed},
		{name: "missing checksum file", assets: map[string]string{unixBinaryName: testNewBinary}, wantErr: errChecksumsMissing},
		{name: "missing binary", assets: map[string]string{checksumsFileName: goodSums}, wantErr: os.ErrNotExist},
		{name: "unsupported os", goos: "freebsd", assets: map[string]string{unixBinaryName: testNewBinary, checksumsFileName: goodSums}, wantErr: errUnsupportedPlatform},
		{name: "unsupported arch", goarch: "arm64", assets: map[string]string{unixBinaryName: testNewBinary, checksumsFileName: goodSums}, wantErr: errUnsupportedPlatform},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			stateDir := configureTestUpdater(t, time.Unix(1_700_000_000, 0))
			execPath := useRealFilesystem(t, stateDir)
			currentOS = cmp.Or(testCase.goos, currentOS)
			currentArch = cmp.Or(testCase.goarch, currentArch)
			download := serveRelease(t, testCase.assets)
			downloaded := false
			runCommand = func(ctx context.Context, timeout time.Duration, name string, args ...string) ([]byte, error) {
				downloaded = true
				return download(ctx, timeout, name, args...)
			}

			err := downloadRelease(t.Context(), testTargetVersion)
			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("downloadRelease() error = %v, want %v", err, testCase.wantErr)
			}

			want := testNewBinary
			if testCase.wantErr != nil {
				want = testOldBinary
			}
			assertFileContent(t, execPath, want)
			if unsupported := errors.Is(testCase.wantErr, errUnsupportedPlatform); downloaded == unsupported {
				t.Fatalf("downloaded = %t on unsupported platform = %t", downloaded, unsupported)
			}
			if leftovers, _ := filepath.Glob(filepath.Join(stateDir, updateTempDirPattern)); len(leftovers) != 0 {
				t.Fatalf("temporary downloads left behind: %v", leftovers)
			}
		})
	}
}

func TestDownloadReleaseSudoRefusesBadChecksum(t *testing.T) {
	stateDir := configureTestUpdater(t, time.Unix(1_700_000_000, 0))
	useRealFilesystem(t, stateDir)
	executablePath = func() (string, error) { return filepath.Join("/usr/local/bin", unixBinaryName), nil }
	runCommand = serveRelease(t, map[string]string{
		unixBinaryName:    testTampered,
		checksumsFileName: checksumLine(testNewBinary, unixBinaryName),
	})
	runCommandPassthrough = func(context.Context, string, ...string) error {
		t.Error("sudo install ran despite a checksum mismatch")
		return nil
	}

	if err := downloadRelease(t.Context(), testTargetVersion); !errors.Is(err, errChecksumMismatch) {
		t.Fatalf("downloadRelease() error = %v, want %v", err, errChecksumMismatch)
	}
}

func TestFindChecksum(t *testing.T) {
	t.Parallel()

	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(testNewBinary)))
	testCases := []struct {
		name    string
		content string
		wantErr error
	}{
		{name: "text mode", content: digest + "  arc\n"},
		{name: "binary mode", content: digest + " *arc\n"},
		{name: "uppercase digest and CRLF", content: strings.ToUpper(digest) + "  arc\r\n"},
		{name: "among other files", content: checksumLine("x", "arc.exe") + "\n" + digest + "  arc"},
		{name: "empty file", wantErr: errChecksumNotListed},
		{name: "listed twice", content: digest + "  arc\n" + digest + " *arc\n", wantErr: errChecksumDuplicate},
		{name: "listed twice with different digests", content: digest + "  arc\n" + checksumLine("x", "arc"), wantErr: errChecksumDuplicate},
		{name: "similar name only", content: digest + "  arc-old\n", wantErr: errChecksumNotListed},
		{name: "digest too short", content: "abcd  arc\n", wantErr: errChecksumInvalid},
		{name: "digest not hex", content: strings.Repeat("z", 64) + "  arc\n", wantErr: errChecksumInvalid},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got, err := findChecksum(testCase.content, unixBinaryName)
			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("findChecksum() error = %v, want %v", err, testCase.wantErr)
			}
			if testCase.wantErr == nil && got != digest {
				t.Fatalf("findChecksum() = %q, want %q", got, digest)
			}
		})
	}
}
