package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/hostsetup"
	"udit.ca/arcanum/internal/platform"
	arctls "udit.ca/arcanum/internal/tls"
)

func TestConvertOneRepoAssigned(t *testing.T) {
	tests := []struct {
		name         string
		remoteURL    string
		dryRun       bool
		wantSwitched int
		wantSkipped  int
		wantFailed   int
		wantOutput   string
	}{
		{
			name:        "missing remote skips",
			dryRun:      true,
			wantSkipped: 1,
			wantOutput:  "no remote",
		},
		{
			name:        "ssh remote skips",
			remoteURL:   "git@github.com:owner/repo.git",
			dryRun:      true,
			wantSkipped: 1,
			wantOutput:  "already SSH",
		},
		{
			name:         "https remote dry run switches",
			remoteURL:    "https://example.com/owner/repo.git",
			dryRun:       true,
			wantSwitched: 1,
			wantOutput:   "git@example.com:owner/repo.git",
		},
		{
			name:       "https remote without path fails conversion",
			remoteURL:  "https://example.com",
			dryRun:     true,
			wantFailed: 1,
			wantOutput: "URL has no path",
		},
		{
			name:         "https remote switches origin",
			remoteURL:    "https://example.com/owner/repo.git",
			dryRun:       false,
			wantSwitched: 1,
			wantOutput:   "git@example.com:owner/repo.git",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoPath := initAssignedGitRepo(t, tc.remoteURL)

			var switched, skipped, failed int
			out := captureStdout(t, func() {
				switched, skipped, failed = convertOneRepo(t.Context(), repoPath, tc.dryRun)
			})

			if switched != tc.wantSwitched || skipped != tc.wantSkipped || failed != tc.wantFailed {
				t.Fatalf("convertOneRepo() = (%d, %d, %d), want (%d, %d, %d)",
					switched, skipped, failed, tc.wantSwitched, tc.wantSkipped, tc.wantFailed)
			}
			if !strings.Contains(out, tc.wantOutput) {
				t.Fatalf("convertOneRepo() output missing %q in %q", tc.wantOutput, out)
			}
		})
	}
}

func TestPrintBootstrapResultAssigned(t *testing.T) {
	tests := []struct {
		name string
		res  *arctls.BootstrapResult
		want string
	}{
		{name: "nil result", res: nil, want: ""},
		{
			name: "mkcert installed",
			res:  &arctls.BootstrapResult{MkcertInstalled: true, UsedMkcert: true},
			want: "Installed mkcert",
		},
		{
			name: "mkcert unavailable",
			res:  &arctls.BootstrapResult{UsedMkcert: false},
			want: "mkcert unavailable",
		},
		{
			name: "trust results",
			res: &arctls.BootstrapResult{UsedMkcert: true, Trust: &arctls.TrustResult{
				LinuxTrusted: true, WindowsTrusted: true, Errors: []string{"browser trust failed"},
			}},
			want: "browser trust failed",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := captureStdout(t, func() {
				printBootstrapResult(platform.For(platform.Linux), tc.res)
			})
			if tc.want == "" {
				if out != "" {
					t.Fatalf("printBootstrapResult() = %q, want empty", out)
				}
				return
			}
			if !strings.Contains(out, tc.want) {
				t.Fatalf("printBootstrapResult() missing %q in %q", tc.want, out)
			}
		})
	}
}

func TestPrintTLSBootstrapResultAssigned(t *testing.T) {
	tests := []struct {
		name string
		res  *arctls.BootstrapResult
		want string
	}{
		{name: "nil result", res: nil, want: ""},
		{
			name: "mkcert installed",
			res:  &arctls.BootstrapResult{MkcertInstalled: true, UsedMkcert: true},
			want: "Installed mkcert",
		},
		{
			name: "linux trusted",
			res:  &arctls.BootstrapResult{UsedMkcert: true, Trust: &arctls.TrustResult{LinuxTrusted: true}},
			want: "CA installed into system and browser trust stores",
		},
		{
			name: "mkcert unavailable",
			res:  &arctls.BootstrapResult{UsedMkcert: false},
			want: "mkcert unavailable",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := captureStdout(t, func() {
				printTLSBootstrapResult(tc.res)
			})
			if tc.want == "" {
				if out != "" {
					t.Fatalf("printTLSBootstrapResult() = %q, want empty", out)
				}
				return
			}
			if !strings.Contains(out, tc.want) {
				t.Fatalf("printTLSBootstrapResult() missing %q in %q", tc.want, out)
			}
		})
	}
}

func TestDaemonDashboardURLAssigned(t *testing.T) {
	tests := []struct {
		name          string
		tlsEnabled    bool
		hostReady     bool
		bareIsArcanum bool
		listenAddress string
		want          string
	}{
		{name: "tls enabled and host ready", tlsEnabled: true, hostReady: true,
			bareIsArcanum: true, want: "https://arcanum"},
		{name: "tls disabled and host ready", tlsEnabled: false, hostReady: true,
			bareIsArcanum: true, want: "http://arcanum"},
		{name: "tls enabled and host not ready", tlsEnabled: true, want: "https://localhost:8420"},
		{name: "tls disabled and host not ready", tlsEnabled: false, want: "http://localhost:8420"},
		{name: "bare port answered by another service", tlsEnabled: true, hostReady: true,
			bareIsArcanum: false, want: "https://localhost:8420"},
		{name: "specific listen address is used verbatim", tlsEnabled: false,
			listenAddress: "192.168.1.10", want: "http://192.168.1.10:8420"},
		{name: "wildcard listen address becomes localhost", tlsEnabled: false,
			listenAddress: "0.0.0.0", want: "http://localhost:8420"},
		{name: "ipv6 listen address is bracketed", tlsEnabled: false,
			listenAddress: "::1", want: "http://[::1]:8420"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			enabled := tc.tlsEnabled
			writeAssignedConfig(t, &config.Config{
				ServerPort:    8420,
				ListenAddress: tc.listenAddress,
				TLS: config.TLSConfig{
					Enabled:  &enabled,
					CertFile: "cert.pem",
					KeyFile:  "key.pem",
				},
			})
			stubHostCheck(t, hostsetup.Result{
				HostsEntryPresent: tc.hostReady,
				CanBindPrivileged: tc.hostReady,
			})
			stubBareURLProbe(t, tc.bareIsArcanum)

			if got := daemonDashboardURL(); got != tc.want {
				t.Fatalf("daemonDashboardURL() = %q, want %q", got, tc.want)
			}
		})
	}
}

// stubBareURLProbe replaces the bare-URL health probe so tests never touch the
// network or depend on what is listening on :80/:443.
func stubBareURLProbe(t *testing.T, ok bool) {
	t.Helper()

	saved := probeArcanumFn
	t.Cleanup(func() { probeArcanumFn = saved })
	probeArcanumFn = func(*config.Config, string) bool { return ok }
}

// stubHostCheck replaces the hostsetup probe so tests never depend on the
// machine's real /etc/hosts or privileged-port threshold.
func stubHostCheck(t *testing.T, result hostsetup.Result) {
	t.Helper()

	saved := hostCheckFn
	t.Cleanup(func() { hostCheckFn = saved })
	hostCheckFn = func(bool) hostsetup.Result { return result }
}

func TestDaemonDashboardURLAssignedLoadError(t *testing.T) {
	configHome := t.TempDir()
	if err := os.WriteFile(filepath.Join(configHome, "arcanum"), []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("creating config blocker: %v", err)
	}
	t.Setenv("XDG_CONFIG_HOME", configHome)

	if got := daemonDashboardURL(); got != "https://arcanum" {
		t.Fatalf("daemonDashboardURL() = %q, want fallback", got)
	}
}

func initAssignedGitRepo(t *testing.T, remoteURL string) string {
	t.Helper()

	repoPath := t.TempDir()
	runAssignedGit(t, repoPath, "init", "--quiet")
	if remoteURL != "" {
		runAssignedGit(t, repoPath, "remote", "add", "origin", remoteURL)
	}
	return repoPath
}

func runAssignedGit(t *testing.T, dir string, args ...string) {
	t.Helper()

	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, string(out))
	}
}
