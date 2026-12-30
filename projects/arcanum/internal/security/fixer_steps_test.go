package security

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/agentcli"
	"udit.ca/arcanum/internal/copilotmodels"
)

func TestFixerStepInvokeAgentStreamsOutput(t *testing.T) {
	installFakeBash(t)
	fixer := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)
	job := &FixJob{}
	var lines []string

	err := fixer.stepInvokeAgent(context.Background(), job, t.TempDir(), t.TempDir(), "main", sampleFixCVEs(), func(line string) {
		lines = append(lines, line)
	})

	if err != nil {
		t.Fatalf("stepInvokeAgent() error: %v", err)
	}
	if strings.Join(lines, "\n") != "🤖 Using Claude (model: default)\nagent line one\nagent line two" {
		t.Fatalf("unexpected streamed lines: %v", lines)
	}
	if got := job.agentCLIOrDefault(); got != agentcli.Claude {
		t.Errorf("job agent CLI = %q, want claude", got)
	}
}

func TestFixerStepInvokeAgentUsesConfiguredAgent(t *testing.T) {
	tests := []struct {
		name  string
		agent FixAgent
		want  string
	}{
		{name: "claude with a model", agent: FixAgent{CLI: agentcli.Claude, Model: "opus"}, want: `claude -p "$1" --model opus`},
		{name: "copilot with a model", agent: FixAgent{CLI: agentcli.Copilot, Model: "claude-opus-5"}, want: `copilot -p "$1" --model claude-opus-5`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logPath := installFakeBash(t)
			fixer := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)
			fixer.SetAgentProvider(func() FixAgent { return tt.agent })
			job := &FixJob{}

			err := fixer.stepInvokeAgent(context.Background(), job, t.TempDir(), t.TempDir(), "main", sampleFixCVEs(), func(string) {})
			if err != nil {
				t.Fatalf("stepInvokeAgent() error: %v", err)
			}

			logged, err := os.ReadFile(logPath)
			if err != nil {
				t.Fatalf("reading fake bash log: %v", err)
			}
			if !strings.Contains(string(logged), tt.want) {
				t.Fatalf("expected %q in command, got: %s", tt.want, logged)
			}
			if got := job.agentCLIOrDefault(); got != tt.agent.CLI {
				t.Errorf("job agent CLI = %q, want %q", got, tt.agent.CLI)
			}
		})
	}
}

func TestFixerAgent(t *testing.T) {
	claudeDefault := FixAgent{CLI: agentcli.Claude, Model: agentcli.ClaudeDefaultModel}
	tests := []struct {
		name     string
		provider func() FixAgent
		want     FixAgent
	}{
		{name: "no provider falls back to the default CLI", provider: nil, want: claudeDefault},
		{name: "valid agent passes through", provider: func() FixAgent { return FixAgent{CLI: agentcli.Copilot, Model: "claude-opus-5"} }, want: FixAgent{CLI: agentcli.Copilot, Model: "claude-opus-5"}},
		{name: "whitespace trimmed", provider: func() FixAgent { return FixAgent{CLI: agentcli.Claude, Model: "  sonnet "} }, want: FixAgent{CLI: agentcli.Claude, Model: "sonnet"}},
		{name: "empty model falls back to the CLI default", provider: func() FixAgent { return FixAgent{CLI: agentcli.Copilot} }, want: FixAgent{CLI: agentcli.Copilot, Model: copilotmodels.Default}},
		{name: "unknown CLI falls back to the default CLI", provider: func() FixAgent { return FixAgent{CLI: "cursor"} }, want: claudeDefault},
		{name: "shell injection rejected", provider: func() FixAgent { return FixAgent{CLI: agentcli.Claude, Model: "x; rm -rf /"} }, want: claudeDefault},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixer := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)
			if tt.provider != nil {
				fixer.SetAgentProvider(tt.provider)
			}
			if got := fixer.fixAgent(); got != tt.want {
				t.Errorf("fixAgent() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestStreamAgentReturnsCommandError(t *testing.T) {
	installFakeBash(t)
	t.Setenv("ARCANUM_FAKE_AGENT_EXIT", "7")
	var lines []string

	err := streamAgent(context.Background(), t.TempDir(), "fix \"quoted\" prompt", FixAgent{CLI: agentcli.Copilot, Model: "auto"}, func(line string) {
		lines = append(lines, line)
	})

	if err == nil {
		t.Fatal("expected streamAgent error, got nil")
	}
	if len(lines) != 2 {
		t.Fatalf("streamed lines = %d, want 2", len(lines))
	}
}

func TestFixerStepVerifyFixes(t *testing.T) {
	tests := []struct {
		name        string
		beforeCount int
		scanExit    string
		wantDelta   VerifyDelta
		wantOutput  string
	}{
		{
			name:        "records remaining vulnerabilities",
			beforeCount: 3,
			wantDelta:   VerifyDelta{Before: 3, After: 1, Fixed: 2, Remaining: 1},
			wantOutput:  "1 vulnerabilities remain",
		},
		{
			// A non-zero scan exit is informational only: the scanner's own
			// parseResults pipeline is reused unconditionally, so a report
			// still parses (via the stdout fallback here) even though the
			// command itself reported failure.
			name:        "scan error is informational",
			beforeCount: 1,
			scanExit:    "4",
			wantDelta:   VerifyDelta{Before: 1, After: 1, Fixed: 0, Remaining: 1},
			wantOutput:  "verification scan had errors",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			installFakeBash(t)
			if tc.scanExit != "" {
				t.Setenv("ARCANUM_FAKE_SCAN_EXIT", tc.scanExit)
			}
			fixer := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)
			job := &FixJob{}
			var lines []string

			err := fixer.stepVerifyFixes(context.Background(), job, "repo", t.TempDir(), tc.beforeCount, func(line string) {
				lines = append(lines, line)
			})

			if err != nil {
				t.Fatalf("stepVerifyFixes() error: %v", err)
			}
			job.mu.Lock()
			delta := job.verifDelta
			job.mu.Unlock()
			if delta == nil {
				t.Fatal("expected verification delta")
			}
			if *delta != tc.wantDelta {
				t.Fatalf("delta = %+v, want %+v", *delta, tc.wantDelta)
			}
			if !strings.Contains(strings.Join(lines, "\n"), tc.wantOutput) {
				t.Fatalf("output missing %q: %v", tc.wantOutput, lines)
			}
		})
	}
}

func TestFixerStepVerifyFixesCancelled(t *testing.T) {
	installFakeBash(t)
	t.Setenv("ARCANUM_FAKE_SCAN_SLEEP", "0.1")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	fixer := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)

	err := fixer.stepVerifyFixes(ctx, &FixJob{}, "repo", t.TempDir(), 1, func(string) {})

	if err == nil {
		t.Fatal("expected cancellation error, got nil")
	}
}

func TestFixerStepVerifyFixesCancelledDuringBuild(t *testing.T) {
	installFakeBash(t)
	worktreePath := t.TempDir()
	writeVerifyVersionYAML(t, worktreePath)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	fixer := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)

	err := fixer.stepVerifyFixes(ctx, &FixJob{}, "repo", worktreePath, 1, func(string) {})

	if err == nil {
		t.Fatal("expected cancellation error during build, got nil")
	}
	if !strings.Contains(err.Error(), "cancelled") {
		t.Fatalf("error = %q, want a cancellation error", err.Error())
	}
}

func TestComputeVerifyDelta(t *testing.T) {
	tests := []struct {
		name      string
		before    int
		after     int
		wantDelta VerifyDelta
	}{
		{"vulnerabilities fixed", 3, 1, VerifyDelta{Before: 3, After: 1, Fixed: 2, Remaining: 1}},
		{"all resolved", 2, 0, VerifyDelta{Before: 2, After: 0, Fixed: 2, Remaining: 0}},
		{"after exceeds before clamps fixed to zero", 0, 1, VerifyDelta{Before: 0, After: 1, Fixed: 0, Remaining: 1}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := computeVerifyDelta(tc.before, tc.after)
			if *got != tc.wantDelta {
				t.Fatalf("computeVerifyDelta(%d, %d) = %+v, want %+v", tc.before, tc.after, *got, tc.wantDelta)
			}
		})
	}
}

func TestReportVerifyDelta(t *testing.T) {
	tests := []struct {
		name       string
		delta      *VerifyDelta
		wantOutput string
	}{
		{"vulnerabilities remain", &VerifyDelta{Before: 3, After: 1, Fixed: 2, Remaining: 1}, "vulnerabilities remain"},
		{"all resolved", &VerifyDelta{Before: 2, After: 0, Fixed: 2, Remaining: 0}, "All targeted CVEs resolved"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var lines []string
			reportVerifyDelta(func(line string) { lines = append(lines, line) }, tc.delta)
			if !strings.Contains(strings.Join(lines, "\n"), tc.wantOutput) {
				t.Fatalf("output missing %q: %v", tc.wantOutput, lines)
			}
		})
	}
}

func TestRepoHasGolem(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, repoPath string)
		want  bool
	}{
		{"no version.yaml", func(*testing.T, string) {}, false},
		{"has version.yaml", writeVerifyVersionYAML, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoPath := t.TempDir()
			tc.setup(t, repoPath)
			if got := HasGolem(repoPath); got != tc.want {
				t.Errorf("HasGolem() = %v, want %v", got, tc.want)
			}
		})
	}
}

// writeVerifyVersionYAML marks worktreePath as a golem repo, the same signal
// GetRepoInfo uses (presence of a version.yaml file at the repo root).
func writeVerifyVersionYAML(t *testing.T, worktreePath string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(worktreePath, versionFileName), []byte("major: 0\nminor: 1\npatch: 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFixerStepVerifyFixesBuildAndSARIFGating(t *testing.T) {
	tests := []struct {
		name      string
		hasGolem  bool
		wantBuild bool
	}{
		{name: "golem repo rebuilds SBOMs before verifying", hasGolem: true, wantBuild: true},
		{name: "non-golem repo does not build", hasGolem: false, wantBuild: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			logPath := installFakeBash(t)
			worktreePath := t.TempDir()
			if tc.hasGolem {
				writeVerifyVersionYAML(t, worktreePath)
			}
			stale := writeSARIF(t, worktreePath, "stale.sarif", `{"runs":[]}`)

			fixer := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)
			job := &FixJob{}

			err := fixer.stepVerifyFixes(context.Background(), job, "repo", worktreePath, 1, func(string) {})
			if err != nil {
				t.Fatalf("stepVerifyFixes() error: %v", err)
			}

			// SARIF must be cleared before the verify scan regardless of
			// whether a build ran.
			if _, statErr := os.Stat(stale); !os.IsNotExist(statErr) {
				t.Errorf("stale SARIF file survived verification (stat err: %v)", statErr)
			}

			cmds := readFakeBashCommands(t, logPath)
			var built, scanned bool
			var buildIdx, scanIdx int
			for i, c := range cmds {
				if c == buildCommand {
					built = true
					buildIdx = i
				}
				if c == scanCommand {
					scanned = true
					scanIdx = i
				}
			}
			if built != tc.wantBuild {
				t.Errorf("build ran = %v, want %v (commands: %v)", built, tc.wantBuild, cmds)
			}
			if !scanned {
				t.Errorf("verify scan command never ran (commands: %v)", cmds)
			}
			if tc.wantBuild && buildIdx >= scanIdx {
				t.Errorf("build must run before the verify scan, got order %v", cmds)
			}
		})
	}
}

// Without the SBOMs of a build that failed, the verification scan reads the
// files, and its count is not one to compare with the count before the fix.
func TestFixerStepVerifyFixesBuildFailureIsNonFatal(t *testing.T) {
	installFakeBash(t)
	t.Setenv("ARCANUM_FAKE_BUILD_EXIT", "1")
	worktreePath := t.TempDir()
	writeVerifyVersionYAML(t, worktreePath)

	var logged strings.Builder
	scanner := NewScanner(tempSecurityStore(t), func(format string, args ...any) {
		_, _ = logged.WriteString(format)
	})
	fixer := NewFixer(scanner, tempSecurityStore(t), nil)
	job := &FixJob{}

	err := fixer.stepVerifyFixes(context.Background(), job, "repo", worktreePath, 3, func(string) {})
	if err != nil {
		t.Fatalf("build failure must not fail verification, got: %v", err)
	}
	if !strings.Contains(logged.String(), "BUILD FAILED") {
		t.Errorf("expected build failure to be logged, got %q", logged.String())
	}

	job.mu.Lock()
	delta := job.verifDelta
	job.mu.Unlock()
	if delta != nil {
		t.Errorf("delta = %+v, want none after a failed build", *delta)
	}
}

// installFakeBashWritingSARIF behaves like installFakeBash, but the
// "gol validate security" case additionally writes two real SARIF reports
// into ARCANUM_FAKE_SARIF_DIR, simulating grype scanning multiple targets
// (repo filesystem + one per container image) so ParseSARIFFiles has more
// than one report to merge, exactly as it does after clearSARIFDir runs.
func installFakeBashWritingSARIF(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("test requires a POSIX sh bash stub, skipping on Windows")
	}
	t.Helper()
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
cmd="$3"
case "$cmd" in
  *"gol validate security"*)
    if [ -n "$ARCANUM_FAKE_SARIF_DIR" ]; then
      mkdir -p "$ARCANUM_FAKE_SARIF_DIR"
      cat > "$ARCANUM_FAKE_SARIF_DIR/filesystem.sarif" <<'EOF1'
` + sarifWithRule("CVE-2024-0001", "openssl", "high") + `
EOF1
      cat > "$ARCANUM_FAKE_SARIF_DIR/image.sarif" <<'EOF2'
` + sarifWithRule("CVE-2024-0002", "zlib", "critical") + `
EOF2
    fi
    exit 0
    ;;
  *)
    exit 0
    ;;
esac
`
	bashPath := filepath.Join(binDir, "bash")
	if err := os.WriteFile(bashPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestFixerStepVerifyFixesMergesMultipleSARIFReports(t *testing.T) {
	installFakeBashWritingSARIF(t)
	worktreePath := t.TempDir()
	t.Setenv("ARCANUM_FAKE_SARIF_DIR", sarifDir(worktreePath))

	fixer := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)
	job := &FixJob{}

	err := fixer.stepVerifyFixes(context.Background(), job, "repo", worktreePath, 3, func(string) {})
	if err != nil {
		t.Fatalf("stepVerifyFixes() error: %v", err)
	}

	job.mu.Lock()
	delta := job.verifDelta
	job.mu.Unlock()
	if delta == nil {
		t.Fatal("expected verification delta")
	}
	if delta.After != 2 {
		t.Fatalf("delta.After = %d, want 2 (merged across both SARIF reports)", delta.After)
	}
	if delta.Fixed != 1 {
		t.Fatalf("delta.Fixed = %d, want 1", delta.Fixed)
	}
}

func TestFixerStepCreatePR(t *testing.T) {
	logPath := installFakeBash(t)
	t.Setenv("TMPDIR", t.TempDir())
	fixer := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)
	job := &FixJob{verifDelta: &VerifyDelta{Before: 2, After: 1, Fixed: 1, Remaining: 1}}

	err := fixer.stepCreatePR(context.Background(), job, t.TempDir(), "main", sampleFixCVEs())

	if err != nil {
		t.Fatalf("stepCreatePR() error: %v", err)
	}
	if got := job.GetPRURL(); got != "https://github.com/example/repo/pull/123" {
		t.Fatalf("prURL = %q, want generated URL", got)
	}
	contents, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	log := string(contents)
	// The base branch is quoted like every other interpolated value, so that
	// a Windows path or a name with a space cannot be split or unescaped.
	for _, want := range []string{"gh label create", "gh pr create", "--base " + shellQuote("main")} {
		if !strings.Contains(log, want) {
			t.Fatalf("fake bash log missing %q:\n%s", want, log)
		}
	}
}

func TestFixerStepCreatePRError(t *testing.T) {
	installFakeBash(t)
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("ARCANUM_FAKE_PR_EXIT", "9")
	fixer := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)

	err := fixer.stepCreatePR(context.Background(), &FixJob{}, t.TempDir(), "main", sampleFixCVEs())

	if err == nil {
		t.Fatal("expected stepCreatePR error, got nil")
	}
	if !strings.Contains(err.Error(), "gh pr create failed") {
		t.Fatalf("error = %q, want gh failure", err.Error())
	}
}

func sampleFixCVEs() []Vulnerability {
	return []Vulnerability{
		{
			Package:   "openssl",
			Installed: "1.0.0",
			FixedIn:   "1.0.1",
			Type:      "deb",
			CVE:       "CVE-2024-0001",
			Severity:  SeverityHigh,
		},
	}
}

// TestFixerStepVerifyFixesInconclusive pins that a verification scan which
// errored and produced nothing is never reported as a clean result. Recording
// a delta there would claim every targeted CVE was fixed and embed that claim
// in the PR body, which is a false clean bill of health.
func TestFixerStepVerifyFixesInconclusive(t *testing.T) {
	tests := []struct {
		name       string
		scanExit   string
		silent     bool
		wantDelta  *VerifyDelta
		wantOutput string
		notWant    string
	}{
		{
			name:       "errored scan with no findings is inconclusive",
			scanExit:   "4",
			silent:     true,
			wantDelta:  nil,
			wantOutput: "Verification inconclusive",
			notWant:    "All targeted CVEs resolved",
		},
		{
			name:       "successful scan with no findings is clean",
			silent:     true,
			wantDelta:  &VerifyDelta{Before: 2, After: 0, Fixed: 2, Remaining: 0},
			wantOutput: "All targeted CVEs resolved",
			notWant:    "Verification inconclusive",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			installFakeBash(t)
			if tc.scanExit != "" {
				t.Setenv("ARCANUM_FAKE_SCAN_EXIT", tc.scanExit)
			}
			if tc.silent {
				t.Setenv("ARCANUM_FAKE_SCAN_SILENT", "1")
			}
			fixer := NewFixer(NewScanner(tempSecurityStore(t), nil), tempSecurityStore(t), nil)
			job := &FixJob{}
			var lines []string

			err := fixer.stepVerifyFixes(context.Background(), job, "repo", t.TempDir(), 2, func(line string) {
				lines = append(lines, line)
			})
			if err != nil {
				t.Fatalf("stepVerifyFixes() error: %v", err)
			}

			job.mu.Lock()
			delta := job.verifDelta
			job.mu.Unlock()

			switch {
			case tc.wantDelta == nil && delta != nil:
				t.Fatalf("delta = %+v, want nil (verification was not conclusive)", *delta)
			case tc.wantDelta != nil && delta == nil:
				t.Fatal("expected a verification delta, got nil")
			case tc.wantDelta != nil && *delta != *tc.wantDelta:
				t.Fatalf("delta = %+v, want %+v", *delta, *tc.wantDelta)
			}

			out := strings.Join(lines, "\n")
			if !strings.Contains(out, tc.wantOutput) {
				t.Errorf("output missing %q: %v", tc.wantOutput, lines)
			}
			if strings.Contains(out, tc.notWant) {
				t.Errorf("output must not contain %q: %v", tc.notWant, lines)
			}
		})
	}
}

// TestInconclusiveVerification pins the exact rule: a scan that was stopped, or
// one that produced no findings and reported an error, is inconclusive.
func TestInconclusiveVerification(t *testing.T) {
	scanErr := errors.New("scan boom")
	parseErr := errors.New("parse boom")
	tests := []struct {
		name     string
		scanErr  error
		parseErr error
		found    int
		wantNil  bool
		wantMsg  string
	}{
		{name: "clean empty scan", found: 0, wantNil: true},
		{name: "clean scan with findings", found: 3, wantNil: true},
		{name: "errored scan with findings", scanErr: scanErr, found: 3, wantNil: true},
		{name: "errored scan without findings", scanErr: scanErr, found: 0, wantMsg: "scan boom"},
		{name: "stopped scan with findings", scanErr: context.DeadlineExceeded, found: 3, wantMsg: context.DeadlineExceeded.Error()},
		{name: "parse failure without findings", parseErr: parseErr, found: 0, wantMsg: "parse boom"},
		{name: "scan error wins over parse error", scanErr: scanErr, parseErr: parseErr, found: 0, wantMsg: "scan boom"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := inconclusiveVerification(tc.scanErr, tc.parseErr, tc.found)
			if tc.wantNil {
				if got != nil {
					t.Fatalf("got %v, want nil", got)
				}
				return
			}
			if got == nil || got.Error() != tc.wantMsg {
				t.Fatalf("got %v, want %q", got, tc.wantMsg)
			}
		})
	}
}

// TestBuildPRBodyOmitsVerificationWhenInconclusive pins that a nil delta makes
// the PR body omit the verification table rather than print zeros, so a human
// reviewer is never shown an unmeasured "0 remaining".
func TestBuildPRBodyOmitsVerificationWhenInconclusive(t *testing.T) {
	body := buildPRBody(sampleFixCVEs(), nil, agentcli.Claude)
	if strings.Contains(body, "Verification Scan Results") {
		t.Errorf("PR body must omit the verification section when the delta is unset:\n%s", body)
	}
	if !strings.Contains(body, "Vulnerabilities Targeted") {
		t.Errorf("PR body should still list the targeted CVEs:\n%s", body)
	}
}
