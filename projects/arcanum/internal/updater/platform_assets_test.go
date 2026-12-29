package updater

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A release holds the binaries of every platform. Each platform gets its own,
// and only gh is run to install it: no sudo, no service manager.
func TestForceUpdateInstallsTheBinaryOfThePlatform(t *testing.T) {
	const (
		armAsset   = "arc-darwin-arm64"
		intelAsset = "arc-darwin-amd64"
	)
	contents := map[string]string{
		unixBinaryName: "linux build",
		armAsset:       "apple silicon build",
		intelAsset:     "intel mac build",
	}
	assets := map[string]string{}
	for name, content := range contents {
		assets[name] = content
		assets[checksumsFileName] += checksumLine(content, name)
	}

	testCases := []struct {
		name, goos, goarch, asset string
	}{
		{name: "linux", goos: "linux", goarch: "amd64", asset: unixBinaryName},
		{name: "apple silicon", goos: "darwin", goarch: "arm64", asset: armAsset},
		{name: "intel mac", goos: "darwin", goarch: "amd64", asset: intelAsset},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			execPath := useRealFilesystem(t, configureTestUpdater(t, time.Unix(1_700_000_000, 0)))
			currentOS, currentArch = testCase.goos, testCase.goarch
			download := serveRelease(t, assets)
			runCommand = func(ctx context.Context, timeout time.Duration, name string, args ...string) ([]byte, error) {
				if name != ghBinary {
					t.Errorf("ran %s, want only %s", name, ghBinary)
				}
				if args[0] == ghAPICommand {
					return []byte(testTargetVersion), nil
				}
				return download(ctx, timeout, name, args...)
			}
			runCommandPassthrough = func(_ context.Context, name string, _ ...string) error {
				t.Errorf("ran %s, want only %s", name, ghBinary)
				return nil
			}

			tag, err := ForceUpdate(t.Context(), "0.0.1")
			if !errors.Is(err, ErrUpdateApplied) || tag != testTargetVersion {
				t.Fatalf("ForceUpdate() = %q, %v, want %q, %v", tag, err, testTargetVersion, ErrUpdateApplied)
			}
			assertFileContent(t, execPath, contents[testCase.asset])
		})
	}
}
