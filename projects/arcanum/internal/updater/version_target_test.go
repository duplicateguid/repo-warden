package updater

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestForceUpdateToVersionTarget(t *testing.T) {
	const (
		installed = "1.2.3"
		other     = "1.2.4"
		prefix    = "v"
	)

	testCases := []struct {
		name          string
		current       string
		target        string
		wantTag       string
		wantErr       error
		wantDownloads int
	}{
		{name: "installed", current: installed, target: installed, wantTag: installed, wantErr: ErrAlreadyInstalled},
		{name: "installed, target prefixed", current: installed, target: prefix + installed, wantTag: installed, wantErr: ErrAlreadyInstalled},
		{name: "installed, current prefixed", current: prefix + installed, target: installed, wantTag: installed, wantErr: ErrAlreadyInstalled},
		{name: "installed, padded target", current: installed, target: " V" + installed + " ", wantTag: installed, wantErr: ErrAlreadyInstalled},
		{name: "newer", current: installed, target: other, wantTag: other, wantErr: ErrUpdateApplied, wantDownloads: 1},
		{name: "newer, target prefixed", current: installed, target: prefix + other, wantTag: other, wantErr: ErrUpdateApplied, wantDownloads: 1},
		{name: "older", current: other, target: installed, wantTag: installed, wantErr: ErrUpdateApplied, wantDownloads: 1},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			configureTestUpdater(t, time.Unix(1_700_000_000, 0))

			downloads := 0
			lookPath = func(file string) (string, error) { return file, nil }
			runCommand = func(_ context.Context, _ time.Duration, name string, args ...string) ([]byte, error) {
				if args[0] == ghReleaseCommand {
					downloads++
					return fakeReleaseDownload(t.Context(), time.Minute, name, args...)
				}
				assertSpecificReleaseQuery(t, name, args, testCase.wantTag)
				return []byte(testCase.wantTag), nil
			}

			gotTag, err := ForceUpdateToVersion(t.Context(), testCase.current, testCase.target)
			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("error = %v, want %v", err, testCase.wantErr)
			}
			if gotTag != testCase.wantTag {
				t.Fatalf("tag = %q, want %q", gotTag, testCase.wantTag)
			}
			if downloads != testCase.wantDownloads {
				t.Fatalf("downloads = %d, want %d", downloads, testCase.wantDownloads)
			}
		})
	}
}

func TestForceUpdateToVersionNothingInstalled(t *testing.T) {
	const (
		installed = "1.2.3"
		other     = "1.2.4"
	)
	failure := errors.New("boom")

	testCases := []struct {
		name       string
		current    string
		target     string
		lookErr    error
		releaseErr error
		assetErr   error
		wantErr    bool
	}{
		{name: "dev build", current: devVersion, target: other},
		{name: "empty target", current: installed, target: " v ", wantErr: true},
		{name: "gh missing", current: installed, target: other, lookErr: failure},
		{name: "no such release", current: installed, target: other, releaseErr: failure, wantErr: true},
		{name: "download fails", current: installed, target: other, assetErr: failure, wantErr: true},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			configureTestUpdater(t, time.Unix(1_700_000_000, 0))

			lookPath = func(file string) (string, error) { return file, testCase.lookErr }
			runCommand = func(_ context.Context, _ time.Duration, _ string, args ...string) ([]byte, error) {
				if args[0] == ghReleaseCommand {
					return nil, testCase.assetErr
				}
				return []byte(testCase.target), testCase.releaseErr
			}

			tag, err := ForceUpdateToVersion(t.Context(), testCase.current, testCase.target)
			if (err != nil) != testCase.wantErr || errors.Is(err, ErrUpdateApplied) {
				t.Fatalf("error = %v, want error %t", err, testCase.wantErr)
			}
			if tag != "" {
				t.Fatalf("tag = %q, want none", tag)
			}
		})
	}
}
