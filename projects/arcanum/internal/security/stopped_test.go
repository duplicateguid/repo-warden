package security

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/agentcli"
)

// writeFirstSBOM is how far a build gets that writes one SBOM of several.
const writeFirstSBOM = `mkdir -p artifacts/sboms; echo '{}' > artifacts/sboms/first.json; `

// partialBuild is a build that writes one SBOM of several and then hangs.
const partialBuild = writeFirstSBOM + hang

// failingBuild is a build that writes one SBOM of several and then fails.
const failingBuild = writeFirstSBOM + `exit 2`

func sbomCount(t *testing.T, repo string) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(repo, artifactsDirName, sbomsDirName))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return len(entries)
}

// The SBOMs of a build that was stopped or failed are some of those it makes. Left in
// place, the scan would read them as all there are, and so would the next one,
// which builds only when there are none.
func TestIncompleteBuildLeavesNoSBOMs(t *testing.T) {
	tests := []struct {
		name   string
		cancel bool
		build  string
		// wantError is in the error of the result.
		wantError string
	}{
		{name: "at its time limit", build: partialBuild, wantError: "build stopped after " + shortTimeout.String()},
		{name: "by a cancelled scan", build: partialBuild, cancel: true, wantError: "scan cancelled during build"},
		{name: "by failing", build: failingBuild, wantError: "build failed (exit status 2); without its SBOMs"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pid := installBash(t, `case "$cmd" in *"gol build"*) `+tt.build+` ;; *) `+oneFinding+` ;; esac`)
			scanner := NewScanner(tempSecurityStore(t), nil)
			scanner.buildTimeout = shortTimeout
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tt.cancel {
				scanner.buildTimeout = time.Minute
				go func() { awaitFile(pid); cancel() }()
			}
			repo := t.TempDir()

			result := within(t, func() *ScanResult {
				result, _ := scanner.Scan(ctx, nextRepo, repo, "main", ScanOptions{HasGolem: true, Rebuild: true})
				return result
			})

			if n := sbomCount(t, repo); n != 0 {
				t.Errorf("%d SBOM(s) of the build are left", n)
			}
			if !strings.Contains(result.Error, tt.wantError) {
				t.Errorf("error = %q, want %q in it", result.Error, tt.wantError)
			}
			if !tt.cancel && (result.Status != StatusComplete || len(result.Vulnerabilities) != 1) {
				t.Errorf("scan = %q with %d findings, want it to go on without SBOMs", result.Status, len(result.Vulnerabilities))
			}
		})
	}
}

// Without the SBOMs the verification scan reads the files instead, and its
// count is not one to compare with the count before the fix.
func TestStoppedVerificationBuildIsInconclusive(t *testing.T) {
	installBash(t, `case "$cmd" in *"gol build"*) `+partialBuild+` ;; *) `+oneFinding+` ;; esac`)
	fixer := newTestFixer(t)
	fixer.scanner.buildTimeout = shortTimeout
	job, dir := &FixJob{}, t.TempDir()
	writeTestVersion(t, dir)
	var lines []string

	err := within(t, func() error {
		return fixer.stepVerifyFixes(context.Background(), job, nextRepo, dir, 5, func(line string) {
			lines = append(lines, line)
		})
	})

	if err != nil {
		t.Fatalf("stepVerifyFixes() = %v, want the fix to go on", err)
	}
	if job.verifDelta != nil {
		t.Errorf("delta = %+v, want none", *job.verifDelta)
	}
	if out := strings.Join(lines, "\n"); !strings.Contains(out, "Verification inconclusive") {
		t.Errorf("the output does not say so:\n%s", out)
	}
	if n := sbomCount(t, dir); n != 0 {
		t.Errorf("%d SBOM(s) of the stopped build are left", n)
	}
}

func writeTestVersion(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, versionFileName), []byte("version: 1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// What a scan said before it was stopped is how the user finds out where it
// hung, so it is kept with the failed result. Its findings still are not.
func TestStoppedScanKeepsItsOutput(t *testing.T) {
	tests := []struct {
		name   string
		cancel bool
	}{
		{name: "at its time limit"},
		{name: "cancelled", cancel: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pid := installBash(t, oneFinding+"; "+hang)
			scanner := NewScanner(tempSecurityStore(t), nil)
			scanner.scanTimeout = shortTimeout
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tt.cancel {
				scanner.scanTimeout = time.Minute
				go func() { awaitFile(pid); cancel() }()
			}

			result := within(t, func() *ScanResult {
				result, _ := scanner.Scan(ctx, nextRepo, t.TempDir(), "main", ScanOptions{})
				return result
			})

			if result.Status != StatusFailed || len(result.Vulnerabilities) != 0 {
				t.Errorf("scan = %q with %d findings, want it failed with none", result.Status, len(result.Vulnerabilities))
			}
			if !strings.Contains(result.RawOutput, "CVE-2024-0001") {
				t.Errorf("raw output = %q, want what the scan said", result.RawOutput)
			}
		})
	}
}

// A command is asked to stop before it is killed, so that git removes its lock
// files and an agent can stop what it started.
func TestCommandsAreAskedToStopFirst(t *testing.T) {
	asked := filepath.Join(t.TempDir(), "asked")
	t.Setenv("ASKED", asked)
	pid := installBash(t, `trap 'echo yes > "$ASKED"; exit 0' TERM; `+hang)
	ctx, cancel := context.WithCancel(t.Context())
	go func() { awaitFile(pid); cancel() }()

	dir := t.TempDir()
	within(t, func() error {
		_, err := runCommand(ctx, dir, "anything", time.Minute)
		return err
	})

	if _, statErr := os.Stat(asked); statErr != nil {
		t.Errorf("the command was killed without being asked to stop: %v", statErr)
	}
}

// Claude Code runs its tools in sessions of their own, which stopping the
// agent's session does not reach. The agent has longer than other commands to
// stop them itself.
func TestAgentHasTimeToStopItsTools(t *testing.T) {
	cmd := agentCommand(t.Context(), t.TempDir(), "prompt", FixAgent{CLI: agentcli.Claude})
	if cmd.WaitDelay != agentWaitDelay || agentWaitDelay <= 2*time.Second {
		t.Errorf("WaitDelay = %s, want %s, which is more than the default", cmd.WaitDelay, agentWaitDelay)
	}
}
