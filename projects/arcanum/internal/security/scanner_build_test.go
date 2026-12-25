package security

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readFakeBashCommands returns the commands recorded by the fake bash stub.
func readFakeBashCommands(t *testing.T, logPath string) []string {
	t.Helper()
	data, err := os.ReadFile(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	var cmds []string
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 2)
		if len(parts) == 2 {
			cmds = append(cmds, parts[1])
		}
	}
	return cmds
}

// writeSBOM creates artifacts/sboms with one entry in repoPath.
func writeSBOM(t *testing.T, repoPath string) {
	t.Helper()
	dir := filepath.Join(repoPath, artifactsDirName, sbomsDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app.sbom.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeSARIF writes a SARIF file with the given name into the repo's SARIF dir.
func writeSARIF(t *testing.T, repoPath, name, body string) string {
	t.Helper()
	dir := sarifDir(repoPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestScanBuildGating(t *testing.T) {
	tests := []struct {
		name        string
		opts        ScanOptions
		sbomsExist  bool
		wantBuild   bool
		wantLogPart string
	}{
		{
			name:        "golem with rebuild builds",
			opts:        ScanOptions{HasGolem: true, Rebuild: true},
			wantBuild:   true,
			wantLogPart: "rebuild requested",
		},
		{
			name:        "golem with rebuild builds even when sboms exist",
			opts:        ScanOptions{HasGolem: true, Rebuild: true},
			sbomsExist:  true,
			wantBuild:   true,
			wantLogPart: "rebuild requested",
		},
		{
			name:        "golem without rebuild and sboms present skips build",
			opts:        ScanOptions{HasGolem: true},
			sbomsExist:  true,
			wantBuild:   false,
			wantLogPart: "SBOMs already present",
		},
		{
			name:        "golem without rebuild and no sboms still builds",
			opts:        ScanOptions{HasGolem: true},
			wantBuild:   true,
			wantLogPart: "no SBOMs present",
		},
		{
			name:        "non golem never builds",
			opts:        ScanOptions{Rebuild: true},
			sbomsExist:  true,
			wantBuild:   false,
			wantLogPart: "not a golem repo",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			logPath := installFakeBash(t)
			repoPath := t.TempDir()
			if tc.sbomsExist {
				writeSBOM(t, repoPath)
			}

			var logged strings.Builder
			s := NewScanner(tempSecurityStore(t), func(format string, args ...any) {
				_, _ = logged.WriteString(format)
			})

			_, err := s.Scan(context.Background(), "repo-1", repoPath, "main", tc.opts)
			if err != nil {
				t.Fatalf("Scan returned error: %v", err)
			}

			cmds := readFakeBashCommands(t, logPath)
			var built, scanned bool
			for _, c := range cmds {
				if c == buildCommand {
					built = true
				}
				if c == scanCommand {
					scanned = true
				}
			}
			if built != tc.wantBuild {
				t.Errorf("build ran = %v, want %v (commands: %v)", built, tc.wantBuild, cmds)
			}
			if !scanned {
				t.Errorf("scan command never ran (commands: %v)", cmds)
			}
			if tc.wantBuild && len(cmds) > 0 && cmds[0] != buildCommand {
				t.Errorf("build must run before scan, got order %v", cmds)
			}
			if !strings.Contains(logged.String(), tc.wantLogPart) {
				t.Errorf("expected log to mention %q, got %q", tc.wantLogPart, logged.String())
			}
		})
	}
}

func TestScanClearsSARIFDirBeforeScanning(t *testing.T) {
	tests := []struct {
		name string
		opts ScanOptions
	}{
		{name: "golem repo", opts: ScanOptions{HasGolem: true, Rebuild: true}},
		{name: "golem repo without rebuild", opts: ScanOptions{HasGolem: true}},
		{name: "non golem repo", opts: ScanOptions{}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			installFakeBash(t)
			repoPath := t.TempDir()
			stale := writeSARIF(t, repoPath, "stale.sarif", `{"runs":[]}`)

			s := NewScanner(tempSecurityStore(t), nil)
			if _, err := s.Scan(context.Background(), "repo-1", repoPath, "main", tc.opts); err != nil {
				t.Fatalf("Scan returned error: %v", err)
			}

			if _, err := os.Stat(stale); !os.IsNotExist(err) {
				t.Errorf("stale SARIF file survived the scan (stat err: %v)", err)
			}
		})
	}
}

func TestClearSARIFDirIsBestEffort(t *testing.T) {
	s := NewScanner(tempSecurityStore(t), nil)
	// A repo with no artifacts directory at all must not panic or log noise.
	s.clearSARIFDir(t.TempDir())
}

// TestScanClearsStaleSBOMsBeforeRebuilding pins the behaviour that a rebuild
// starts from an empty SBOM directory. golem names each SBOM after the repo
// version, so a version bump would otherwise leave the previous version's
// SBOMs behind and the scan would report on code that is no longer checked out.
func TestScanClearsStaleSBOMsBeforeRebuilding(t *testing.T) {
	tests := []struct {
		name          string
		opts          ScanOptions
		wantSBOMClear bool
	}{
		{
			name:          "rebuild clears stale SBOMs",
			opts:          ScanOptions{HasGolem: true, Rebuild: true},
			wantSBOMClear: true,
		},
		{
			name:          "no rebuild keeps existing SBOMs",
			opts:          ScanOptions{HasGolem: true},
			wantSBOMClear: false,
		},
		{
			name:          "non golem repo keeps existing SBOMs",
			opts:          ScanOptions{Rebuild: true},
			wantSBOMClear: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			installFakeBash(t)
			repoPath := t.TempDir()
			writeSBOM(t, repoPath)
			stale := filepath.Join(repoPath, artifactsDirName, sbomsDirName, "app.sbom.json")

			s := NewScanner(tempSecurityStore(t), nil)
			if _, err := s.Scan(context.Background(), "repo-1", repoPath, "main", tc.opts); err != nil {
				t.Fatalf("Scan returned error: %v", err)
			}

			_, statErr := os.Stat(stale)
			removed := os.IsNotExist(statErr)
			if removed != tc.wantSBOMClear {
				t.Errorf("stale SBOM removed = %v, want %v (stat err: %v)", removed, tc.wantSBOMClear, statErr)
			}
		})
	}
}

func TestClearSBOMDirIsBestEffort(t *testing.T) {
	s := NewScanner(tempSecurityStore(t), nil)
	// A repo with no artifacts directory at all must not panic.
	s.clearSBOMDir(t.TempDir())
}

// TestHasGolem pins the single shared definition of a golem-managed repo to
// the presence of a version.yaml marker, matching git.GetInfo (which drives the
// UI's hasGolem flag) and the server's gating.
func TestHasGolem(t *testing.T) {
	tests := []struct {
		name    string
		writeIt bool
		want    bool
	}{
		{name: "version.yaml present", writeIt: true, want: true},
		{name: "version.yaml absent", want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoPath := t.TempDir()
			if tc.writeIt {
				p := filepath.Join(repoPath, versionFileName)
				if err := os.WriteFile(p, []byte("major: 0\nminor: 1\npatch: 0\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if got := HasGolem(repoPath); got != tc.want {
				t.Errorf("HasGolem() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSBOMsPresent(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, repoPath string)
		want  bool
	}{
		{
			name:  "no artifacts dir",
			setup: func(*testing.T, string) {},
			want:  false,
		},
		{
			name: "empty sboms dir",
			setup: func(t *testing.T, repoPath string) {
				if err := os.MkdirAll(filepath.Join(repoPath, artifactsDirName, sbomsDirName), 0o755); err != nil {
					t.Fatal(err)
				}
			},
			want: false,
		},
		{
			name:  "populated sboms dir",
			setup: func(t *testing.T, repoPath string) { writeSBOM(t, repoPath) },
			want:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoPath := t.TempDir()
			tc.setup(t, repoPath)
			if got := sbomsPresent(repoPath); got != tc.want {
				t.Errorf("sbomsPresent() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestScanBuildFailureIsNonFatal(t *testing.T) {
	logPath := installFakeBash(t)
	t.Setenv("ARCANUM_FAKE_BUILD_EXIT", "1")
	repoPath := t.TempDir()

	var logged strings.Builder
	s := NewScanner(tempSecurityStore(t), func(format string, args ...any) {
		_, _ = logged.WriteString(format)
	})

	result, err := s.Scan(context.Background(), "repo-1", repoPath, "main",
		ScanOptions{HasGolem: true, Rebuild: true})
	if err != nil {
		t.Fatalf("build failure must not fail the scan, got: %v", err)
	}
	if result.Status != StatusComplete {
		t.Errorf("status = %v, want %v", result.Status, StatusComplete)
	}
	if !strings.Contains(logged.String(), "BUILD FAILED") {
		t.Errorf("expected distinct build failure log, got %q", logged.String())
	}

	cmds := readFakeBashCommands(t, logPath)
	if len(cmds) < 2 || cmds[len(cmds)-1] != scanCommand {
		t.Errorf("scan must still run after a failed build, commands: %v", cmds)
	}
}

func TestParseResultsMergesEverySARIFReport(t *testing.T) {
	repoPath := t.TempDir()
	writeSARIF(t, repoPath, "filesystem.sarif", sarifWithRule("CVE-2024-0001", "openssl", "high"))
	writeSARIF(t, repoPath, "image.sarif", sarifWithRule("CVE-2024-0002", "zlib", "critical"))

	s := NewScanner(tempSecurityStore(t), nil)
	vulns, err := s.parseResults(repoPath, "", true)
	if err != nil {
		t.Fatalf("parseResults returned error: %v", err)
	}
	if len(vulns) != 2 {
		t.Fatalf("got %d vulnerabilities, want 2 merged across both reports: %+v", len(vulns), vulns)
	}

	seen := map[string]bool{}
	for _, v := range vulns {
		seen[v.CVE] = true
	}
	for _, cve := range []string{"CVE-2024-0001", "CVE-2024-0002"} {
		if !seen[cve] {
			t.Errorf("merged results missing %s: %+v", cve, vulns)
		}
	}
}

func TestParseResultsFallsBackToStdout(t *testing.T) {
	repoPath := t.TempDir()
	writeSARIF(t, repoPath, "broken.sarif", "not json at all")

	s := NewScanner(tempSecurityStore(t), nil)
	stdout := "NAME       INSTALLED  FIXED-IN  TYPE  VULNERABILITY  SEVERITY\n" +
		"openssl    1.0.0      1.0.1     deb   CVE-2024-0001  High\n"
	vulns, err := s.parseResults(repoPath, stdout, true)
	if err != nil {
		t.Fatalf("parseResults returned error: %v", err)
	}
	if len(vulns) == 0 {
		t.Error("expected stdout fallback to yield vulnerabilities")
	}
}

// sarifWithRule builds a minimal SARIF document containing a single rule.
func sarifWithRule(cve, pkg, severity string) string {
	return `{"runs":[{"tool":{"driver":{"name":"grype","rules":[{"id":"` + cve + `-` + pkg +
		`","help":{"text":"Vulnerability: ` + cve + `\nSeverity: ` + severity +
		`\nPackage: ` + pkg + `\nVersion: 1.0.0\nType: deb"}}]}},"results":[]}]}`
}

func TestClearSARIFDirLogsUnreadableDir(t *testing.T) {
	repoPath := t.TempDir()
	dir := sarifDir(repoPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	var logged strings.Builder
	s := NewScanner(tempSecurityStore(t), func(format string, args ...any) {
		_, _ = logged.WriteString(format)
	})
	s.clearSARIFDir(repoPath)

	if !strings.Contains(logged.String(), "could not read SARIF dir") {
		t.Errorf("expected unreadable-dir log, got %q", logged.String())
	}
}

func TestScanCancelledDuringBuild(t *testing.T) {
	installFakeBash(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	s := NewScanner(tempSecurityStore(t), nil)
	result, err := s.Scan(ctx, "repo-1", t.TempDir(), "main",
		ScanOptions{HasGolem: true, Rebuild: true})
	if err == nil {
		t.Fatal("expected an error when the context is cancelled during build")
	}
	if result.Status != StatusFailed {
		t.Errorf("status = %v, want %v", result.Status, StatusFailed)
	}
	if !strings.Contains(result.Error, "cancelled during build") {
		t.Errorf("error = %q, want cancellation during build", result.Error)
	}
}

// lockDir makes dir readable but not writable so that removing entries inside
// it fails, simulating a permission/filesystem error during clearing. The mode
// is restored via t.Cleanup so the enclosing t.TempDir() can still be removed.
func lockDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
}

// TestClearDirContentsReportsOutcome pins the contract that clearing reports
// whether the directory is genuinely empty afterwards. Callers rely on the ok
// flag to decide whether surviving artifacts may be trusted.
func TestClearDirContentsReportsOutcome(t *testing.T) {
	tests := []struct {
		name        string
		setup       func(t *testing.T, dir string) string
		wantRemoved int
		wantOK      bool
	}{
		{
			name:        "missing directory counts as success",
			setup:       func(_ *testing.T, dir string) string { return filepath.Join(dir, "absent") },
			wantRemoved: 0,
			wantOK:      true,
		},
		{
			name:        "empty directory counts as success",
			setup:       func(_ *testing.T, dir string) string { return dir },
			wantRemoved: 0,
			wantOK:      true,
		},
		{
			name: "entries removed successfully",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, "a.json"), []byte("{}"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
					t.Fatal(err)
				}
				return dir
			},
			wantRemoved: 2,
			wantOK:      true,
		},
		{
			name: "unreadable directory fails",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				locked := filepath.Join(dir, "locked")
				if err := os.MkdirAll(locked, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(locked, 0o000); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
				return locked
			},
			wantRemoved: 0,
			wantOK:      false,
		},
		{
			name: "unremovable entry fails",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, "stale.sarif"), []byte("{}"), 0o600); err != nil {
					t.Fatal(err)
				}
				lockDir(t, dir)
				return dir
			},
			wantRemoved: 1,
			wantOK:      false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := tc.setup(t, t.TempDir())
			removed, ok := clearDirContents(dir, "SARIF dir", func(string, ...any) {})
			if removed != tc.wantRemoved {
				t.Errorf("removed = %d, want %d", removed, tc.wantRemoved)
			}
			if ok != tc.wantOK {
				t.Errorf("ok = %v, want %v", ok, tc.wantOK)
			}
		})
	}
}

// TestScanSkipsSARIFWhenStaleReportsSurvive is the regression test for the
// stale-report failure mode: when the SARIF directory cannot be emptied, the
// surviving report must never be merged as if it were this run's result. The
// scan falls back to parsing its own stdout, which cannot be stale.
func TestScanSkipsSARIFWhenStaleReportsSurvive(t *testing.T) {
	installFakeBash(t)
	repoPath := t.TempDir()
	writeSARIF(t, repoPath, "stale.sarif", sarifWithRule("CVE-1999-STALE", "openssl", "critical"))
	lockDir(t, sarifDir(repoPath))

	var logged strings.Builder
	s := NewScanner(tempSecurityStore(t), func(format string, args ...any) {
		_, _ = logged.WriteString(fmt.Sprintf(format, args...) + "\n")
	})
	result, err := s.Scan(context.Background(), "repo-1", repoPath, "main", ScanOptions{})
	if err != nil {
		t.Fatalf("Scan returned error: %v", err)
	}

	for _, v := range result.Vulnerabilities {
		if v.CVE == "CVE-1999-STALE" {
			t.Fatalf("stale SARIF report was merged into the result: %+v", result.Vulnerabilities)
		}
	}
	if len(result.Vulnerabilities) != 1 || !strings.HasPrefix(result.Vulnerabilities[0].CVE, "CVE-2024-0001") {
		t.Fatalf("expected the fresh stdout result only, got %+v", result.Vulnerabilities)
	}
	if !strings.Contains(logged.String(), "SARIF parsing disabled") {
		t.Errorf("expected a loud warning that SARIF parsing was disabled, got %q", logged.String())
	}
}

// TestScanSurfacesUnclearableSBOMs pins that a failure to remove stale SBOMs is
// reported on the scan result itself, not only in the daemon log: grype would
// otherwise report on code that is not checked out with no visible sign.
func TestScanSurfacesUnclearableSBOMs(t *testing.T) {
	installFakeBash(t)
	repoPath := t.TempDir()
	writeSBOM(t, repoPath)
	lockDir(t, filepath.Join(repoPath, artifactsDirName, sbomsDirName))

	s := NewScanner(tempSecurityStore(t), nil)
	result, err := s.Scan(context.Background(), "repo-1", repoPath, "main",
		ScanOptions{HasGolem: true, Rebuild: true})
	if err != nil {
		t.Fatalf("Scan returned error: %v", err)
	}
	if !strings.Contains(result.Error, "stale SBOMs could not be removed") {
		t.Errorf("result.Error = %q, want the stale SBOM warning surfaced", result.Error)
	}
	if result.Status != StatusComplete {
		t.Errorf("status = %v, want %v (a clearing failure must not fail the scan)", result.Status, StatusComplete)
	}
}
