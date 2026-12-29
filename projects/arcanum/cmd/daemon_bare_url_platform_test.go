package cmd

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/hostsetup"
)

// linuxStep stands for the root commands only a Linux result carries.
const linuxStep = "sudo sysctl --system"

// bareURLPlatformCases are the two kinds of result hostsetup.Check returns for
// a machine that is not set up.
func bareURLPlatformCases() []struct {
	name        string
	result      hostsetup.Result
	unsupported bool
} {
	return []struct {
		name        string
		result      hostsetup.Result
		unsupported bool
	}{
		{name: "supported", result: hostsetup.Result{PrivilegedPort: 443, ManualSteps: []string{linuxStep}}},
		{name: "unsupported", result: hostsetup.Result{Unsupported: true}, unsupported: true},
	}
}

func assertBareURLReport(t *testing.T, out string, unsupported bool) {
	t.Helper()
	if !unsupported {
		if !strings.Contains(out, linuxStep) || strings.Contains(out, bareURLUnsupportedMessage) {
			t.Errorf("output = %q, want the manual steps only", out)
		}
		return
	}
	if !strings.Contains(out, bareURLUnsupportedMessage) || strings.Count(out, "\n") != 1 {
		t.Errorf("output = %q, want one line saying the bare URL is not available", out)
	}
	for _, linux := range []string{"sudo", "sysctl", "/etc/hosts"} {
		if strings.Contains(out, linux) {
			t.Errorf("output = %q, want no Linux step %q", out, linux)
		}
	}
}

func TestReportHostSetupByPlatform(t *testing.T) {
	for _, tc := range bareURLPlatformCases() {
		t.Run(tc.name, func(t *testing.T) {
			isolateUserDirs(t)
			stubHostCheck(t, tc.result)

			assertBareURLReport(t, captureStdout(t, reportHostSetup), tc.unsupported)
		})
	}
}

func TestSetupForegroundHostnameByPlatform(t *testing.T) {
	for _, tc := range bareURLPlatformCases() {
		t.Run(tc.name, func(t *testing.T) {
			stubHostCheck(t, tc.result)
			var log strings.Builder

			got := setupForegroundHostname(true, &log)

			assertBareURLReport(t, log.String(), tc.unsupported)
			if got.Ready() {
				t.Error("Ready() = true, want false")
			}
		})
	}
}

func TestBindPrivilegedListenerUnsupported(t *testing.T) {
	saved := listenFn
	t.Cleanup(func() { listenFn = saved })
	listenFn = func(_, address string) (net.Listener, error) {
		t.Errorf("listen on %s, want no bind", address)
		return nil, net.ErrClosed
	}

	ln, got := bindPrivilegedListener("127.0.0.1", 8420, hostsetup.Result{Unsupported: true}, io.Discard)

	if ln != nil || got.Ready() {
		t.Errorf("listener = %v, Ready() = %v, want none", ln, got.Ready())
	}
}

// blockConfigDir makes loading the config fail: a file stands where its
// directory should be.
func blockConfigDir(t *testing.T) {
	t.Helper()
	configHome := t.TempDir()
	if err := os.WriteFile(filepath.Join(configHome, "arcanum"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", configHome)
}

func TestDaemonDashboardURLByPlatform(t *testing.T) {
	tests := []struct {
		name        string
		unsupported bool
		badConfig   bool
		want        string
	}{
		{name: "unsupported uses the port", unsupported: true, want: "http://localhost:8420"},
		{name: "unsupported with unreadable config", unsupported: true, badConfig: true, want: "https://localhost:8420"},
		{name: "supported with unreadable config", badConfig: true, want: "https://arcanum"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			isolateUserDirs(t)
			off := false
			if err := config.Save(&config.Config{ServerPort: 8420, TLS: config.TLSConfig{Enabled: &off}}); err != nil {
				t.Fatal(err)
			}
			if tc.badConfig {
				blockConfigDir(t)
			}
			stubHostCheck(t, hostsetup.Result{Unsupported: tc.unsupported})
			stubBareURLProbe(t, true)

			if got := daemonDashboardURL(); got != tc.want {
				t.Errorf("daemonDashboardURL() = %q, want %q", got, tc.want)
			}
		})
	}
}
